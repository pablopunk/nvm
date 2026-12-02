package real

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
)

// paintOutRegions fills each region of the PNG at path with black and writes it back, so the pixels a capture took of
// a window that lay over the captured one never reach the text recognizer. Regions are in the picture's coordinates;
// a region outside the picture changes nothing, and with no region inside it the file is left as it is.
func paintOutRegions(path string, regions []image.Rectangle) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	picture, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return err
	}
	painted, changed := paintedOver(picture, regions)
	if !changed {
		return nil
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, painted); err != nil {
		return err
	}
	return os.WriteFile(path, encoded.Bytes(), 0o600)
}

// paintedOver returns picture with every region that overlaps it filled with black, and whether any did.
func paintedOver(picture image.Image, regions []image.Rectangle) (image.Image, bool) {
	bounds := picture.Bounds()
	var inside []image.Rectangle
	for _, region := range regions {
		if overlap := region.Add(bounds.Min).Intersect(bounds); !overlap.Empty() {
			inside = append(inside, overlap)
		}
	}
	if len(inside) == 0 {
		return picture, false
	}
	canvas := image.NewRGBA(bounds)
	draw.Draw(canvas, bounds, picture, bounds.Min, draw.Src)
	black := image.NewUniform(color.Black)
	for _, region := range inside {
		draw.Draw(canvas, region, black, image.Point{}, draw.Src)
	}
	return canvas, true
}
