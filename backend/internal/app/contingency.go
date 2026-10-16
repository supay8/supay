package app

import (
	"context"
	"log/slog"
	"time"
)

type contingencyRunner interface{ RunOnce(context.Context) error }

// StartContingencyRecovery runs only in the worker role. Each tick rediscovers
// durable work; PostgreSQL leases arbitrate concurrent replicas.
func StartContingencyRecovery(parent context.Context, runner contingencyRunner) func() {
	if runner == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(parent)
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		run := func() {
			if err := runner.RunOnce(ctx); err != nil && ctx.Err() == nil {
				slog.Warn("recuperación SIAT pendiente", "error", err)
			}
		}
		run()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				run()
			}
		}
	}()
	return cancel
}
