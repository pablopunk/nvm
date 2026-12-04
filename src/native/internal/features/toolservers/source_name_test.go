package toolservers

import "testing"

// TestServerOfSourceReadsBackTheServerID: every id SourceOf writes, quotes and colons included, reads back; a name it
// did not write has no server.
func TestServerOfSourceReadsBackTheServerID(t *testing.T) {
	for _, id := range []string{"calculator", `odd "id": with:colons`, ""} {
		if got, ok := ServerOfSource(SourceOf(id, "launch", "bindings")); !ok || got != id {
			t.Errorf("ServerOfSource(SourceOf(%q)) = %q, %v", id, got, ok)
		}
	}
	for _, name := range []string{"files", "mcp:calculator", `mcp:"unterminated`} {
		if _, ok := ServerOfSource(name); ok {
			t.Errorf("ServerOfSource(%q) named a server", name)
		}
	}
}
