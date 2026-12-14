package golden

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"sync"
)

// update rewrites goldens instead of comparing them: go test -run '^TestName$' -update .
var update = flag.Bool("update", false, "rewrite golden hashes under testdata/golden instead of comparing")

var review = flag.Bool("golden-review", false, "save rendered PNGs in the ignored _review directory")

// goldenRoot is where goldens and failure artifacts live, relative to the test's package directory.
// Tests of this package point it at a temporary directory so that they never touch the repository goldens.
var goldenRoot = filepath.Join("testdata", "golden")

const failuresDirectory = "_failures"

func themeName(dark bool) string {
	if dark {
		return "dark"
	}
	return "light"
}

// variantOf names the appearance and scale of a render, as in light.1x.
func variantOf(opts Options) string {
	return fmt.Sprintf("%s.%gx", themeName(opts.Dark), opts.Scale)
}

func packageDirectoryName() string {
	wd, err := os.Getwd()
	if err != nil {
		return "unknown"
	}
	return filepath.Base(wd)
}

func toRGBA(img image.Image) *image.RGBA {
	bounds := img.Bounds()
	rgba := image.NewRGBA(bounds)
	draw.Draw(rgba, bounds, img, bounds.Min, draw.Src)
	return rgba
}

// storedFrame returns a render as it reads back from its PNG. A PNG keeps translucent pixels un-premultiplied,
// so a render compared raw with a golden differs from it by rounding wherever a pixel is translucent. Comparing
// both in the stored form keeps a strict comparison exact.
func storedFrame(img *image.RGBA) (*image.RGBA, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("encode frame: %w", err)
	}
	decoded, err := png.Decode(&buf)
	if err != nil {
		return nil, fmt.Errorf("decode frame: %w", err)
	}
	return toRGBA(decoded), nil
}

func encodeFrame(img *image.RGBA) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeFrame(dir, key string, frame []byte) error {
	path := filepath.Join(goldenRoot, dir)
	if err := os.MkdirAll(path, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(path, key+".png"), frame, 0o644)
}

// Parallel subtests can update different entries in the same manifest.
var manifestMu sync.Mutex

func baseline(path, key, digest string, refresh bool) (string, error) {
	manifestMu.Lock()
	defer manifestMu.Unlock()
	entries := map[string]string{}
	data, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(data, &entries); err != nil {
			return "", fmt.Errorf("%s: %w", path, err)
		}
		if entries == nil {
			return "", fmt.Errorf("%s: expected a hash map", path)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if !refresh {
		return entries[key], nil
	}
	entries[key] = digest
	data, err = json.MarshalIndent(entries, "", "\t")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return digest, os.WriteFile(path, append(data, '\n'), 0o644)
}
