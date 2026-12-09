package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// RowData is one list row. Every provider's row has this shape, so row height and rhythm stay the same.
)

type RowData struct {
	// Section, when set, is the header drawn above this row; callers set it only on the first row of a run.
	Section   string
	Title     string
	Subtitle  string
	Accessory string
	// Key, when set, draws its key cap at the end of the row, in place of Accessory.
	Key  string
	Tile TileData
	// Tone colors the tile, and the title when TintTitle or Prominent is set.
	Tone      string
	TintTitle bool
	// Prominent is the accent-tinted row (Automate); Selected is the row under the cursor of the list.
	Prominent bool
	Selected  bool
	// Disabled draws the row muted with no plate; Contextual draws it as a wrapped guidance line.
	Disabled   bool
	Contextual bool
	// ShowEnter draws the return glyph at the end of a selected row that has actions.
	ShowEnter bool
	// NoHoverWash leaves a plain row under the pointer undrawn. A list whose pointer movement chooses the row under it
	// shows that choice as the selection, so a second plate on a row the pointer merely rests on would be a second
	// highlight beside the cursor.
	NoHoverWash bool
}

// Row draws one list row: tile, title over subtitle, an accessory at the end. A selected row sits on the warm
// selection plate with a faint gold edge; a prominent row carries the accent tint, stronger when selected; a
// plain row under the pointer takes a faint wash, weaker than the selection plate.
func Row(d RowData) {
	k := Tokens()
	ui.Column().Children(func() {
		if d.Section != "" {
			Section(d.Section)
		}
		if d.Contextual {
			ui.Column().Style(s.Gap(2), s.Padding(5, 8)).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.Strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(d.Title).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(k.Strong))
				if d.Subtitle != "" {
					// TODO(mygo 1.0): .TextColor(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(d.Subtitle).Style(s.FontSize(11), s.TextColor(k.Secondary))
				}
			})
			return
		}
		title, subtitle := k.Strong, k.Tertiary
		if d.TintTitle || d.Prominent {
			if col, ok := k.Tones[d.Tone]; ok {
				title = col
			}
		}
		rowEl := rowPlate(ui.Row().Style(s.Gap(10), s.Align(s.Center)), d.Selected)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		hovered := rowEl.Hovered()
		switch {
		case d.Disabled:
			title, subtitle = k.Faint, k.Faint
		case d.Selected:
			SelectedFill(rowEl, k, d.Prominent)
		case d.Prominent:
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			rowEl.Background(k.AccentSoft)
		case hovered && !d.NoHoverWash:
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			rowEl.Background(k.Wash)
		}
		tile := d.Tile
		tile.Title, tile.Tone, tile.Prominent = d.Title, d.Tone, d.Prominent
		rowEl.Children(func() {
			Tile(tile)
			ui.Column().Style(s.Grow(1)).Children(func() {
				// TODO(mygo 1.0): .TextColor(title) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(d.Title).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(title), s.SingleLine(true))
				if d.Subtitle != "" {
					// TODO(mygo 1.0): .TextColor(subtitle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(d.Subtitle).Style(s.FontSize(11), s.TextColor(subtitle), s.SingleLine(true))
				}
			})
			if d.Accessory != "" {
				// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(d.Accessory).Style(s.FontSize(12), s.TextColor(k.Muted), s.SingleLine(true))
			}
			if d.Key != "" {
				Keycap(d.Key)
			}
			if d.ShowEnter {
				// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(Icon("corner-down-left")).Style(s.FontSize(13), s.TextColor(k.Muted))
			}
		})
	})
}

// rowInset is how far a row's tile sits from the plate's top, bottom and leading edge, so the tile reads as centred in
// the plate's rounded corner. The trailing side keeps more room for the accessory and the return glyph.
const (
	rowInset         = 5
	rowTrailingInset = 8
)

// rowPlate pads and rounds a row so its tile sits rowInset from three edges and the plate's corners are concentric
// with the tile's. A selected row's edge is a border that takes layout space, so the padding gives it up.
func rowPlate(e ui.Element, selected bool) ui.Element {
	edge := float32(0)
	if selected {
		edge = selectionEdgeWidth
	}
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	return e.Radius(ImageRadius("", TileSize)+rowInset).
		Padding(rowInset-edge, rowTrailingInset-edge, rowInset-edge, rowInset-edge)
}
