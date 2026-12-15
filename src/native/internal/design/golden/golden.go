package golden

import (
	"crypto/sha256"
	"fmt"
	"image"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	defaultWidth  = 320
	defaultHeight = 240
)

// Options selects the window a view is rendered in.
type Options struct {
	// Group names the directory under testdata/golden/ that holds the goldens. Empty means the name of
	// the test's package directory.
	Group string
	// Width and Height are the window's size in DIPs. Zero means 320 by 240.
	Width, Height int
	// Scale is the device pixels per DIP. Zero means 1.
	Scale float32
	// Dark renders the dark appearance instead of the light one.
	Dark bool
	// Advance moves the fake clock forward after the first frame, then renders again, so that a view that
	// animates (a reply still fading in, a list scrolling to its end) is compared in its settled state.
	Advance time.Duration
	// Interact drives the view after it settles, then renders again: it moves the pointer to a hover, sets
	// the window's vibrancy, or moves the focus. The frame it renders is compared like any other.
	Interact func(tt *ui.Tester)
}

// outcome reports what check did besides passing or failing.
type outcome struct {
	path    string
	updated bool
}

// Assert renders view in the window opts describes and compares the frame with the golden for name.
// With -update it writes the golden instead of comparing. It fails the test on a mismatch, a missing
// golden or a size mismatch. Failed renders are saved under testdata/golden/_failures/.
func Assert(t *testing.T, name string, view func(), opts Options) {
	t.Helper()
	requireGoldenHost(t)
	result, err := check(name, view, withDefaults(opts), t.Name())
	if err != nil {
		t.Fatal(err)
	}
	if result.updated {
		t.Logf("updated golden %s", result.path)
	}
}

// AssertMatrix runs Assert for the light and the dark appearance at 1x and 2x, as the subtests
// light-1x, light-2x, dark-1x and dark-2x. The Dark and Scale fields of opts are replaced.
func AssertMatrix(t *testing.T, name string, view func(), opts Options) {
	t.Helper()
	requireGoldenHost(t)
	for _, dark := range []bool{false, true} {
		for _, scale := range []float32{1, 2} {
			variant := opts
			variant.Dark = dark
			variant.Scale = scale
			t.Run(subtestName(dark, scale), func(t *testing.T) {
				Assert(t, name, view, variant)
			})
		}
	}
}

// goldenHost is the only OS whose text rendering matches the committed goldens: Linux with the Debian 13 fonts the
// CI job and the rig image install. Other systems draw text with their own fonts and rasterizers.
const goldenHost = "linux"

// requireGoldenHost skips the calling test when the host is not goldenHost. Every comparison in this package calls
// it, so tests that render views never repeat a platform check of their own.
func requireGoldenHost(t *testing.T) {
	t.Helper()
	if runtime.GOOS != goldenHost {
		t.Skipf("golden %s: goldens are rendered on %s with Debian 13 fonts; %s draws text differently, so the frame is not compared", t.Name(), goldenHost, runtime.GOOS)
	}
}

func subtestName(dark bool, scale float32) string {
	return fmt.Sprintf("%s-%gx", themeName(dark), scale)
}

func withDefaults(opts Options) Options {
	if opts.Group == "" {
		opts.Group = packageDirectoryName()
	}
	if opts.Width == 0 {
		opts.Width = defaultWidth
	}
	if opts.Height == 0 {
		opts.Height = defaultHeight
	}
	if opts.Scale == 0 {
		opts.Scale = 1
	}
	return opts
}

// check renders view and compares it with the golden for name. testName is the test's name, for the hint
// that tells how to create a missing golden.
func check(name string, view func(), opts Options, testName string) (outcome, error) {
	if name == "" || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return outcome{}, fmt.Errorf("golden name %q must be a plain file name", name)
	}
	actual, err := storedFrame(render(view, opts))
	if err != nil {
		return outcome{}, err
	}

	frame, err := encodeFrame(actual)
	if err != nil {
		return outcome{}, err
	}
	path := filepath.Join(goldenRoot, opts.Group, "sha256.json")
	key := name + "." + variantOf(opts)
	result := outcome{path: path}
	if *review {
		if err := writeFrame("_review", opts.Group+"."+key, frame); err != nil {
			return result, err
		}
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(frame))
	want, err := baseline(path, key, digest, *update)
	if err != nil {
		return result, err
	}
	if *update || want == digest {
		result.updated = *update
		return result, nil
	}
	if err := writeFrame(failuresDirectory, opts.Group+"."+key+".actual", frame); err != nil {
		return result, err
	}
	if want == "" {
		return result, fmt.Errorf("golden %s does not exist in %s, create it with go test -run '^%s$' -update in the package directory", key, path, rootTestName(testName))
	}
	return result, fmt.Errorf("%s in %s: expected SHA-256 %s, got %s", key, path, want, digest)
}

func render(view func(), opts Options) *image.RGBA {
	tt := ui.NewTesterWith(view, float32(opts.Width), float32(opts.Height), ui.TesterOptions{Dark: opts.Dark})
	tt.SetScale(opts.Scale)
	tt.Frame()
	if opts.Advance > 0 {
		tt.Advance(opts.Advance)
		tt.Frame()
	}
	if opts.Interact != nil {
		opts.Interact(tt)
		tt.Frame()
	}
	return tt.Image()
}

// rootTestName returns the top-level test a subtest name belongs to, so that -run matches it.
func rootTestName(testName string) string {
	root, _, _ := strings.Cut(testName, "/")
	return root
}
