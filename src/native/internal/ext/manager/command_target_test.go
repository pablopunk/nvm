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

// TestAViewsActionReachesOnlyTheInstallationThatDrewIt reinstalls an extension between drawing a row and running its
// action: the action is refused, and one the new installation issued is not.
func TestAViewsActionReachesOnlyTheInstallationThatDrewIt(t *testing.T) {
	h := newHarness(t)
	const id = "acme.good"
	contents := fixtureContents(t, id)
	if err := h.m.Install(id, contents, true); err != nil {
		t.Fatal(err)
	}
	h.waitRunning(id)
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()
	expired := func(installation any) bool {
		t.Helper()
		_, failure, err := h.m.Run(ctx, id, api.Invocation{Ref: api.ActionRef{ID: "missing"}, Installation: installation})
		if err != nil {
			t.Fatal(err)
		}
		return failure != nil && failure.Message == errInstallationReplaced.Error()
	}
	drew := h.m.SnapshotIdentity(id)
	if expired(drew) {
		t.Fatal("the installation that drew the view was refused")
	}
	if err := h.m.Uninstall(id); err != nil {
		t.Fatal(err)
	}
	if err := h.m.Install(id, contents, true); err != nil {
		t.Fatal(err)
	}
	h.waitRunning(id)
	if !expired(drew) {
		t.Fatal("the replacement got the old view's action")
	}
	if expired(h.m.SnapshotIdentity(id)) {
		t.Fatal("the current installation was refused")
	}
}
