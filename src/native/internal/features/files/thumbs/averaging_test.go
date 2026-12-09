package thumbs

import (
	"image"
	"image/color"
	"testing"
)

// TestFitInsideAveragesTheSourcePixelsEachPixelCovers checks that a fine black and white checkerboard shrinks to an even
// gray, as an averaging scaler draws it, rather than to the black or white a nearest-pixel scaler would pick.
func TestFitInsideAveragesTheSourcePixelsEachPixelCovers(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 400, 200))
	for y := range 200 {
		for x := range 400 {
			value := uint8(0)
			if (x+y)%2 == 0 {
				value = 255
			}
			src.SetNRGBA(x, y, color.NRGBA{R: value, G: value, B: value, A: 255})
		}
	}
	out := fitInside(src, 100)
	if got := out.Bounds().Size(); got != image.Pt(100, 50) {
		t.Fatalf("scaled to %v, want 100x50", got)
	}
	got := out.NRGBAAt(10, 10)
	if got.R < 120 || got.R > 136 || got.A != 255 {
		t.Fatalf("pixel = %+v, want mid gray", got)
	}
}

// TestFitInsideKeepsTheColorOfHalfTransparentPixels checks that averaging premultiplied pixels does not darken a
// translucent picture's color.
func TestFitInsideKeepsTheColorOfHalfTransparentPixels(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 200, 200))
	for i := 0; i < len(src.Pix); i += 4 {
		src.Pix[i], src.Pix[i+1], src.Pix[i+2], src.Pix[i+3] = 200, 100, 50, 128
	}
	got := fitInside(src, 50).NRGBAAt(5, 5)
	if diff(got.R, 200) > 2 || diff(got.G, 100) > 2 || diff(got.B, 50) > 2 || diff(got.A, 128) > 1 {
		t.Fatalf("pixel = %+v, want about {200 100 50 128}", got)
	}
}

func diff(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}

// TestRowReferenceRendersAtRowEdge checks that a row's file reference asks for tile size and other references keep
// their own sizes.
func TestRowReferenceRendersAtRowEdge(t *testing.T) {
	file := "file:///Users/me/shot.png"
	if got := ReferenceEdge(RowReference(file)); got != RowEdge {
		t.Fatalf("row edge = %d, want %d", got, RowEdge)
	}
	if got := ReferenceEdge(GridReference(file)); got != GridEdge {
		t.Fatalf("grid edge = %d, want %d", got, GridEdge)
	}
	if got := ReferenceEdge(file); got != PreviewEdge {
		t.Fatalf("plain edge = %d, want %d", got, PreviewEdge)
	}
	if got := RowReference(GridReference(file)); got != GridReference(file) {
		t.Fatalf("row reference of a grid reference = %q, want it unchanged", got)
	}
	for _, ref := range []string{"https://example.test/a.png", "data:image/png;base64,AAAA", "/Users/me/shot.png"} {
		if got := RowReference(ref); got != ref {
			t.Fatalf("RowReference(%q) = %q, want it unchanged", ref, got)
		}
	}
}
