package real

import (
	"image"
	"image/color"
	"testing"
)

func TestOnlyTheRegionsInsideThePictureArePainted(t *testing.T) {
	picture := image.NewRGBA(image.Rect(0, 0, 10, 10))
	for x := range 10 {
		for y := range 10 {
			picture.Set(x, y, color.White)
		}
	}
	if _, changed := paintedOver(picture, []image.Rectangle{image.Rect(20, 20, 30, 30)}); changed {
		t.Fatal("a region outside the picture changed it")
	}
	painted, changed := paintedOver(picture, []image.Rectangle{image.Rect(5, 5, 30, 30)})
	if !changed {
		t.Fatal("a region over the picture changed nothing")
	}
	if r, _, _, _ := painted.At(7, 7).RGBA(); r != 0 {
		t.Fatal("the overlapping part was not painted")
	}
	if r, _, _, _ := painted.At(2, 2).RGBA(); r == 0 {
		t.Fatal("a pixel outside the region was painted")
	}
}
