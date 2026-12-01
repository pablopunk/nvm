package app

import "testing"

// Only a change from signed in to signed out counts as a sign-out: a sign-in, a repeated change and the first state
// do not.
func TestSignOutWatchReportsOnlyTheSignOut(t *testing.T) {
	watch := signOutWatch{}
	steps := []struct {
		signedIn, signedOut bool
	}{{false, false}, {true, false}, {true, false}, {false, true}, {false, false}, {true, false}}
	for i, step := range steps {
		if got := watch.signedOut(step.signedIn); got != step.signedOut {
			t.Fatalf("step %d (signed in %t): signedOut = %t; want %t", i, step.signedIn, got, step.signedOut)
		}
	}
}
