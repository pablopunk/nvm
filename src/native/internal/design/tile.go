package design

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TileSize is the side of a row's icon tile, in DIPs.
const TileSize = 32

// TileData is the icon of a row. The first of these that is set wins: a preview image, the file's own icon,
// a Lucide icon, then the one or two letters of Glyph (or of Title).
type TileData struct {
	Image *ui.Bitmap
	// ImageShape is the corners of Image: square, rounded (the default) or circle.
	ImageShape string
	FileIcon   *ui.Bitmap
	Icon       string
	Glyph      string
	Title      string
	// Tone tints a glyph or icon with the named tone; Prominent gives the tile the gold key.
	Tone      string
	Prominent bool
	// Busy draws a spinner in place of the icon while the row's work runs. Reduced motion keeps the icon.
	Busy bool
}

// ImageRadius is the corner radius of a picture of the given size with the named shape.
func ImageRadius(shape string, size float32) float32 {
	switch shape {
	case "square", "none":
		return 0
	case "circle":
		return size / 2
	}
	return 8
}

// Tile draws a row's icon: a 32 by 32 tile, either a picture or a small raised key with a tinted symbol.
func Tile(d TileData) {
	k := Tokens()
	switch {
	case d.Image != nil:
		ui.Image(d.Image).Fit(ui.Cover).Style(s.Width(TileSize), s.Height(TileSize), s.Radius(ImageRadius(d.ImageShape, TileSize)), s.Overflow(s.Clip))
	case d.FileIcon != nil:
		// The icon is larger than the tile; negative margins keep its layout box at the tile's size, so it stays centred
		// on the keys above and below instead of spilling right and down.
		bleed := float32(FileIconSize-TileSize) / -2
		ui.Row().Style(s.Width(TileSize), s.Height(TileSize), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Image(d.FileIcon).Style(s.Width(FileIconSize), s.Height(FileIconSize), s.Margin(bleed))
		})
	default:
		fg := k.Secondary
		if col, ok := k.Tones[d.Tone]; ok {
			fg = col
		}
		key := ui.Row().Style(s.Width(TileSize), s.Height(TileSize), s.Align(s.Center), s.Justify(s.Center))
		if d.Prominent {
			Glossy(key, k.AccentFill, 8, 0)
			fg = k.AccentContrast
		} else {
			key.Style(s.Radius(8), s.Background(k.Interactive), edge(k.EdgeSubtle), s.Shadow(s.BoxShadow{Y: 1, Color: k.Hi, Inset: true}))
		}
		key.Children(func() { tileSymbol(d, fg) })
	}
}

// tileSymbol draws the icon of a key, or its letters when it has none. A busy tile spins in place of them, unless the
// desktop asks for less motion.
func tileSymbol(d TileData, fg s.Color) {
	if !d.Busy {
		tileGlyph(d, fg)
		return
	}
	c := ui.Current()
	ui.Show(func() bool { return !c.Preferences().ReduceMotion }, func() { ui.Spinner() }, func() { tileGlyph(d, fg) })
}

func tileGlyph(d TileData, fg s.Color) {
	if d.Icon != "" {
		ui.Icon(Icon(d.Icon)).Style(s.FontSize(17), s.TextColor(fg))
		return
	}
	glyph := d.Glyph
	if glyph == "" {
		glyph = d.Title
	}
	runes := []rune(strings.ToUpper(glyph))
	ui.Text(string(runes[:min(2, len(runes))])).Style(s.FontSize(12), s.FontWeight(700), s.TextColor(fg))
}
