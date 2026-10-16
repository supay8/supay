package app

import (
	"context"
	"testing"
	"time"
)

type blockingContingencyRunner struct{ started, stopped chan struct{} }

func (r *blockingContingencyRunner) RunOnce(ctx context.Context) error {
	close(r.started)
	<-ctx.Done()
	close(r.stopped)
	return ctx.Err()
}
func TestContingencySchedulerStartsImmediatelyAndCancels(t *testing.T) {
	runner := &blockingContingencyRunner{started: make(chan struct{}), stopped: make(chan struct{})}
	stop := StartContingencyRecovery(context.Background(), runner)
	select {
	case <-runner.started:
	case <-time.After(time.Second):
		t.Fatal("recovery did not start")
	}
	stop()
	select {
	case <-runner.stopped:
	case <-time.After(time.Second):
		t.Fatal("recovery ignored shutdown")
	}
}
