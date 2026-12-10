package widgetstrip

import (
	"slices"
	"testing"
)

func TestArrangePutsTheUsersOrderFirstAndKeepsTheRest(t *testing.T) {
	l := OpenLayout(nil)
	all := []string{"a", "b", "c"}
	if got := l.Arrange(all); !slices.Equal(got, all) {
		t.Fatalf("no order: %v", got)
	}
	l.PutFirst([]string{"c", "gone"})
	if got := l.Arrange(all); !slices.Equal(got, []string{"c", "a", "b"}) {
		t.Fatalf("c first: %v", got)
	}
	if !l.Move("a", all, 1) {
		t.Fatal("a could not move right")
	}
	if got := l.Arrange(all); !slices.Equal(got, []string{"c", "b", "a"}) {
		t.Fatalf("a moved right: %v", got)
	}
	if l.Move("c", all, -1) || l.Move("a", all, 1) || l.Move("x", all, 1) {
		t.Fatal("a move past an end or of an unknown id moved")
	}
}

func TestWidgetsShowUntilHidden(t *testing.T) {
	l := OpenLayout(nil)
	if !l.Shown("a") {
		t.Fatal("a new extension's widgets are hidden")
	}
	l.SetShown("a", false)
	if l.Shown("a") {
		t.Fatal("hidden widgets still show")
	}
	l.SetShown("a", true)
	if !l.Shown("a") {
		t.Fatal("shown widgets stay hidden")
	}
}
