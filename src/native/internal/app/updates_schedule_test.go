package app

import (
	"context"
	"errors"
	"testing"

	"github.com/pablopunk/nvm/native/internal/jobs"
	"github.com/pablopunk/nvm/native/internal/update"
	updatefake "github.com/pablopunk/nvm/native/internal/update/fake"
)

func TestScheduledUpdateCheckSucceedsWhenUpToDate(t *testing.T) {
	updates := newCompletionUpdater(t, updatefake.NewEngine([]updatefake.Check{{Found: false}}))
	if err := scheduledUpdateCheck(updates)(context.Background()); err != nil {
		t.Fatalf("check = %v", err)
	}
	if updates.State().Status != update.StatusCurrent {
		t.Fatalf("state = %+v", updates.State())
	}
}

func TestScheduledUpdateCheckFailsWhenTheFeedCannotBeReached(t *testing.T) {
	updates := newCompletionUpdater(t, updatefake.NewEngine([]updatefake.Check{{Err: errors.New("offline")}}))
	err := scheduledUpdateCheck(updates)(context.Background())
	var skipped jobs.Skipped
	if err == nil || errors.As(err, &skipped) {
		t.Fatalf("check = %v, want a failure", err)
	}
}

// A scheduled check that lands while the manual check runs is skipped, so the two never reach the feed together.
func TestScheduledUpdateCheckSkipsWhileAManualCheckRuns(t *testing.T) {
	engine := &blockingUpdateEngine{entered: make(chan struct{}), release: make(chan struct{})}
	updates := newCompletionUpdater(t, engine)
	manualDone := make(chan struct{})
	go func() {
		updates.Check(context.Background())
		close(manualDone)
	}()
	<-engine.entered

	err := scheduledUpdateCheck(updates)(context.Background())
	var skipped jobs.Skipped
	if !errors.As(err, &skipped) {
		t.Fatalf("check = %v, want skipped", err)
	}
	close(engine.release)
	<-manualDone
}
