package guard

import (
	"path/filepath"
	"testing"
)

func TestCheckChangeAllowsOnlyPlainHomeFolders(t *testing.T) {
	g := newGuard(map[string]string{
		filepath.Join(home, "Documents", "keys"):  filepath.Join(home, ".ssh"),
		filepath.Join(home, "Documents", "conf"):  filepath.Join(home, ".config", "nevermind"),
		filepath.Join(home, "Documents", "etc"):   filepath.Join(home, "..", "..", "etc"),
		filepath.Join(home, ".notes"):             filepath.Join(home, "Documents"),
		filepath.Join(home, "Documents", "plain"): filepath.Join(home, "Desktop"),
	})
	cases := []struct {
		raw   string
		allow bool
	}{
		{"~/Documents/ai-test.txt", true},
		{filepath.Join(home, "Documents", "ai-test.txt"), true},
		{"~/Documents/plain/x.txt", true},
		{"~", false},
		{"~/.ssh/config", false},
		{"~/.config/nevermind/extensions/x/main.go", false},
		{"~/Documents/.hidden", false},
		{"~/Documents/keys/id", false},
		{"~/Documents/conf/settings.json", false},
		{"~/Documents/etc/hosts", false},
		{"~/.notes/x.txt", false},
		{"~/Documents/../.ssh/id", false},
		{"~/Library/Preferences/x.plist", false},
		{"~/AppData/Roaming/x", false},
		{"~/Applications/Tool.app/Contents/Info.plist", false},
		{"~/Downloads/Tool.app", false},
		{"../outside.txt", false},
		{"~/AppData./Roaming/x", false},
		{"~/Library /x", false},
		{"~/Documents/notes.txt:hidden", false},
	}
	for _, tc := range cases {
		path, decision := g.CheckChange(tc.raw, home)
		if decision.Allow != tc.allow {
			t.Fatalf("CheckChange(%q) = %+v, want allow=%v", tc.raw, decision, tc.allow)
		}
		if tc.allow && !filepath.IsAbs(path) {
			t.Fatalf("CheckChange(%q) path = %q, want an absolute path", tc.raw, path)
		}
		if !tc.allow && decision.Reason == "" {
			t.Fatalf("CheckChange(%q) refused without a reason", tc.raw)
		}
	}
}

func TestCheckChangeActsOnTheResolvedPath(t *testing.T) {
	g := newGuard(map[string]string{filepath.Join(home, "Documents", "plain"): filepath.Join(home, "Desktop")})
	path, decision := g.CheckChange("~/Documents/plain/x.txt", home)
	if !decision.Allow || path != filepath.Join(home, "Desktop", "x.txt") {
		t.Fatalf("CheckChange = %q, %+v, want the link's target", path, decision)
	}
}
