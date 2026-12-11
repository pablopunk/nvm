package extview

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// noOption is the selection while the keys are in the input: no option row is selected.
const noOption = -1

// optionRows are the prompt's optional fields, one row each under the input: the field's name over its value. The
// keyboard stays in the input; Down or Tab selects a row, and a click opens it.
func (p *promptComposer) optionRows() {
	if len(p.options) == 0 {
		return
	}
	ui.Dynamic(func() {
		p.revision.Get()
		ui.Column().Style(style.Width(style.Fill)).Children(func() {
			for i, option := range p.options {
				row := ui.Column().Style(style.Width(style.Fill)).OnClick(func() { p.openOption(option) })
				row.Children(func() {
					design.Row(design.RowData{
						Section: optionsSection(i), Title: fieldName(option), Subtitle: optionSubtitle(option, p.values[option.ID]),
						Tile:       design.TileData{Icon: fieldIcon(option.Type)},
						IsSelected: func() bool { return p.selected.Get() == i }, ShowEnter: true,
					})
				})
			}
		})
	})
}

// optionsSection labels the first option row, so the rows read as extras the input does not need.
func optionsSection(index int) string {
	if index == 0 {
		return "Options"
	}
	return ""
}

// optionSubtitle is an option's value, or its placeholder while it has none, which says what leaving it empty does.
func optionSubtitle(option api.Field, value api.FormValue) string {
	if option.Placeholder != "" && value.Kind == api.FormText && value.Text == "" {
		return option.Placeholder
	}
	return fieldValueLabel(option, value)
}

// optionKey moves the selection between the input and the option rows. Down leaves a one-line draft for the first
// row (a multiline draft keeps Down for its caret), Tab always does, and Up from the first row returns to the input.
func (p *promptComposer) optionKey(key ui.TextKey) bool {
	if len(p.options) == 0 || key.Mods != 0 {
		return false
	}
	current := p.selected.Peek()
	switch key.Key {
	case ui.KeyTab:
		p.selectOption((current+2)%(len(p.options)+1) - 1)
	case ui.KeyDown:
		if current == noOption && strings.Contains(key.Text(), "\n") {
			return false
		}
		p.selectOption(min(current+1, len(p.options)-1))
	case ui.KeyUp:
		if current == noOption {
			return false
		}
		p.selectOption(current - 1)
	case ui.KeyEscape:
		if current == noOption {
			return false
		}
		p.selectOption(noOption)
	default:
		return false
	}
	return true
}

func (p *promptComposer) selectOption(index int) {
	p.selected.Set(index)
	redrawHost(p.host)
}

func (p *promptComposer) selectedOption() (api.Field, bool) {
	index := p.selected.Peek()
	if index < 0 || index >= len(p.options) {
		return api.Field{}, false
	}
	return p.options[index], true
}

// optionVerb is what Enter does on an option row: a checkbox flips, every other option is edited.
func optionVerb(option api.Field) string {
	if option.Type == api.FieldCheckbox {
		return "Toggle"
	}
	return "Edit"
}

// openOption edits one option: a checkbox flips in place, a choice opens its choices, and typed text opens an input
// of its own that returns here.
func (p *promptComposer) openOption(option api.Field) {
	h := p.host
	if h == nil || option.Disabled {
		return
	}
	p.selected.Set(indexOfOption(p.options, option.ID))
	value := p.values[option.ID]
	switch {
	case option.Type == api.FieldCheckbox:
		p.setOption(option.ID, api.FlagValue(!value.Flag))
		redrawHost(h)
	case isChoice(option.Type):
		h.Push(p.choicePage(option, value))
	default:
		h.Push(p.optionInputPage(option, value))
	}
}

// setOption stores an option's value; its row follows.
func (p *promptComposer) setOption(id string, value api.FormValue) {
	p.values[id] = value
	p.revision.Set(p.revision.Peek() + 1)
}

// optionInputPage is the input of one typed option. Enter stores its value and goes back to the prompt's input, so
// the next Enter saves.
func (p *promptComposer) optionInputPage(option api.Field, value api.FormValue) *palette.View {
	option.Value = value
	input := newPromptComposer(p.session, option, "Set "+fieldName(option))
	input.send = func(h search.Host, value api.FormValue, _ string) {
		p.setOption(option.ID, value)
		p.selected.Set(noOption)
		h.Pop()
	}
	page := input.page(fieldName(option))
	page.OnLeave = nil
	return page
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
						p.selected.Set(noOption)
						h.Pop()
					}}},
				})
			}
			return rows
		},
	}
}

func indexOfOption(options []api.Field, id string) int {
	for i, option := range options {
		if option.ID == id {
			return i
		}
	}
	return noOption
}
