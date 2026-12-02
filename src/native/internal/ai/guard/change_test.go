package guard

import (
	"path/filepath"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform/testpath"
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
		{testpath.Abs("home", "U", "Documents", "x.txt"), false},
		{"~/LIBRARY/x.plist", false},
		{"~/Library\u200b/x.plist", false},
		{"~/App\u034fData/x", false},
		{"~/\uff21ppData/x", false},
		{"~/\u200b.ssh/config", false},
		{"~/Downloads/Tool.APP", false},
		{"~/Documents/Cafe\u0301.txt", true},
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

func TestIsDefaultIgnorableFollowsTheDerivedProperty(t *testing.T) {
	for _, r := range []rune{0x00AD, 0x034F, 0x200B, 0x200D, 0x2060, 0xFE0F, 0xE0001, 0x115F} {
		if !IsDefaultIgnorable(r) {
			t.Fatalf("U+%04X is default ignorable", r)
		}
	}
	for _, r := range []rune{'a', ' ', 0x0600, 0xFFF9, 0x13430, 0x0301} {
		if IsDefaultIgnorable(r) {
			t.Fatalf("U+%04X is not default ignorable", r)
		}
	}
}

// The home prefix compares byte for byte at a separator: a sibling that only shares its first letters, or differs in
// case, is outside on every OS, including Windows, where filepath.Rel folds case.
func TestRelativeBelowHomeComparesTheExactHomeAtASeparator(t *testing.T) {
	root := testpath.Abs("Users", "me")
	cases := []struct {
		path, relative string
		below          bool
	}{
		{root, "", true},
		{filepath.Join(root, "Documents", "x.txt"), filepath.Join("Documents", "x.txt"), true},
		{root + string(filepath.Separator), "", true},
		{testpath.Abs("Users", "ME", "Documents"), "", false},
		{testpath.Abs("Users", "me2", "Documents"), "", false},
		{testpath.Abs("Users"), "", false},
	}
	for _, tc := range cases {
		relative, below := relativeBelowHome(tc.path, root)
		if below != tc.below || relative != tc.relative {
			t.Fatalf("relativeBelowHome(%q) = %q, %v, want %q, %v", tc.path, relative, below, tc.relative, tc.below)
		}
	}
}
