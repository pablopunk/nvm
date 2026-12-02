package app

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/enablement"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/store"
)

// countingCommandsProbe counts how many times the manager asks it for its commands.
type countingCommandsProbe struct {
	shortcutCommandProbe
	listed *atomic.Int32
}

func (p countingCommandsProbe) Commands(ctx api.Context) ([]api.Command, error) {
	p.listed.Add(1)
	return p.shortcutCommandProbe.Commands(ctx)
}

// A palette search reads the commands the manager already knows. Even when a refresh is due it schedules no discovery,
// so no extension code runs because the AI searched.
func TestPaletteSearchSchedulesNoCommandDiscovery(t *testing.T) {
	services := fake.NewSet()
	state, err := store.Open(services.FS, services.Clock, "/state")
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	probe := countingCommandsProbe{shortcutCommandProbe{calls: make(chan api.Invocation, 1), identity: "nevermind.search-probe"}, new(atomic.Int32)}
	m, err := manager.New(manager.Ports{Files: services.FS, Clock: services.Clock}, "/extensions", enablement.Open(state), manager.Options{BuiltIns: []api.Extension{probe}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	app := &App{Palette: palette.New(palette.Options{}), ports: services.Ports()}
	app.exts.mgr.Store(m)
	app.exts.settled.settle()
	m.CachedCommands()
	waitForKnownCommands(t, m)

	services.Clock.Jump(time.Minute)
	if targets := app.extensionCommandTargets(); len(targets) != 1 || targets[0].hit.Item.Title != "Declared primary" {
		t.Fatalf("the search found %+v; want the known command", targets)
	}
	time.Sleep(50 * time.Millisecond)
	if listed := probe.listed.Load(); listed != 1 {
		t.Fatalf("a palette search asked the extension for its commands; listings = %d, want 1", listed)
	}
	m.CachedCommands()
	for probe.listed.Load() == 1 {
		time.Sleep(time.Millisecond)
	}
}

func waitForKnownCommands(t *testing.T, m *manager.Manager) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for len(m.KnownCommands()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the manager never learned the probe's commands")
		}
		time.Sleep(time.Millisecond)
	}
}
