package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// RowData is one list row. Every provider's row has this shape, so row height and rhythm stay the same.
type RowData struct {
	// Section, when set, is the header drawn above this row; callers set it only on the first row of a run.
	Section          string
	Title            string
	Subtitle         string
	Accessory        string
	Toggle, ToggleOn bool
	// Key, when set, draws its key cap at the end of the row, in place of Accessory.
	Key  string
	Tile TileData
	// Tone colors the tile, and the title when TintTitle or Prominent is set.
	Tone      string
	TintTitle bool
	// Prominent is the accent-tinted row (Automate); Selected is the row under the cursor of the list. IsSelected, when
	// set, is asked instead of Selected, so the selection plate follows the list's cursor without the row being made
	// again.
	Prominent  bool
	Selected   bool
	IsSelected func() bool
	// Disabled draws the row muted with no plate; Contextual draws it as a wrapped guidance line.
	Disabled   bool
	Contextual bool
	// ShowEnter draws the return glyph at the end of a selected row that has actions: with IsSelected, it shows while
	// the row is selected.
	ShowEnter bool
	// NoHoverWash leaves a plain row under the pointer undrawn. A list whose pointer movement chooses the row under it
	// shows that choice as the selection, so a second plate on a row the pointer merely rests on would be a second
	// highlight beside the cursor.
	NoHoverWash bool
	// Grip draws the drag handle at the end of a row the user can drag to another place in its list.
	Grip bool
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
			contextualRow(k, d)
			return
		}
		title, subtitle := rowInks(k, d)
		tile := d.Tile
		tile.Title, tile.Tone, tile.Prominent = d.Title, d.Tone, d.Prominent
		ui.Row().Style(s.Gap(10), s.Align(s.Center), rowPlate(k, d)).Children(func() {
			Tile(tile)
			ui.Column().Style(s.Grow(1)).Children(func() {
				ui.Text(d.Title).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(title), s.SingleLine(true))
				if d.Subtitle != "" {
					ui.Text(d.Subtitle).Style(s.FontSize(11), s.TextColor(subtitle), s.SingleLine(true))
				}
			})
			if d.Accessory != "" {
				ui.Text(d.Accessory).Style(s.FontSize(12), s.TextColor(k.Muted), s.SingleLine(true))
			}
			if d.Key != "" {
				Keycap(d.Key)
			}
			if d.Toggle {
				toggleIndicator(k, d.ToggleOn)
			} else if d.ShowEnter {
				rowEnterGlyph(k, d)
			}
			if d.Grip {
				ui.Icon(Icon("grip-vertical")).Style(s.FontSize(13), s.TextColor(k.Faint))
			}
		})
	})
}

// toggleIndicator follows the row action without introducing another focus target.
func toggleIndicator(k *TokenSet, on bool) {
	track, thumb := k.EdgeStrong, k.Secondary
	if on {
		track, thumb = k.AccentFill, k.AccentContrast
	}
	rail := ui.Row().Style(s.Width(ControlHeight), s.Height(KeyHeight), s.Radius(KeyRadius), s.Align(s.Center), s.Padding(0, 1), s.When(on, s.Justify(s.End)))
	Well(rail, k, track).Children(func() {
		knob := ui.Box().Style(s.Width(InnerRadius), s.Height(InnerRadius))
		Glossy(knob, thumb, InnerRadius/2, 0)
	})
}

// rowEnterGlyph is the return glyph of a row with actions: while the row is selected, when the row follows IsSelected.
func rowEnterGlyph(k *TokenSet, d RowData) {
	glyph := func() { ui.Icon(Icon("corner-down-left")).Style(s.FontSize(13), s.TextColor(k.Muted)) }
	if d.IsSelected == nil {
		glyph()
		return
	}
	ui.Show(d.IsSelected, glyph)
}

func contextualRow(k *TokenSet, d RowData) {
	ui.Column().Style(s.Gap(2), s.Padding(5, 8)).Children(func() {
		ui.Text(d.Title).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(k.Strong))
		if d.Subtitle != "" {
			ui.Text(d.Subtitle).Style(s.FontSize(11), s.TextColor(k.Secondary))
		}
	})
}

// rowInks are the title and subtitle colors of a row: faint when disabled, the tone when the title is tinted.
func rowInks(k *TokenSet, d RowData) (title, subtitle s.Color) {
	if d.Disabled {
		return k.Faint, k.Faint
	}
	title, subtitle = k.Strong, k.Tertiary
	if d.TintTitle || d.Prominent {
		if col, ok := k.Tones[d.Tone]; ok {
			title = col
		}
	}
	return title, subtitle
}

// rowInset is how far a row's tile sits from the plate's top, bottom and leading edge, so the tile reads as centred in
// the plate's rounded corner. The trailing side keeps more room for the accessory and the return glyph.
const (
	rowInset         = 5
	rowTrailingInset = 8
)

// rowPlate pads and rounds a row so its tile sits rowInset from three edges and the plate's corners are concentric
// with the tile's, and lays the plate the row is on: the selection plate while selected, else the accent tint of a
// prominent row or the wash under the pointer. A selected row's edge is a border that takes layout space, so the
// padding gives it up. A disabled row has no plate.
func rowPlate(k *TokenSet, d RowData) s.Attr {
	plate := s.Of(s.Radius(ImageRadius("", TileSize)+rowInset), rowPadding(0))
	if d.Disabled {
		return plate
	}
	unselected := s.Hover(s.Background(k.Wash))
	switch {
	case d.Prominent:
		unselected = s.Background(k.AccentSoft)
	case d.NoHoverWash:
		unselected = s.Of()
	}
	selected := s.Of(rowPadding(selectionEdgeWidth), selectedFillStyle(k, d.Prominent))
	if d.IsSelected != nil {
		return s.Of(plate, s.When(d.IsSelected, selected), s.When(rowUnselected(d.IsSelected), unselected))
	}
	return s.Of(plate, s.When(d.Selected, selected), s.When(!d.Selected, unselected))
}

func rowPadding(edge float32) s.Attr {
	return s.Padding(rowInset-edge, rowTrailingInset-edge, rowInset-edge, rowInset-edge)
}

func rowUnselected(isSelected func() bool) func() bool {
	return func() bool { return !isSelected() }
}
