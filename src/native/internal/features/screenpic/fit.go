package screenpic

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"

	xdraw "golang.org/x/image/draw"
)

// ErrTooLarge is a picture that cannot fit the limits at the lowest quality tried.
var ErrTooLarge = errors.New("screenpic: the picture does not fit")

// Limits are the bounds of one picture: its longest side in pixels and its encoded size in bytes.
type Limits struct {
	MaxDimension int
	MaxBytes     int
}

// ChatMessage fits a picture to what one chat message carries: the chat's longest side and half its per-image bytes, so
// a picture leaves room beside it.
var ChatMessage = Limits{MaxDimension: 2048, MaxBytes: 1 << 20}

// jpegQualities are tried from the best down; the first encoding within MaxBytes wins.
var jpegQualities = []int{85, 70, 55, 40}

// Fit decodes the PNG in data, scales it down so its longest side is within limits, and encodes it as JPEG at the best
// quality that fits limits.MaxBytes. It returns the encoded bytes and their MIME type. A picture that is not a PNG is an
// error, and one that still does not fit at the lowest quality is ErrTooLarge.
func Fit(data []byte, limits Limits) ([]byte, string, error) {
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", err
	}
	scaled := scaleWithin(flattened(decoded), limits.MaxDimension)
	for _, quality := range jpegQualities {
		var out bytes.Buffer
		if err := jpeg.Encode(&out, scaled, &jpeg.Options{Quality: quality}); err != nil {
			return nil, "", err
		}
		if out.Len() <= limits.MaxBytes {
			return out.Bytes(), "image/jpeg", nil
		}
	}
	return nil, "", ErrTooLarge
}

// flattened paints src over white as RGBA, so a transparent window edge does not turn black in a JPEG.
func flattened(src image.Image) *image.RGBA {
	out := image.NewRGBA(src.Bounds())
	draw.Draw(out, out.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(out, out.Bounds(), src, src.Bounds().Min, draw.Over)
	return out
}

// scaleWithin returns src scaled to have its longest side at most limit, keeping its aspect ratio; a picture already
// within limit is returned as it is.
func scaleWithin(src *image.RGBA, limit int) image.Image {
	width, height := src.Bounds().Dx(), src.Bounds().Dy()
	longest := max(width, height)
	if limit <= 0 || longest <= limit {
		return src
	}
	newWidth, newHeight := max(1, width*limit/longest), max(1, height*limit/longest)
	dst := image.NewRGBA(image.Rect(0, 0, newWidth, newHeight))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Src, nil)
	return dst
}
