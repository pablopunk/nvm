package app

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/appcommands"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/classifyimage"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/places"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/systemcommands"
	"github.com/pablopunk/nvm/native/internal/search"
)

type rootSearchFixture struct {
	id     string
	calls  atomic.Int32
	search func(context.Context)
}

func (f *rootSearchFixture) Manifest() api.Manifest {
	return api.Manifest{APIVersion: "1.0", Identity: api.Identity{ID: f.id, Title: f.id}}
}

func (f *rootSearchFixture) SearchItems(ctx api.Context, _ string) ([]api.Item, error) {
	f.calls.Add(1)
	if f.search != nil {
		f.search(ctx.Std())
	}
	return []api.Item{{ID: f.id, Title: f.id}}, nil
}

func TestTypedRootSearchDispatchesEachBuiltInOnce(t *testing.T) {
	p := goldenPalette(t)
	var fixtures []*rootSearchFixture
	var builtins []api.Extension
	for _, id := range []string{"nevermind.fixture-search", systemcommands.ID, appcommands.ID, places.ID, classifyimage.ID} {
		fixture := &rootSearchFixture{id: id}
		fixtures = append(fixtures, fixture)
		builtins = append(builtins, fixture)
	}
	p.exts.mgr.Store(newManagerWithFakes(t, managerFakes{}, builtins, nil, nil, nil))
	in := &rootInput{}
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		ignore := func(search.Batch) {}
		rootCommandsProvider(p, in).Search(ctx, "fixture", ignore)
		extensionProvider(p, in).Search(ctx, "fixture", ignore)
		for _, fixture := range fixtures {
			if count := fixture.calls.Load(); count != 1 {
				t.Errorf("search calls for %s = %d, want 1", fixture.id, count)
			}
		}
	})
}

func TestCancelledRootCommandSearchStopsBeforeNextBuiltIn(t *testing.T) {
	p := goldenPalette(t)
	first := &rootSearchFixture{id: systemcommands.ID}
	next := &rootSearchFixture{id: appcommands.ID}
	p.exts.mgr.Store(newManagerWithFakes(t, managerFakes{}, []api.Extension{first, next}, nil, nil, nil))
	synctest.Test(t, func(t *testing.T) {
		started := make(chan struct{})
		stopped := make(chan error, 1)
		first.search = func(ctx context.Context) {
			close(started)
			<-ctx.Done()
			stopped <- context.Cause(ctx)
		}
		superseded := errors.New("query superseded")
		ctx, cancel := context.WithCancelCause(context.Background())
		defer cancel(nil)
		var emitted bool
		returned := make(chan struct{})
		go func() {
			defer close(returned)
			rootCommandsProvider(p, &rootInput{}).Search(ctx, "fixture", func(search.Batch) { emitted = true })
		}()
		<-started
		cancel(superseded)
		synctest.Wait()
		select {
		case cause := <-stopped:
			if cause != superseded {
				t.Errorf("built-in cancellation = %v, want %v", cause, superseded)
			}
		default:
			t.Error("built-in search missed query cancellation")
		}
		select {
		case <-returned:
			if emitted {
				t.Error("cancelled command provider published a batch")
			}
		default:
			t.Error("command provider missed query cancellation")
		}
		if count := next.calls.Load(); count != 0 {
			t.Errorf("search calls for next built-in = %d, want 0", count)
		}
	})
}
