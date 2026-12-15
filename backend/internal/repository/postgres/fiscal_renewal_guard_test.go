package postgres

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestFiscalRenewalGuardCoordinatesReplicasAndReleasesOnCancellation(t *testing.T) {
	db := newTestDB(t)
	pool, _ := db.DB()
	pool.SetMaxOpenConns(4) // one connection is reserved by testutil
	first, second := NewFiscalRenewalGuard(db), NewFiscalRenewalGuard(db)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var active, maxActive, completed atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			guard := first
			if i%2 == 1 {
				guard = second
			}
			e := guard.WithFiscalLock(ctx, "company:pos", func(ctx context.Context) error {
				n := active.Add(1)
				defer active.Add(-1)
				if n > maxActive.Load() {
					maxActive.Store(n)
				}
				return first.WithFiscalLock(ctx, "company:pos", func(ctx context.Context) error {
					var one int
					if e := db.WithContext(ctx).Raw("SELECT 1").Scan(&one).Error; e != nil {
						return e
					}
					completed.Add(1)
					return nil
				})
			})
			if e != nil {
				t.Error(e)
			}
		}(i)
	}
	wg.Wait()
	if maxActive.Load() != 1 || completed.Load() != 12 {
		t.Fatalf("concurrent renewal or exhausted pool: max=%d done=%d", maxActive.Load(), completed.Load())
	}
	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- first.WithFiscalLock(ctx, "blocked", func(context.Context) error { close(entered); <-release; return errors.New("fixture failure") })
	}()
	<-entered
	short, stop := context.WithTimeout(ctx, 30*time.Millisecond)
	defer stop()
	if e := second.WithFiscalLock(short, "blocked", func(context.Context) error { t.Error("entered held lock"); return nil }); !errors.Is(e, context.DeadlineExceeded) {
		t.Fatalf("ignored cancellation: %v", e)
	}
	close(release)
	<-done
	if e := second.WithFiscalLock(ctx, "blocked", func(context.Context) error { return nil }); e != nil {
		t.Fatalf("lock leaked after error: %v", e)
	}
}
