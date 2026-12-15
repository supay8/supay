package postgres

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"time"
)

type FiscalRenewalGuard struct{ db *gorm.DB }
type fiscalLockContext struct{}

func NewFiscalRenewalGuard(db *gorm.DB) *FiscalRenewalGuard { return &FiscalRenewalGuard{db: db} }
func (g *FiscalRenewalGuard) WithFiscalLock(ctx context.Context, key string, fn func(context.Context) error) error {
	if held, _ := ctx.Value(fiscalLockContext{}).(string); held == key {
		return fn(ctx)
	}
	busy := errors.New("fiscal renewal in progress")
	for {
		// Waiters release their connection between attempts, so a burst cannot
		// exhaust the pool and deadlock the renewal owner's repository queries.
		err := g.db.WithContext(ctx).Transaction(func(lock *gorm.DB) error {
			var acquired bool
			if err := lock.Raw("SELECT pg_try_advisory_xact_lock(hashtextextended(?, 0))", "supay:fiscal:"+key).Scan(&acquired).Error; err != nil {
				return repositoryError(err)
			}
			if !acquired {
				return busy
			}
			return fn(context.WithValue(ctx, fiscalLockContext{}, key))
		})
		if !errors.Is(err, busy) {
			return err
		}
		timer := time.NewTimer(100 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}
