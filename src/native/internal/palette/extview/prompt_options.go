package extview

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// noOption is the selection while the keys are in the main input.
const noOption = -1

// optionsPerLine is how many option fields share one line under the input.
const optionsPerLine = 2

// promptOption is one optional field under the input. A typed option is a small input of its own; a checkbox or a
// choice is a cell that Enter or a click flips or opens.
type promptOption struct {
	field api.Field
	text  *ui.Signal[string]
	input ui.Element
}

func newPromptOptions(fields []api.Field, values api.FormValues) []*promptOption {
	options := make([]*promptOption, len(fields))
	for i, field := range fields {
		values[field.ID] = defaultFieldValue(field)
		options[i] = &promptOption{field: field, text: ui.NewSignal(values[field.ID].Text)}
	}
	return options
}

func (o *promptOption) typed() bool {
	return !isChoice(o.field.Type) && o.field.Type != api.FieldCheckbox
}

// optionFields are the prompt's optional fields as small labelled fields under the input, two to a line.
func (p *promptComposer) optionFields(k *design.TokenSet) {
	for start := 0; start < len(p.options); start += optionsPerLine {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Inset)).Children(func() {
			for i := start; i < min(start+optionsPerLine, len(p.options)); i++ {
				p.optionField(k, i)
			}
		})
	}
}

func (p *promptComposer) optionField(k *design.TokenSet, i int) {
	option := p.options[i]
	cell := ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Radius(design.ControlRadius),
		style.Padding(design.Inset, design.ControlPad), style.Gap(2)).Label(fieldName(option.field))
	if !option.typed() {
		cell.OnClick(func() { p.openOption(i) })
	}
	design.Lens(cell, k).Style(style.BorderColor(func() style.Color { return p.optionEdge(k, i) })).Children(func() {
		ui.Text(fieldName(option.field)).Style(style.FontSize(11), style.FontWeight(style.Bold), style.TextColor(k.Secondary))
		if option.typed() {
			p.optionInput(k, i)
			return
		}
		ui.Text(func() string { return p.optionValueLabel(i) }).Style(style.FontSize(13), style.TextColor(k.Strong), style.MaxLines(1))
	})
}

// optionInput is a typed option's own input: Tab moves on, Enter saves the whole prompt.
func (p *promptComposer) optionInput(k *design.TokenSet, i int) {
	option := p.options[i]
	in := ui.TextInputBase(option.text).Password(option.field.Type == api.FieldPassword).Placeholder(fieldPlaceholder(option.field)).
		OnTextKey(func(key ui.TextKey) bool { return p.optionInputKey(i, key) }).
		OnChange(func() { p.values[option.field.ID] = api.TextValue(option.text.Peek()) })
	in.Style(style.PlaceholderColor(k.Tertiary), style.FontSize(13), style.TextColor(k.Strong)).Label(fieldName(option.field)).Ref(&option.input)
}

func (p *promptComposer) optionInputKey(i int, key ui.TextKey) bool {
	option := p.options[i]
	p.values[option.field.ID] = api.TextValue(key.Text())
	switch {
	case key.Key == ui.KeyTab && key.Mods == 0:
		p.focusStop(i + 1)
	case key.Key == ui.KeyTab && key.Mods == ui.Shift:
		p.focusStop(i - 1)
	case key.Key == ui.KeyEnter && (key.Mods == 0 || key.Mods == palette.Mod):
		p.continuePrompt()
	default:
		return false
	}
	return true
}

// optionValueLabel is a checkbox's or a choice's value, or its placeholder while it has none.
func (p *promptComposer) optionValueLabel(i int) string {
	p.revision.Get()
	option := p.options[i].field
	value := p.values[option.ID]
	if option.Placeholder != "" && value.Kind == api.FormText && value.Text == "" {
		return option.Placeholder
	}
	return fieldValueLabel(option, value)
}

func (p *promptComposer) optionEdge(k *design.TokenSet, i int) style.Color {
	if p.selected.Get() == i {
		return k.Focus
	}
	return k.LensEdge
}

// optionKey moves between the main input and the option fields with Tab and Shift-Tab, and leaves a selected
// checkbox or choice with Escape.
func (p *promptComposer) optionKey(key ui.TextKey) bool {
	if len(p.options) == 0 {
		return false
	}
	current := p.selected.Peek()
	switch {
	case key.Key == ui.KeyTab && key.Mods == 0:
		p.focusStop(current + 1)
	case key.Key == ui.KeyTab && key.Mods == ui.Shift:
		p.focusStop(current - 1)
	case key.Key == ui.KeyEscape && key.Mods == 0 && current != noOption:
		p.focusStop(noOption)
	default:
		return false
	}
	return true
}

// focusStop gives the keyboard to the main input or to one option, wrapping at both ends. A checkbox or a choice has
// no input, so the main input keeps the keys while its cell shows the selection.
func (p *promptComposer) focusStop(stop int) {
	stops := len(p.options) + 1
	stop = (stop+1+stops)%stops - 1
	p.selected.Set(stop)
	if stop != noOption && p.options[stop].typed() && p.options[stop].input.Valid() {
		p.options[stop].input.Focus()
	} else if p.input.Valid() {
		p.input.Focus()
	}
	redrawHost(p.host)
}

// selectedChoice is the checkbox or choice the keys act on, if one is selected.
func (p *promptComposer) selectedChoice() (int, bool) {
	index := p.selected.Peek()
	if index < 0 || index >= len(p.options) || p.options[index].typed() {
		return noOption, false
	}
	return index, true
}

// optionVerb is what Enter does on a selected checkbox or choice.
func optionVerb(option api.Field) string {
	if option.Type == api.FieldCheckbox {
		return "Toggle"
	}
	return "Choose"
}

// openOption flips a checkbox in place or opens a choice's list.
func (p *promptComposer) openOption(i int) {
	h := p.host
	option := p.options[i].field
	if h == nil || option.Disabled {
		return
	}
	p.selected.Set(i)
	value := p.values[option.ID]
	if option.Type == api.FieldCheckbox {
		p.setOption(option.ID, api.FlagValue(!value.Flag))
		redrawHost(h)
		return
	}
	h.Push(p.choicePage(option, value))
}

// setOption stores an option's value; its cell follows.
func (p *promptComposer) setOption(id string, value api.FormValue) {
	p.values[id] = value
	p.revision.Set(p.revision.Peek() + 1)
}

// choicePage lists an option's choices; Enter on one stores it and goes back to the prompt's input.
func (p *promptComposer) choicePage(option api.Field, value api.FormValue) *palette.View {
	return &palette.View{
		Title: fieldName(option), Placeholder: "Search " + fieldName(option),
		Search: func(q string) []search.Item {
			var rows []search.Item
			for _, choice := range option.Options {
				if !matchesOption(choice, q) {
					continue
				}
				rows = append(rows, search.Item{
					ID: "prompt:choice:" + choice.Value, Title: choice.Title, Icon: "check", Accessory: onOff(choice.Value == value.Text),
					Actions: []search.Action{{Title: "Choose", Dismiss: search.DismissNever, Run: func(h search.Host) {
						p.setOption(option.ID, api.TextValue(choice.Value))
						p.focusStop(noOption)
						h.Pop()
					}}},
				})
			}
			return rows
		},
	}
}
