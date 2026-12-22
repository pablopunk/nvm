package layers

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// desktopName matches a desktop, or a tool or variable that belongs to one, in a name or a string. GNOME and KDE are
// absent: the code that reads their panels and files asks a standard, not the desktop.
var desktopName = regexp.MustCompile(`(?i)hyprland|hyprctl|hyprbars|omarchy|umbriel|noctalia|swaymsg|swaysock|niri`)

// desktopHomes are where a desktop may be named: its adapter, the list of adapters, the low-level query for the focused
// app (paste sits below the adapters), and the sample rows of the design gallery.
var desktopHomes = []string{
	"internal/desktop/*/*",
	"internal/desktop/*/*/*",
	"internal/platform/real/focused_app_*.go",
	"internal/design/gallery_widgets.go",
}

func mayNameADesktop(file string) bool {
	for _, home := range desktopHomes {
		if ok, _ := path.Match(home, file); ok {
			return true
		}
	}
	return false
}

// desktopNamesIn returns the identifiers and strings of a file that name a desktop. Comments may name one.
func desktopNamesIn(filename string, src []byte) ([]string, error) {
	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return nil, err
	}
	var found []string
	report := func(pos token.Pos, text string) {
		if desktopName.MatchString(text) {
			found = append(found, fset.Position(pos).String()+": "+text)
		}
	}
	ast.Inspect(parsed, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.Ident:
			report(n.Pos(), n.Name)
		case *ast.BasicLit:
			if n.Kind == token.STRING {
				report(n.Pos(), n.Value)
			}
		}
		return true
	})
	return found, nil
}

// TestOnlyDesktopAdaptersNameADesktop keeps workarounds for one desktop out of the regular code: they belong to its
// adapter, behind the contract of internal/desktop.
func TestOnlyDesktopAdaptersNameADesktop(t *testing.T) {
	root := filepath.Join("..", "..")
	scanned := 0
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && entry.Name() == "testdata" {
			return filepath.SkipDir
		}
		relative, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if entry.IsDir() || !strings.HasSuffix(relative, ".go") || strings.HasSuffix(relative, "_test.go") || mayNameADesktop(relative) {
			return nil
		}
		src, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		scanned++
		found, err := desktopNamesIn(relative, src)
		for _, name := range found {
			t.Errorf("%s: only a desktop's adapter may name it; see internal/desktop", name)
		}
		if desktopName.MatchString(path.Base(relative)) {
			t.Errorf("%s: a file named for a desktop belongs in its adapter; see internal/desktop", relative)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if scanned == 0 {
		t.Fatal("no files were scanned")
	}
}

func TestDesktopNamesAreFoundInCodeButNotInComments(t *testing.T) {
	src := "package app\n\n// Hyprland is fine here.\nvar onHyprland = env(\"HYPRLAND_INSTANCE_SIGNATURE\")\n"
	found, err := desktopNamesIn("example.go", []byte(src))
	if err != nil || len(found) != 2 {
		t.Fatalf("found %v, %v", found, err)
	}
}
