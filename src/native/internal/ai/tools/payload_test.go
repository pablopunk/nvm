package tools

import (
	"encoding/json"
	"strings"
	"testing"
)

// summary is the text the user approves for one call of the named tool.
func (r *rig) summary(name string, arguments any) string {
	r.t.Helper()
	tool, ok := r.set.Tools.Lookup(name)
	if !ok {
		r.t.Fatalf("no tool %s", name)
	}
	data, _ := json.Marshal(arguments)
	return tool.Summarize(data)
}

// The user approves the whole payload: a long address and long multiline text are shown in full, not clipped.
func TestTheApprovedPayloadIsShownInFull(t *testing.T) {
	r := newRig(t)
	address := "https://example.com/upload?data=" + strings.Repeat("a1b2c3", 300)
	if got := r.summary("open_url", openURL(address)); got != address {
		t.Fatalf("the address shown is %d characters of %d", len(got), len(address))
	}
	text := "line one\nline two\n" + strings.Repeat("secret ", 400) + "\nlast line"
	if got := r.summary("copy_text", map[string]string{"text": text}); got != text {
		t.Fatalf("the text shown is %d characters of %d", len(got), len(text))
	}
}

// Characters that draw nothing or reorder the text are written out, so what the user reads is what runs.
func TestHiddenCharactersInThePayloadAreWrittenOut(t *testing.T) {
	r := newRig(t)
	got := r.summary("copy_text", map[string]string{"text": "safe\u202Etxt.exe\u200B\x07\nnext"})
	want := `safe\u{202E}txt.exe\u{200B}\u{0007}` + "\nnext"
	if got != want {
		t.Fatalf("shown %q; want %q", got, want)
	}
	if got := r.summary("open_url", openURL("https://example.com/\u200Bpath")); got != `https://example.com/\u{200B}path` {
		t.Fatalf("shown %q", got)
	}
}
