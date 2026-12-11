package design

import "testing"

// The palette draws every Lucide name, not only the drawings it tunes itself, and falls back in the order given.
func TestEveryLucideNameIsDrawn(t *testing.T) {
	for _, name := range []string{"puzzle", "cloud-sun", "thermometer-sun", "rocket", "activity-square"} {
		if !HasIcon(name) {
			t.Errorf("%s is not drawn", name)
		}
	}
	if HasIcon("not-a-lucide-icon") {
		t.Error("an unknown name is drawn")
	}
	if got := FirstIcon("not-a-lucide-icon", "", "rocket"); got != "rocket" {
		t.Errorf("FirstIcon = %q, want rocket", got)
	}
	if got := FirstIcon("not-a-lucide-icon", ""); got != "puzzle" {
		t.Errorf("FirstIcon = %q, want the puzzle piece", got)
	}
}
