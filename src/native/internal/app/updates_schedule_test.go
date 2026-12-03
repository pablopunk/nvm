package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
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
	var expected jobs.ExpectedFailure
	if !errors.As(err, &expected) {
		t.Fatalf("check = %v, want an expected failure that is not reported as an exception", err)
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

// The job list learns that the update check is always on from the job's snapshot, through the extension API.
func TestAPIJobCarriesAlwaysOnAcrossTheBoundary(t *testing.T) {
	job := apiJob(jobs.Snapshot{ID: "updates.check", Title: "Update Check", Owner: jobs.OwnerHost, Enabled: true, AlwaysOn: true})
	encoded, err := json.Marshal(job)
	if err != nil {
		t.Fatal(err)
	}
	var decoded api.Job
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.AlwaysOn || !strings.Contains(string(encoded), `"alwaysOn":true`) {
		t.Fatalf("encoded = %s", encoded)
	}
}
