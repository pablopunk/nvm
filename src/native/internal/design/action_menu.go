package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// MenuRow is one action of an ActionMenu.
type MenuRow struct {
	Title string
	// Key is the action's shortcut, already spelled for the platform. Empty when it has none.
	Key string
	// Enter draws the return glyph in place of a key: the default action of the row.
	Enter    bool
	Selected bool
	// IsSelected, when set, is asked instead of Selected, so the selection plate follows the menu's choice without the
	// row being made again.
	IsSelected func() bool
	// Disabled draws the action muted, with Subtitle beneath it as the reason it cannot run. Choosing it does nothing.
	Disabled bool
	Subtitle string
	// Header draws Title as the header of a menu group, such as View: muted, with no selection, hover or click.
	Header bool
}

// MenuActions is what the pointer does on the rows of an ActionMenu, by the index of the row in the rows given.
type MenuActions struct {
	// OnClick runs when a row is clicked.
	OnClick func(row int)
	// OnPointerMove runs when the pointer moves over a row. A row that moves under a resting pointer, as the list
	// scrolls or filters, does not run it.
	OnPointerMove func(row int)
}

// ActionMenu draws the action menu of a row (Ctrl+K) as a popover over the pane. Each action is a row; the selected one
// sits on the selection plate, a row under the pointer takes the wash of a list row, and the shortcut or return glyph sits
// at the end. The rows are drawn as given; the caller re-makes the menu when they change.
func ActionMenu(rows []MenuRow, on MenuActions) {
	Popover(ActionPlacement, func() {
		menuRows(rows, on, menuLook{hoverWash: true})
	})
}

// MenuSearch owns the search field and the scroll state of a searchable action popover.
type MenuSearch struct {
	Query *ui.Signal[string]
	// Input, when set, receives the search field, for the caller to focus it or read its selection.
	Input  **ui.TextInputElement
	Scroll *ui.ScrollState
	// Reveal reports, as a row is made selected or becomes selected, whether it scrolls into view.
	Reveal func() bool
	// MaxHeight is the tallest the list of rows grows before it scrolls; it may follow the window.
	MaxHeight func() float32
	// OnChange runs after the user edits the query, OnSubmit when Enter is pressed in the field.
	OnChange func()
	OnSubmit func()
	OnKey    func(ui.TextKey) bool
}

// SearchableActionMenu draws the action popover with a search field over its rows. rows runs in a ui.Dynamic, so the
// rows are made again whenever a signal it reads changes: filtering, selection and Enter share one snapshot. The host
// chooses the row under a moving pointer, so a row the pointer merely rests on takes no plate of its own.
func SearchableActionMenu(search MenuSearch, rows func() []MenuRow, on MenuActions) {
	k := Tokens()
	Popover(ActionPlacement, func() {
		menuSearchField(k, search)
		Etched()
		scroll := ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(menuMaxHeight(search)), s.MinHeight(0)).Scrollbars(false)
		if search.Scroll != nil {
			scroll = scroll.TrackScroll(search.Scroll)
		}
		scroll.Children(func() {
			ui.Dynamic(func() {
				menuRows(rows(), on, menuLook{reveal: search.Reveal})
			})
		})
	})
}

// menuMaxHeight is the binding of the list's height cap: the caller's, or 300 DIPs.
func menuMaxHeight(search MenuSearch) func() float32 {
	if search.MaxHeight != nil {
		return search.MaxHeight
	}
	return func() float32 { return 300 }
}

func menuSearchField(k *TokenSet, search MenuSearch) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Icon(Icon("search")).Style(s.FontSize(13), s.TextColor(k.Muted))
		input := ui.TextInputBase(search.Query).Placeholder("Search actions…")
		if search.OnKey != nil {
			input = input.OnTextKey(search.OnKey)
		}
		if search.OnChange != nil {
			input = input.OnChange(search.OnChange)
		}
		if search.OnSubmit != nil {
			input = input.OnSubmit(search.OnSubmit)
		}
		if search.Input != nil {
			*search.Input = input
		}
		input.Style(s.Grow(1), s.FontSize(13), s.TextColor(k.Strong), s.PlaceholderColor(k.Muted)).Label("Search actions")
	})
}

// menuLook is how a menu's rows react: a plain menu washes the row under the pointer, a searchable one scrolls its
// selected row into view when the host asks.
type menuLook struct {
	hoverWash bool
	reveal    func() bool
}

func menuRows(rows []MenuRow, on MenuActions, look menuLook) {
	k := Tokens()
	if len(rows) == 0 {
		ui.Text("No matching actions").Style(s.FontSize(12), s.TextColor(k.Muted), s.Padding(10))
	}
	for i, r := range rows {
		if r.Header {
			menuHeader(k, r)
			continue
		}
		menuRow(k, i, r, on, look)
	}
}

func menuHeader(k *TokenSet, r MenuRow) {
	PlatePadding(ui.Row().Style(s.Align(s.Center)), false, 6, 10).Children(func() {
		ui.Text(r.Title).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(k.Muted), s.SingleLine(true))
	})
}

func menuRow(k *TokenSet, i int, r MenuRow, on MenuActions, look menuLook) {
	var rowEl ui.Element
	if r.IsSelected != nil {
		rowEl = followedMenuRow(k, r.IsSelected, look)
	} else {
		rowEl = PlatePadding(ui.Row().Style(s.Radius(8), s.Align(s.Center), s.Gap(8)), r.Selected, 6, 10)
		switch {
		case r.Selected:
			SelectedFill(rowEl, k, false)
		case look.hoverWash:
			rowEl.Style(s.Hover(s.Background(k.Wash)))
		}
		if r.Selected && look.reveal != nil && look.reveal() {
			rowEl.ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
	}
	if on.OnPointerMove != nil {
		rowEl.OnPointerMove(func(x, y float32) { on.OnPointerMove(i) })
	}
	if on.OnClick != nil {
		rowEl.OnClick(func() { on.OnClick(i) })
	}
	rowEl.Children(func() {
		if r.Subtitle != "" {
			describedMenuContent(k, r)
			return
		}
		ui.Text(r.Title).Style(s.FontSize(13), s.TextColor(actionTitleColor(k, r)), s.Grow(1), s.SingleLine(true))
		switch {
		case r.Key != "":
			ui.Text(r.Key).Style(s.FontSize(11), s.FontWeight(500), s.TextColor(k.Muted), s.SingleLine(true))
		case r.Enter:
			ui.Icon(Icon("corner-down-left")).Style(s.FontSize(12), s.TextColor(k.Muted))
		}
	})
}

// followedMenuRow is a menu row whose plate follows isSelected, and which scrolls into view as it becomes selected
// when the host asks.
func followedMenuRow(k *TokenSet, isSelected func() bool, look menuLook) ui.Element {
	rowEl := ui.Row().Style(s.Radius(8), s.Align(s.Center), s.Gap(8), platePadding(6, 10),
		s.When(isSelected, selectedPlatePadding(6, 10), selectedFillStyle(k, false)))
	if look.reveal != nil {
		ui.Watch(isSelected, func(selected, _ bool) {
			if selected && look.reveal() {
				rowEl.ScrollIntoView(ui.ScrollIntoViewOptions{})
			}
		})
	}
	return rowEl
}

// describedMenuContent keeps descriptive or disabled text beneath the action title.
func describedMenuContent(k *TokenSet, r MenuRow) {
	ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(r.Title).Style(s.FontSize(13), s.TextColor(actionTitleColor(k, r)), s.Grow(1), s.SingleLine(true))
			if r.Key != "" {
				ui.Text(r.Key).Style(s.FontSize(11), s.TextColor(k.Muted))
			} else if r.Enter {
				ui.Icon(Icon("corner-down-left")).Style(s.FontSize(12), s.TextColor(k.Muted))
			}
		})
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
