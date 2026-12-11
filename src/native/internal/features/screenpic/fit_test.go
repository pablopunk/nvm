package screenpic

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func pngOf(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 90, A: 255})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestAPictureLargerThanTheLimitIsScaledDownKeepingItsShape(t *testing.T) {
	data, mime, err := Fit(pngOf(t, 400, 200), Limits{MaxDimension: 100, MaxBytes: 1 << 20})
	if err != nil || mime != "image/jpeg" {
		t.Fatalf("Fit = %q, %v; want a JPEG", mime, err)
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width != 100 || config.Height != 50 {
		t.Fatalf("size = %dx%d, %v; want 100x50", config.Width, config.Height, err)
	}
}

func TestAPictureWithinTheLimitsKeepsItsSize(t *testing.T) {
	data, _, err := Fit(pngOf(t, 40, 30), Limits{MaxDimension: 100, MaxBytes: 1 << 20})
	config, _ := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width != 40 || config.Height != 30 {
		t.Fatalf("size = %dx%d, %v; want 40x30", config.Width, config.Height, err)
	}
}

func TestAPictureThatCannotFitTheByteLimitIsRefused(t *testing.T) {
	if _, _, err := Fit(pngOf(t, 300, 300), Limits{MaxDimension: 300, MaxBytes: 10}); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v; want ErrTooLarge", err)
	}
}

func TestSomethingThatIsNotAPNGIsAnError(t *testing.T) {
	if _, _, err := Fit([]byte("nope"), Limits{MaxDimension: 10, MaxBytes: 10}); err == nil {
		t.Fatal("want an error for bytes that are not a PNG")
	}
}
