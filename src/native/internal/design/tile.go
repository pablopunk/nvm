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
		// TODO(mygo 1.0): .Radius(ImageRadius(d.ImageShape, TileSize)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
			// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			key.Radius(8).Background(k.Interactive).Border(1, k.EdgeSubtle).InsetShadow(0, 1, 0, 0, k.Hi)
		}
		key.Children(func() { tileSymbol(d, fg) })
	}
}

// tileSymbol draws the icon of a key, or its letters when it has none.
func tileSymbol(d TileData, fg s.Color) {
	c := ui.Current()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if d.Busy && !c.Preferences().ReduceMotion {
		ui.Spinner()
		return
	}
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
