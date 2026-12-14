package golden

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	paper    = s.Hex("#f5f2eb")
	inkBlack = s.Hex("#101010")
)

// markerView draws a paper window and, when marked, one pixel at (10, 10) in mark.
func markerView(marked bool, mark s.Color) func() {
	return func() {
		ui.Box().Style(s.Width(320), s.Height(240), s.Background(paper)).Children(func() {
			if marked {
				ui.Box().Style(s.Position(s.Absolute), s.Left(10), s.Top(10), s.Width(1), s.Height(1), s.Background(mark))
			}
		})
	}
}

// harnessOptions is the window every harness test renders, in its own group.
var harnessOptions = Options{Group: "harness", Width: 320, Height: 240}

// useTempRoot points goldens at a temporary directory for the rest of the test.
func useTempRoot(t *testing.T) string {
	t.Helper()
	previous := goldenRoot
	goldenRoot = t.TempDir()
	t.Cleanup(func() { goldenRoot = previous })
	return goldenRoot
}

// setUpdate forces the update flag for the rest of the test, whatever go test was given.
func setUpdate(t *testing.T, value bool) {
	t.Helper()
	previous := *update
	*update = value
	t.Cleanup(func() { *update = previous })
}

func checkWith(t *testing.T, name string, view func(), opts Options) (outcome, error) {
	t.Helper()
	return check(name, view, withDefaults(opts), t.Name())
}

func writeBaseline(t *testing.T) {
	t.Helper()
	setUpdate(t, true)
	if _, err := checkWith(t, "base", markerView(false, inkBlack), harnessOptions); err != nil {
		t.Fatalf("write baseline: %v", err)
	}
	setUpdate(t, false)
}

func TestIdenticalFramesPass(t *testing.T) {
	root := useTempRoot(t)
	writeBaseline(t)
	if _, err := checkWith(t, "base", markerView(false, inkBlack), harnessOptions); err != nil {
		t.Fatalf("identical frame failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, failuresDirectory)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a passing check wrote failure artifacts: %v", err)
	}
}

func TestOnePixelChangeFailsAndWritesActual(t *testing.T) {
	root := useTempRoot(t)
	writeBaseline(t)
	_, err := checkWith(t, "base", markerView(true, inkBlack), harnessOptions)
	if err == nil || !strings.Contains(err.Error(), "expected SHA-256") {
		t.Fatalf("one pixel change: %v", err)
	}
	path := filepath.Join(root, failuresDirectory, "harness.base.light.1x.actual.png")
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := png.Decode(file); err != nil {
		t.Fatal(err)
	}
}

func TestMissingGoldenFailsWithUpdateHint(t *testing.T) {
	useTempRoot(t)
	setUpdate(t, false)
	_, err := checkWith(t, "absent", markerView(false, inkBlack), harnessOptions)
	if err == nil {
		t.Fatal("a missing golden passed")
	}
	for _, want := range []string{"does not exist", "-update", "absent.light.1x"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("missing golden error %q does not contain %q", err, want)
		}
	}
	if _, statErr := os.Stat(filepath.Join(goldenRoot, "harness", "sha256.json")); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("a failed check created the golden: %v", statErr)
	}
}

func TestUpdatePreservesOtherHashesAndMatchesReviewImage(t *testing.T) {
	root := useTempRoot(t)
	writeBaseline(t)
	setUpdate(t, true)
	previous := *review
	*review = true
	t.Cleanup(func() { *review = previous })
	result, err := checkWith(t, "fresh", markerView(true, inkBlack), harnessOptions)
	if err != nil || !result.updated {
		t.Fatalf("update: %+v %v", result, err)
	}
	data, err := os.ReadFile(result.path)
	if err != nil {
		t.Fatal(err)
	}
	var entries map[string]string
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatal(err)
	}
	frame, err := os.ReadFile(filepath.Join(root, "_review", "harness.fresh.light.1x.png"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries["fresh.light.1x"] != fmt.Sprintf("%x", sha256.Sum256(frame)) {
		t.Fatalf("unexpected hashes: %v", entries)
	}
	setUpdate(t, false)
	if _, err := checkWith(t, "base", markerView(false, inkBlack), harnessOptions); err != nil {
		t.Fatal(err)
	}
}

func TestSizeMismatchFails(t *testing.T) {
	useTempRoot(t)
	writeBaseline(t)
	narrow := harnessOptions
	narrow.Width = 200
	if _, err := checkWith(t, "base", markerView(false, inkBlack), narrow); err == nil {
		t.Fatal("size change passed")
	}
}

func TestNamesCannotEscapeTheGroup(t *testing.T) {
	useTempRoot(t)
	setUpdate(t, false)
	for _, name := range []string{"", "../escape", "nested/name", `back\slash`} {
		if _, err := checkWith(t, name, markerView(false, inkBlack), harnessOptions); err == nil {
			t.Errorf("golden name %q was accepted", name)
		}
	}
}

func TestWindowDefaults(t *testing.T) {
	defaults := withDefaults(Options{})
	if defaults.Width != 320 || defaults.Height != 240 || defaults.Scale != 1 {
		t.Fatalf("window defaults = %+v", defaults)
	}
}

func TestVariantNames(t *testing.T) {
	if got := variantOf(Options{Dark: true, Scale: 2}); got != "dark.2x" {
		t.Fatalf("variantOf = %q, want dark.2x", got)
	}
	if got := subtestName(false, 1); got != "light-1x" {
		t.Fatalf("subtestName = %q, want light-1x", got)
	}
	if got := rootTestName("TestA/light-1x"); got != "TestA" {
		t.Fatalf("rootTestName = %q, want TestA", got)
	}
}
