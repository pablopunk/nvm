package agent

import "testing"

func TestAHandleResolvesOnlyInTheTurnAndKindThatIssuedIt(t *testing.T) {
	var turn, other Handles
	handle := turn.Issue("clipboard", "id-1")
	if again := turn.Issue("clipboard", "id-1"); again != handle {
		t.Fatalf("the same record got handles %q and %q", handle, again)
	}
	if id, issued := turn.Resolve("clipboard", handle); !issued || id != "id-1" {
		t.Fatalf("resolve = %q, %v", id, issued)
	}
	if _, issued := other.Resolve("clipboard", handle); issued {
		t.Fatal("another turn resolved the handle")
	}
	if _, issued := turn.Resolve("note", handle); issued {
		t.Fatal("a handle of one kind resolved as another")
	}
	for _, forged := range []string{"id-1", "clipboard-id-1", ""} {
		if _, issued := turn.Resolve("clipboard", forged); issued {
			t.Fatalf("the forged handle %q resolved", forged)
		}
	}
	if next := turn.Issue("clipboard", "id-2"); next == handle {
		t.Fatal("two records share a handle")
	}
}
