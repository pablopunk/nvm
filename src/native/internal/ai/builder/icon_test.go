package builder

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// Every extension the builder writes names its own icon, one the palette draws.
func TestAWriteNeedsADrawableIcon(t *testing.T) {
	for manifest, want := range map[string]string{
		`{"apiVersion":"1.0","id":"user.clock","title":"Clock"}`:                          `"icon"`,
		`{"apiVersion":"1.0","id":"user.clock","title":"Clock","icon":"not-an-icon"}`:     "not a Lucide icon",
		`{"apiVersion":"1.0","id":"user.clock","title":"Clock","icon":"thermometer-sun"}`: "",
	} {
		extensions := newFakeExtensions()
		w := New(newFakeConversation(builderChat("chat-1")), extensions, synchronous)
		args, _ := json.Marshal(map[string]any{"manifest": manifest, "source": "package main\n\nfunc SearchItems() {}\n"})
		_, err := writeForTest(w, context.Background(), "chat-1", args)
		switch {
		case want == "" && err != nil:
			t.Errorf("%s: %v", manifest, err)
		case want != "" && (err == nil || !strings.Contains(err.Error(), want)):
			t.Errorf("%s: err = %v, want %s", manifest, err, want)
		}
	}
}
