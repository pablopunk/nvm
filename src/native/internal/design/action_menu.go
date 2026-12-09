package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// MenuRow is one action of an ActionMenu.
)

type MenuRow struct {
	Title string
	// Key is the action's shortcut, already spelled for the platform. Empty when it has none.
	Key string
	// Enter draws the return glyph in place of a key: the default action of the row.
	Enter    bool
	Selected bool
	// Disabled draws the action muted, with Subtitle beneath it as the reason it cannot run. Choosing it does nothing.
	Disabled bool
	Subtitle string
	// Header draws Title as the header of a menu group, such as View: muted, with no selection, hover or click.
	Header bool
}

// MenuEvents is what the pointer did on an ActionMenu this frame: the row clicked and the row under the pointer, each
// -1 when none.
type MenuEvents struct {
	Clicked   int
	Hovered   int
	Submitted bool
	X, Y      float32
}

// ActionMenu draws the action menu of a row (Ctrl+K) as a popover over the pane. Each action is a row; the selected one
// sits on the selection plate, a row under the pointer takes the wash of a list row, and the shortcut or return glyph sits
// at the end. It reports the row the pointer clicked or rests on, so the palette can run or choose it.
func ActionMenu(rows []MenuRow) MenuEvents {
	return actionMenu(func() []MenuRow { return rows }, nil)
}

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// MenuSearch owns the search and scroll state of a searchable action popover.
type MenuSearch struct {
	Query     *string
	Input     *ui.Handle
	Scroll    *ui.ScrollState
	Reveal    *bool
	MaxHeight float32
	Changed   func()
	OnKey     func(ui.TextKey) bool
}

// SearchableActionMenu builds rows after the field changes, so filtering, selection and Enter share one snapshot. The
// host chooses the row under a moving pointer, so a row the pointer merely rests on takes no plate of its own.
func SearchableActionMenu(search MenuSearch, rows func() []MenuRow) MenuEvents {
	return actionMenu(rows, &search)
}

func actionMenu(rowsFor func() []MenuRow, search *MenuSearch) MenuEvents {
	k := Tokens()
	events := MenuEvents{Clicked: -1, Hovered: -1}
	Popover(ActionPlacement, func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if search != nil {
			ui.Row().Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(8), s.Align(s.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(Icon("search")).Style(s.FontSize(13), s.TextColor(k.Muted))
				// TODO(mygo 1.0): .TextColor(k.Strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .PlaceholderColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
				input := ui.TextInputBase(search.Query).
					Placeholder("Search actions…").OnTextKey(search.OnKey).Bind(search.Input).Style(s.Grow(1), s.FontSize(13), s.TextColor(k.Strong), s.PlaceholderColor(k.Muted)).Label("Search actions")
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if input.Changed() && search.Changed != nil {
					search.Changed()
				}
				// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
				events.Submitted = input.Submitted()
			})
			Etched()
		}
		rows := rowsFor()
		drawRows := func() {
			if len(rows) == 0 {
				// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("No matching actions").Style(s.FontSize(12), s.TextColor(k.Muted), s.Padding(10))
			}
			for i, r := range rows {
				if r.Header {
					PlatePadding(ui.Row().Style(s.Align(s.Center)), false, 6, 10).Children(func() {
						// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(r.Title).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(k.Muted), s.SingleLine(true))
					})
					continue
				}
				rowEl := PlatePadding(ui.Row().Style(s.Radius(8), s.Align(s.Center), s.Gap(8)), r.Selected, 6, 10)
				if search != nil && search.Reveal != nil && *search.Reveal && r.Selected {
					// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
					rowEl.ScrollIntoView()
				}
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				hovered := rowEl.Hovered()
				switch {
				case r.Selected:
					SelectedFill(rowEl, k, false)
				case hovered && search == nil:
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					rowEl.Background(k.Wash)
				}
				if hovered {
					events.Hovered = i
					// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
					x, y, _ := rowEl.PointerPosition()
					bounds := rowEl.Bounds()
					events.X, events.Y = bounds.X+x, bounds.Y+y
				}
				rowEl.Children(func() {
					if r.Subtitle != "" {
						describedMenuContent(k, r)
						return
					}
					// TODO(mygo 1.0): .TextColor(actionTitleColor(k, r)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(r.Title).Style(s.FontSize(13), s.TextColor(actionTitleColor(k, r)), s.Grow(1), s.SingleLine(true))
					switch {
					case r.Key != "":
						// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(r.Key).Style(s.FontSize(11), s.FontWeight(500), s.TextColor(k.Muted), s.SingleLine(true))
					case r.Enter:
						// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(Icon("corner-down-left")).Style(s.FontSize(12), s.TextColor(k.Muted))
					}
				})
				// TODO(mygo 1.0): this handler changes events.Clicked, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				rowEl.OnClick(func() {
					events.Clicked = i
				})
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if search == nil {
			drawRows()
		} else {
			// TODO(mygo 1.0): .MaxHeight(search.MaxHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(search.MaxHeight), s.MinHeight(0)).Scrollbars(false).TrackScroll(search.Scroll).Children(drawRows)
		}
	})
	return events
}

// describedMenuContent keeps descriptive or disabled text beneath the action title.
func describedMenuContent(k *TokenSet, r MenuRow) {
	ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(actionTitleColor(k, r)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(r.Title).Style(s.FontSize(13), s.TextColor(actionTitleColor(k, r)), s.Grow(1), s.SingleLine(true))
			if r.Key != "" {
				// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(r.Key).Style(s.FontSize(11), s.TextColor(k.Muted))
			} else if r.Enter {
				// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(Icon("corner-down-left")).Style(s.FontSize(12), s.TextColor(k.Muted))
			}
		})
		// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(r.Subtitle).Style(s.FontSize(11), s.TextColor(k.Muted), s.SingleLine(true))
	})
}

// actionTitleColor is the title color of a menu row: strong for an action that runs, muted for one that is disabled.
func actionTitleColor(k *TokenSet, r MenuRow) s.Color {
	if r.Disabled {
		return k.Muted
	}
	return k.Strong
}
