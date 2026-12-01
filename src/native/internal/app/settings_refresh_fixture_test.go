package app

import (
	"context"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/supervisor"
	"github.com/pablopunk/nvm/native/internal/palette/extview"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/search"
)

const settingsRefreshFixture = "acme.settingsrefresh"

// TestTheRefreshingSettingsFixtureFollowsItsChildUntilItLeaves opens the refreshing settings fixture, served by a real
// child, on a fake clock. A tick shows the child's progress; leaving the page stops the ticks; showing it again
// refreshes at once, and the failure the child answers then offers Retry Download and ends the refresh.
func TestTheRefreshingSettingsFixtureFollowsItsChildUntilItLeaves(t *testing.T) {
	m := newFixtureManager(t, settingsRefreshFixture)
	waitForState(t, m, settingsRefreshFixture, supervisor.StateRunning)
	opened, failure, err := m.Run(context.Background(), settingsRefreshFixture, api.Invocation{Ref: api.ActionRef{ID: "open"}})
	if err != nil || failure != nil || opened.View == nil {
		t.Fatalf("open: err %v failure %+v", err, failure)
	}
	clock, ui := fake.NewClock(), make(chan func(), 8)
	deps := syncViewDeps(m)
	deps.Clock, deps.OnUI = clock, func(fn func()) { ui <- fn }
	page := extview.NewSession(deps, settingsRefreshFixture, *opened.View).Open(&viewHost{})
	t.Cleanup(page.OnLeave)

	if got := downloadAccessory(t, page.Search("")); got != "0%" {
		t.Fatalf("download = %q; want 0%%", got)
	}
	clock.AwaitTimers(1)
	clock.Advance(500 * time.Millisecond)
	(<-ui)()
	if got := downloadAccessory(t, page.Search("")); got != "50%" {
		t.Fatalf("download after a tick = %q; want 50%%", got)
	}

	page.OnActive(false)
	awaitNoTimers(t, clock)
	page.OnActive(true)
	rows := page.Search("")
	if got := downloadAccessory(t, rows); got != "Failed" || rows[len(rows)-1].Title != "Retry Download" {
		t.Fatalf("download after the page came back = %q, last row %q; want the failure and Retry Download", got, rows[len(rows)-1].Title)
	}
	awaitNoTimers(t, clock)
}

func downloadAccessory(t *testing.T, rows []search.Item) string {
	t.Helper()
	for _, row := range rows {
		if row.ID == "download" {
			if !row.Disabled {
				t.Fatalf("download row %+v; want a status row that cannot be chosen", row)
			}
			return row.Accessory
		}
	}
	t.Fatalf("no download row in %+v", rows)
	return ""
}

func awaitNoTimers(t *testing.T, clock *fake.Clock) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for clock.PendingTimers() != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("the page still ticks: %d timers", clock.PendingTimers())
		}
		time.Sleep(time.Millisecond)
	}
}
