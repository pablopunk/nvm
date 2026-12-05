// Package menubarglyphs holds the pictures of the Nevermind menu bar item, one per menuBarIconStyle, so the menu bar
// draws them and the settings page shows them beside each style.
package menubarglyphs

import "embed"

//go:embed *.png
var files embed.FS

// PNG is the @2x picture of a style's glyph, with its optional -white suffix, or nil when there is none.
func PNG(glyph string) []byte {
	data, err := files.ReadFile(FileName(glyph))
	if err != nil {
		return nil
	}
	return data
}

// FileName is the file a glyph's @2x picture is kept in.
func FileName(glyph string) string {
	return "nevermind-" + glyph + "@2x.png"
}

// Themed is a glyph's picture on a light and on a dark background: a tinted glyph has a white variant for dark
// backgrounds, and a colored glyph is the same on both. Both are nil for a glyph with no picture.
func Themed(glyph string) (light, dark []byte) {
	light, dark = PNG(glyph), PNG(glyph+"-white")
	if dark == nil {
		dark = light
	}
	return light, dark
}
