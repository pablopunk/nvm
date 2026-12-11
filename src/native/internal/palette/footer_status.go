package palette

import (
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
)

// footerLook is what the footer shows, compared whole: the footer is made again only when it changes.
type footerLook struct {
	name                  string
	hideName              bool
	control               footerControl
	filter                string
	primary, secondary    design.KeyHint
	hasPrimary, hasSecond bool
	secondaryOpensActions bool
	hint                  string
}

type footerControl uint8

const (
	controlNone footerControl = iota
	controlView
	controlFilter
)

// dragToReorderHint tells the user the rows of a reorderable list move by dragging.
const dragToReorderHint = "Drag to Reorder"

// footer is the status bar: where you are, and what Enter and the action menu do.
func (p *Palette) footer(v *View) {
	ui.DynamicOn(func() footerLook { p.revision(); return p.footerLook(v) }, func(look footerLook) {
		design.Footer(p.footerData(v, look))
	})
}

// footerLook is the footer of view v now.
func (p *Palette) footerLook(v *View) footerLook {
	name := viewTitle(v)
	if v.Footer != nil {
		name = v.Footer(p.chosenItem())
	}
	root := len(p.stack) == 1
	if root {
		name = ""
	}
	loading := p.loadingActionOrView() && (len(p.results) == 0 || p.actionPending)
	if loading {
		if name != "" {
			name += " · "
		}
		name += "Loading…"
	}
	if !loading && len(p.results) > 1 && p.rowsReorderable() {
		name = joinFooterName(name, dragToReorderHint)
	}
	look := footerLook{name: name, hideName: root && !loading}
	switch {
	case v.FooterControl != nil && (v.FooterControlVisible == nil || v.FooterControlVisible()):
		look.control = controlView
	case v.Accessory != nil && len(v.Accessory.Options) > 0:
		look.control, look.filter = controlFilter, v.Accessory.Value
	}
	var primary, secondary *design.KeyHint
	if p.strip.focused {
		card, _ := p.focusedCard()
		primary, secondary = cardFooterKeys(card)
	} else if it := p.chosenItem(); it != nil && len(it.Actions) > 0 {
		if action, ok := it.DefaultAction(); ok {
			primary = &design.KeyHint{Title: action.Title, Key: KeyLabel("↵")}
		}
		if len(p.menuActions()) > 1 {
			secondary = actionsKeyHint()
		}
		if v.Primary != nil {
			if hint := v.Primary(); hint != nil {
				secondary = hint
			}
		}
	} else if v.Body != nil && (v.Primary != nil || len(p.menuActions()) > 0) && !v.HintReplacesActions {
		primary, secondary = p.bodyFooterKeys(v)
	} else if hint := viewHint(v); hint != "" {
		look.hint = KeyLabel(hint)
	}
	if primary != nil {
		look.primary, look.hasPrimary = *primary, true
	}
	if secondary != nil {
		look.secondary, look.hasSecond = *secondary, true
		look.secondaryOpensActions = secondary.Title == actionsKeyHint().Title
	}
	return look
}

// footerData is the footer of view v as look describes it, with what its controls do.
func (p *Palette) footerData(v *View, look footerLook) design.FooterData {
	data := design.FooterData{Name: look.name, HideName: look.hideName, PrimaryAction: p.runFooterPrimary(v), Hint: look.hint}
	switch look.control {
	case controlView:
		data.Control = v.FooterControl
	case controlFilter:
		data.Control = p.filterControl(v.Accessory)
	}
	if look.hasPrimary {
		primary := look.primary
		data.Primary = &primary
	}
	if look.hasSecond {
		secondary := look.secondary
		data.Secondary = &secondary
	}
	if look.secondaryOpensActions {
		data.SecondaryAction = p.openActionsFromFooter
	}
	return data
}

// runFooterPrimary is the click on the footer's primary hint: the view's FooterPrimary, after which the view follows.
func (p *Palette) runFooterPrimary(v *View) func() {
	if v.FooterPrimary == nil {
		return nil
	}
	return func() {
		v.FooterPrimary()
		p.touch()
	}
}

// bodyFooterKeys says what the primary control of a Body page does and that its action menu opens with Command-K, as
// a list's footer does for its rows.
func (p *Palette) bodyFooterKeys(v *View) (primary, secondary *design.KeyHint) {
	if v.Primary != nil {
		primary = v.Primary()
	}
	if len(p.menuActions()) > 0 {
		secondary = actionsKeyHint()
	}
	return primary, secondary
}

// cardFooterKeys say what Enter runs on the focused widget card, its own first action when it has one, and that
// Command-K lists its actions.
func cardFooterKeys(card WidgetCard) (primary, secondary *design.KeyHint) {
	if action, ok := card.primary(); ok {
		primary = &design.KeyHint{Title: action.Title, Key: KeyLabel("↵")}
	}
	if len(card.menuActions()) > 0 {
		secondary = actionsKeyHint()
	}
	return primary, secondary
}

// actionsKeyHint is the footer's "Actions" entry: the key that opens the action menu.
func actionsKeyHint() *design.KeyHint {
	return &design.KeyHint{Title: "Actions", Key: KeyLabel("⌃K")}
}

// filterControl is the footer button of a view's filter: the current option, and a menu of the options to choose from.
// A view has no control in its search field; the filter lives here, beside the footer's other buttons.
func (p *Palette) filterControl(filter *Accessory) func() {
	return func() {
		design.Select(design.SelectData{Options: filter.Titles(), Selected: filter.SelectedIndex(), OnChoose: func(choice int) {
			filter.Choose(choice)
			p.search()
			p.touch()
		}})
	}
}

// joinFooterName adds part to the footer's name, after what it says already.
func joinFooterName(name, part string) string {
	if name == "" {
		return part
	}
	return name + " · " + part
}
