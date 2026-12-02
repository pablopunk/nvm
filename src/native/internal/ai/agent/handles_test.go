package agent

import "testing"

func TestAHandleResolvesOnlyInTheTurnAndKindThatIssuedIt(t *testing.T) {
	var turn, other Handles
	handle := turn.Issue("clipboard", "id-1", "v1")
	if again := turn.Issue("clipboard", "id-1", "v1"); again != handle {
		t.Fatalf("the same record got handles %q and %q", handle, again)
	}
	if id, version, issued := turn.Resolve("clipboard", handle); !issued || id != "id-1" || version != "v1" {
		t.Fatalf("resolve = %q, %q, %v", id, version, issued)
	}
	if _, _, issued := other.Resolve("clipboard", handle); issued {
		t.Fatal("another turn resolved the handle")
	}
	if _, _, issued := turn.Resolve("note", handle); issued {
		t.Fatal("a handle of one kind resolved as another")
	}
	for _, forged := range []string{"id-1", "clipboard-id-1", ""} {
		if _, _, issued := turn.Resolve("clipboard", forged); issued {
			t.Fatalf("the forged handle %q resolved", forged)
		}
	}
	if next := turn.Issue("clipboard", "id-2", "v1"); next == handle {
		t.Fatal("two records share a handle")
	}
}

func TestAnotherVersionOfARecordGetsAnotherHandle(t *testing.T) {
	var turn Handles
	before := turn.Issue("clipboard", "id-1", "v1")
	after := turn.Issue("clipboard", "id-1", "v2")
	if before == after {
		t.Fatal("two versions of one record share a handle")
	}
	if _, version, _ := turn.Resolve("clipboard", before); version != "v1" {
		t.Fatalf("the first handle resolves to version %q, want the version it was issued for", version)
	}
}
