package real

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

func TestPollReportsTheFrontAppAtOnceAndSkipsFailedReads(t *testing.T) {
	answers := []struct {
		app   platform.WindowApp
		found bool
		err   error
	}{
		{platform.WindowApp{BundleID: "a"}, true, nil},
		{platform.WindowApp{}, false, errors.New("busy")},
		{platform.WindowApp{}, false, nil},
		{platform.WindowApp{BundleID: "b"}, true, nil},
	}
	reads := 0
	ctx, cancel := context.WithCancel(context.Background())
	read := func(context.Context) (platform.WindowApp, bool, error) {
		answer := answers[min(reads, len(answers)-1)]
		reads++
		return answer.app, answer.found, answer.err
	}
	var seen []string
	err := polledFrontmostChanges{read: read, every: time.Millisecond}.Watch(ctx, func(app platform.WindowApp) {
		seen = append(seen, app.BundleID)
		if app.BundleID == "b" {
			cancel()
		}
	})
	if err != nil {
		t.Fatalf("err = %v, want nil after cancel", err)
	}
	if !slices.Equal(seen, []string{"a", "b"}) {
		t.Fatalf("reported %v, want a then b", seen)
	}
}

func TestNoPollWithoutAWindowManager(t *testing.T) {
	if pollFrontmostChangesOf(nil) != nil {
		t.Fatal("a poll was built without a window manager")
	}
}
