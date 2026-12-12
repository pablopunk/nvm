package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/palette"
)

func TestFormFooterNamesTheSubmitKeyOfEachPlatform(t *testing.T) {
	cases := []struct {
		goos string
		mod  ui.Modifiers
		key  string
	}{
		{goos: "darwin", mod: ui.Cmd, key: "⌘↵"},
		{goos: "linux", mod: ui.Ctrl, key: "⌃↵"},
		{goos: "windows", mod: ui.Ctrl, key: "⌃↵"},
	}
	for _, c := range cases {
		if got := formSaveHintOn(c.goos); got.Title != "Save" || got.Key != c.key {
			t.Errorf("%s form footer = %+v, want Save on %q", c.goos, got, c.key)
		}
		if got := palette.ModOn(c.goos); got != c.mod {
			t.Errorf("%s submit modifier = %v, want %v", c.goos, got, c.mod)
		}
	}
}
