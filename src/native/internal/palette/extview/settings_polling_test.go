package extview

import (
	"context"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/search"
)

// pollingHarness runs a refreshing settings page on a fake clock. Each tick reaches the test through ui, and each refresh
// waits in refreshes until the test answers it.
type pollingHarness struct {
	t         *testing.T
	clock     *fake.Clock
	ui        chan func()
	refreshes []pendingRefresh
	session   *Session
	page      *palette.View
	palette   *palette.Palette
	host      *fakeHost
}

// visibilityWindow is a palette window that is visible between Show and Hide.
type visibilityWindow struct {
	editWindow
	visible *bool
}

func (w visibilityWindow) Show()           { *w.visible = true }
func (w visibilityWindow) Hide()           { *w.visible = false }
func (w visibilityWindow) IsVisible() bool { return *w.visible }

type pendingRefresh struct {
	ctx  context.Context
	done func(api.Result, *api.Failure)
}

func newPollingHarness(t *testing.T) *pollingHarness {
	h := &pollingHarness{t: t, clock: fake.NewClock(), ui: make(chan func(), 8)}
	deps := Deps{Clock: h.clock, OnUI: func(fn func()) { h.ui <- fn }, InvokeRefresh: h.recordRefresh}
	h.session = NewSession(deps, "nevermind.dictation", downloadPage("Download", true))
	h.host = &fakeHost{}
	h.page = h.session.Open(h.host)
	t.Cleanup(h.session.close)
	visible := false
	root := &palette.View{Title: "Root", Search: func(string) []search.Item { return nil }}
	h.palette = palette.New(palette.Options{Root: root, Clock: fake.NewClock(), Synchronous: true})
	h.palette.Attach(visibilityWindow{visible: &visible})
	h.palette.Show()
	h.palette.Push(h.page)
	return h
}

func (h *pollingHarness) recordRefresh(ctx context.Context, _ string, _ api.Invocation, done func(api.Result, *api.Failure)) {
	h.refreshes = append(h.refreshes, pendingRefresh{ctx: ctx, done: done})
}

// tick advances the clock by one interval and runs the tick it delivers on the UI thread.
func (h *pollingHarness) tick() {
	h.t.Helper()
	h.clock.AwaitTimers(1)
	h.clock.Advance(time.Second)
	select {
	case fn := <-h.ui:
		fn()
	case <-time.After(5 * time.Second):
		h.t.Fatal("no tick reached the UI thread")
	}
}

// awaitNoTicker waits until the page's ticker has stopped.
func (h *pollingHarness) awaitNoTicker() {
	h.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for h.clock.PendingTimers() != 0 {
		if time.Now().After(deadline) {
			h.t.Fatalf("the ticker still runs: %d timers", h.clock.PendingTimers())
		}
		time.Sleep(time.Millisecond)
	}
}

// stopsAndCancels checks that the ticks stopped and the refresh in flight was cancelled, and that its late result does
// not change the page.
func (h *pollingHarness) stopsAndCancels() {
	h.t.Helper()
	h.awaitNoTicker()
	if h.refreshes[0].ctx.Err() == nil {
		h.t.Fatal("the refresh in flight was not cancelled when the page stopped being active")
	}
	finished := downloadPage("Retry Download", false)
	h.refreshes[0].done(api.Result{View: &finished}, nil)
	if h.session.view.Refresh == nil {
		h.t.Fatal("a cancelled refresh replaced the page")
	}
}

// Covering a refreshing settings page stops its ticks and cancels the refresh in flight. Popping the page above makes
// it active again: it refreshes at once and the ticks come back.
func TestACoveredSettingsPageStopsPollingUntilItIsRevealed(t *testing.T) {
	h := newPollingHarness(t)
	h.tick()
	h.palette.Push(&palette.View{Title: "Cover", Search: func(string) []search.Item { return nil }})
	h.stopsAndCancels()

	h.palette.Pop()
	if len(h.refreshes) != 2 {
		t.Fatalf("refreshes = %d; want one at once when the page is revealed", len(h.refreshes))
	}
	h.refreshes[1].done(api.Result{View: &h.session.view}, nil)
	h.tick()
	if len(h.refreshes) != 3 {
		t.Fatalf("refreshes = %d; want the ticks back after the page is revealed", len(h.refreshes))
	}
}

// Hiding the palette stops the page's ticks and cancels the refresh in flight. The next Show starts on the root, so the
// page never polls again.
func TestHidingThePaletteStopsASettingsPagePolling(t *testing.T) {
	h := newPollingHarness(t)
	h.tick()
	h.palette.Hide()
	h.stopsAndCancels()
	h.palette.Show()
	if h.clock.PendingTimers() != 0 || len(h.refreshes) != 1 {
		t.Fatalf("timers %d, refreshes %d; want the page to stay quiet after the palette shows again", h.clock.PendingTimers(), len(h.refreshes))
	}
}

// Popping the page stops its ticks for good.
func TestPoppingASettingsPageStopsItsPolling(t *testing.T) {
	h := newPollingHarness(t)
	h.tick()
	h.palette.Pop()
	h.awaitNoTicker()
	h.page.OnActive(true)
	if h.clock.PendingTimers() != 0 || len(h.refreshes) != 1 {
		t.Fatalf("timers %d, refreshes %d; want a popped page never to poll again", h.clock.PendingTimers(), len(h.refreshes))
	}
}

// A refresh whose page no longer refreshes, such as a download that finished, stops the ticks.
func TestASettingsPageStopsPollingWhenItsRefreshEnds(t *testing.T) {
	h := newPollingHarness(t)
	h.tick()
	finished := downloadPage("Download", false)
	h.refreshes[0].done(api.Result{View: &finished}, nil)
	h.awaitNoTicker()
	if h.session.view.Refresh != nil {
		t.Fatal("the page kept its refresh after the download finished")
	}
}

// Each settings row carries its row id, and a refresh that brings the same page again does not redraw it.
func TestAnUnchangedSettingsRefreshDoesNotRedrawThePage(t *testing.T) {
	h := newPollingHarness(t)
	if rows := h.page.Search(""); len(rows) != 1 || rows[0].ID != "engine" {
		t.Fatalf("rows %+v; want the engine row with its id", rows)
	}
	h.tick()
	same := downloadPage("Download", true)
	h.refreshes[0].done(api.Result{View: &same}, nil)
	if h.host.refresh != 0 {
		t.Fatalf("host refreshes = %d; want none for a page that did not change", h.host.refresh)
	}
	h.tick()
	moved := downloadPage("Retry Download", true)
	h.refreshes[1].done(api.Result{View: &moved}, nil)
	if h.host.refresh != 1 {
		t.Fatalf("host refreshes = %d; want one for a page that changed", h.host.refresh)
	}
}

// A tick already queued on the UI thread when the page is covered is dropped when it runs: it belongs to a ticker that
// stopped, so it never refreshes the covered page.
func TestATickQueuedBeforeTheCoverDoesNotRefreshTheCoveredPage(t *testing.T) {
	h := newPollingHarness(t)
	h.tick()
	h.refreshes[0].done(api.Result{View: &h.session.view}, nil)
	h.clock.AwaitTimers(1)
	h.clock.Advance(time.Second)
	var queued func()
	select {
	case queued = <-h.ui:
	case <-time.After(5 * time.Second):
		t.Fatal("no tick reached the UI thread")
	}
	h.palette.Push(&palette.View{Title: "Cover", Search: func(string) []search.Item { return nil }})
	h.awaitNoTicker()
	queued()
	if len(h.refreshes) != 1 {
		t.Fatalf("refreshes = %d; want the queued tick dropped while the page is covered", len(h.refreshes))
	}
}
