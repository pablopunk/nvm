package extview

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strconv"
	"strings"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// compactCellHeight is one glyph tile's height in a compact grid, which draws the glyph alone, as the emoji picker does.
const compactCellHeight = 48

// gridSpecOf is the palette grid of the view: compact layouts draw glyph tiles, every other layout draws titled tiles.
func (s *Session) gridSpecOf() *palette.Grid {
	if s.view.Grid != nil && s.view.Grid.Layout == "compact" {
		return &palette.Grid{Columns: s.gridColumns(), Compact: true, CellHeight: compactCellHeight, Cell: drawCompactCell}
	}
	if s.view.Grid != nil && s.view.Grid.Layout == "wide" {
		ratio := gridAspectRatio(s.view.Grid.AspectRatio)
		return &palette.Grid{Columns: s.gridColumns(), CellHeight: 180, ImageAspectRatio: ratio, Cell: func(it search.Item) { drawWideGridCell(it, ratio) }}
	}
	return &palette.Grid{Columns: s.gridColumns(), CellHeight: gridCellHeight, Cell: drawGridCell}
}

// drawCompactCell draws the glyph of a tile alone, or its icon when it has no glyph.
func drawCompactCell(it search.Item) {
	if it.Glyph != "" {
		ui.Text(it.Glyph).Style(style.FontSize(26))
		return
	}
	design.Tile(design.TileData{Image: it.Image, ImageShape: it.ImageShape, Icon: it.Icon, Tone: it.Tone, Title: it.Title})
}

// selectionFooter is the left footer of a grid with SelectionFooter: the chosen tile's title and subtitle, or nothing.
func selectionFooter(chosen *search.Item) string {
	if chosen == nil {
		return ""
	}
	return chosen.Title + "  " + chosen.Subtitle
}

// gridCellHeight is one tile's height: the tile, a title line and the cell padding.
const gridCellHeight = 104

// defaultGridColumns is the column count of a grid that names none.
const defaultGridColumns = 4

// gridColumns is the view's column count, or the default when it names none or names a count the palette cannot fit.
func (s *Session) gridColumns() int {
	if s.view.Grid != nil {
		if s.view.Grid.Columns > 0 {
			return s.view.Grid.Columns
		}
		if s.view.Grid.Layout == "wide" {
			return 3
		}
	}
	return defaultGridColumns
}

// drawGridCell draws one tile: the glyph when the item has one, else its icon, then the title under it.
func drawGridCell(it search.Item) {
	k := design.Tokens()
	ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(8), style.Align(style.Center)).Children(func() {
		if it.Glyph != "" {
			ui.Text(it.Glyph).Style(style.FontSize(26))
		} else {
			design.Tile(design.TileData{Image: it.Image, ImageShape: it.ImageShape, Icon: it.Icon, Tone: it.Tone, Title: it.Title})
		}
		// TODO(mygo 1.0): .TextColor(k.Strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(it.Title).Style(style.FontSize(13), style.TextColor(k.Strong), style.Width(style.Fill), style.SingleLine(true))
		if it.Subtitle != "" {
			// TODO(mygo 1.0): .TextColor(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(it.Subtitle).Style(style.FontSize(11), style.TextColor(k.Secondary), style.Width(style.Fill), style.SingleLine(true))
		}
	})
}

// drawWideGridCell gives media images the space to be recognized at a glance.
func drawWideGridCell(it search.Item, ratio float32) {
	k := design.Tokens()
	ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(6)).Children(func() {
		if it.Image != nil {
			ui.Image(it.Image).Fit(ui.Cover).Style(style.Width(style.Fill), style.AspectRatio(ratio), style.Radius(8), style.Overflow(style.Clip))
		} else {
			ui.Row().Style(style.Width(style.Fill), style.AspectRatio(ratio), style.Align(style.Center), style.Justify(style.Center)).Children(func() { design.Tile(design.TileData{Icon: it.Icon, Tone: it.Tone, Title: it.Title}) })
		}
		// TODO(mygo 1.0): .TextColor(k.Strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(it.Title).Style(style.FontSize(13), style.TextColor(k.Strong), style.Width(style.Fill), style.SingleLine(true))
		if it.Subtitle != "" {
			// TODO(mygo 1.0): .TextColor(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(it.Subtitle).Style(style.FontSize(11), style.TextColor(k.Secondary), style.Width(style.Fill), style.SingleLine(true))
		}
	})
}

func gridAspectRatio(value string) float32 {
	parts := strings.Split(value, "/")
	if len(parts) == 2 {
		width, errWidth := strconv.ParseFloat(strings.TrimSpace(parts[0]), 32)
		height, errHeight := strconv.ParseFloat(strings.TrimSpace(parts[1]), 32)
		if errWidth == nil && errHeight == nil && width > 0 && height > 0 && width/height >= 0.25 && width/height <= 4 {
			return float32(width / height)
		}
	}
	return 16.0 / 9
}
