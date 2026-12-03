package manager

import (
	"context"
	"errors"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// TestATriggerRunReachesOnlyTheInstallationItWasPlannedFor replaces an extension between the command answer a
// trigger was planned from and its run: the run is refused, as is one that needs a capability the extension does not
// declare, and the current installation with its declaration is admitted.
func TestATriggerRunReachesOnlyTheInstallationItWasPlannedFor(t *testing.T) {
	h := newHarness(t)
	const id = "acme.good"
	contents := fixtureContents(t, id)
	if err := h.m.Install(id, contents, true); err != nil {
		t.Fatal(err)
	}
	h.waitRunning(id)
	planned := CommandTarget{ExtensionID: id, Origin: h.m.SnapshotIdentity(id), Requires: []api.Capability{api.CapabilityDesktopApps}}
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()
	invocation := api.Invocation{Ref: api.ActionRef{ID: "missing"}}

	if _, _, err := h.m.RunCommandFor(ctx, planned, invocation); errors.Is(err, ErrStaleCommandTarget) {
		t.Fatalf("the planned installation was refused: %v", err)
	}
	needsShell := planned
	needsShell.Requires = []api.Capability{api.CapabilityShell}
	if _, _, err := h.m.RunCommandFor(ctx, needsShell, invocation); !errors.Is(err, ErrStaleCommandTarget) {
		t.Fatalf("a run that needs an undeclared capability got %v, want ErrStaleCommandTarget", err)
	}

	if err := h.m.Uninstall(id); err != nil {
		t.Fatal(err)
	}
	if err := h.m.Install(id, contents, true); err != nil {
		t.Fatal(err)
	}
	h.waitRunning(id)
	if _, _, err := h.m.RunCommandFor(ctx, planned, invocation); !errors.Is(err, ErrStaleCommandTarget) {
		t.Fatalf("the replacement got the old installation's run: %v", err)
	}
}
