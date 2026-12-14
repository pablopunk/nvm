package extai_test

import (
	"context"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/extai"
	"github.com/pablopunk/nvm/native/internal/ai/extai/extaitest"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/fixtures"
)

func routeLookups(rig *extaitest.Rig) int {
	lookups := 0
	for _, request := range rig.Backend.Requests() {
		if request.Path == fixtures.ActiveModelPath {
			lookups++
		}
	}
	return lookups
}

func completeFast(t *testing.T, rig *extaitest.Rig) {
	t.Helper()
	if _, err := rig.Service.Complete(context.Background(), extai.Call{Options: api.AIOptions{Model: api.ModelFast}, Prompt: "hi"}); err != nil {
		t.Fatalf("complete: %v", err)
	}
}

// A dictation prepares the fast route when the recording starts, so the cleanup when it stops sends only the reply
// request: the route lookup is a whole backend round trip.
func TestACallAfterPrepareSkipsTheRouteLookup(t *testing.T) {
	rig := extaitest.New(t)
	if err := rig.Service.Warm(context.Background(), api.AIOptions{Model: api.ModelFast}); err != nil {
		t.Fatalf("warm: %v", err)
	}
	completeFast(t, rig)
	completeFast(t, rig)
	if got := routeLookups(rig); got != 1 {
		t.Fatalf("route lookups = %d, want only the prepare's", got)
	}
	if got := len(chatBodies(rig)); got != 2 {
		t.Fatalf("reply requests = %d, want both calls sent", got)
	}
}

func TestAResolvedRouteIsLookedUpAgainOnceItIsOld(t *testing.T) {
	rig := extaitest.New(t)
	completeFast(t, rig)
	rig.Set.Clock.Jump(11 * time.Minute)
	completeFast(t, rig)
	if got := routeLookups(rig); got != 2 {
		t.Fatalf("route lookups = %d, want a new lookup for an old route", got)
	}
}

func TestEachTierResolvesItsOwnRoute(t *testing.T) {
	rig := extaitest.New(t)
	if err := rig.Service.Warm(context.Background(), api.AIOptions{Model: api.ModelSmart}); err != nil {
		t.Fatalf("warm: %v", err)
	}
	completeFast(t, rig)
	if got := routeLookups(rig); got != 2 {
		t.Fatalf("route lookups = %d, want the fast call to resolve its own tier", got)
	}
}

// Another account signed in to the same backend keeps the backend client, and must not reuse the route the first
// account resolved: routes depend on the account's plan.
func TestAnotherAccountOnTheSameBackendLooksTheRouteUpAgain(t *testing.T) {
	rig := extaitest.New(t)
	completeFast(t, rig)
	rig.SwitchAccount("grace")
	completeFast(t, rig)
	if got := routeLookups(rig); got != 2 {
		t.Fatalf("route lookups = %d, want the second account to resolve its own route", got)
	}
}

// A cleanup prepares again right before it asks, to read consent after the lookup: a warm route makes that free.
func TestPreparingAWarmRouteLooksNothingUp(t *testing.T) {
	rig := extaitest.New(t)
	for range 2 {
		if err := rig.Service.Warm(context.Background(), api.AIOptions{Model: api.ModelFast}); err != nil {
			t.Fatalf("warm: %v", err)
		}
	}
	if got := routeLookups(rig); got != 1 {
		t.Fatalf("route lookups = %d, want the second prepare to reuse the first", got)
	}
}
