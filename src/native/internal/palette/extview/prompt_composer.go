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

// promptComposer is the page of a prompt: a short message, one input of the prompt's main field, the line under it
// that names the problem with the draft or how to start a new line, and the optional fields as rows under the input.
// The draft, the problem, the options' revision and the selected option are signals the page follows; pending is read
// by the footer, which the palette redraws. send delivers an accepted draft: the main prompt runs its submit action,
// and the input of one option stores the value on the prompt below it.
type promptComposer struct {
	session        *Session
	host           search.Host
	field          api.Field
	label, message string
	draft          *ui.Signal[string]
	problem        *ui.Signal[promptProblem]
	input          ui.Element
	composing      func() bool
	pending        bool
	options        []api.Field
	values         api.FormValues
	revision       *ui.Signal[int]
	selected       *ui.Signal[int]
	send           func(h search.Host, value api.FormValue, draft string)
}

// promptProblem is what the prompt refused: the sentence it shows, and the draft it refused, so editing the draft
// clears it.
type promptProblem struct{ message, draft string }

func (s *Session) promptComposerPage() *palette.View {
	if s.palettePage != nil {
		return s.palettePage
	}
	spec := *s.view.Form
	layout, _ := spec.PromptLayout()
	p := newPromptComposer(s, layout.Main, orDefault(spec.SubmitTitle, "Save"))
	if layout.Message != nil {
		p.message = orDefault(layout.Message.Description, layout.Message.Label)
	}
	p.options = layout.Options
	for _, option := range layout.Options {
		p.values[option.ID] = defaultFieldValue(option)
	}
	submit := spec.Submit
	p.send = func(h search.Host, value api.FormValue, draft string) { p.invokeSubmit(h, submit, value, draft) }
	return p.page(s.view.Title)
}

// newPromptComposer is a prompt for field with no options yet, whose Enter is labelled label.
func newPromptComposer(s *Session, field api.Field, label string) *promptComposer {
	draft := defaultFieldValue(field).Text
	return &promptComposer{
		session: s, field: field, label: label, message: field.Description,
		draft: ui.NewSignal(draft), problem: ui.NewSignal(promptProblem{message: field.Error, draft: draft}),
		composing: func() bool { return false },
		values:    api.FormValues{}, revision: ui.NewSignal(0), selected: ui.NewSignal(noOption),
	}
}

// page is the palette page that shows the prompt.
func (p *promptComposer) page(title string) *palette.View {
	return &palette.View{
		Title: title, Input: &p.input, FitBody: true,
		Body: p.draw, Primary: p.primary, FooterPrimary: p.enter, OnLeave: p.session.close,
	}
}

func (p *promptComposer) draw(h search.Host) {
	p.host = h
	k := design.Tokens()
	ui.Column().Style(style.Padding(design.ControlPad, design.ControlPad, design.InnerInset), style.Gap(design.Inset)).Children(func() {
		if p.message != "" {
			ui.Text(p.message).Style(style.FontSize(13), style.TextColor(k.Secondary), style.MaxLines(3))
		}
		card := ui.Column().Style(style.MinHeight(design.ControlHeight), style.Radius(design.ControlRadius))
		design.Lens(card, k).Children(func() {
			p.textInput().Style(style.PlaceholderColor(k.Tertiary), style.FontSize(13), style.TextColor(k.Strong), style.Padding(design.Inset, design.ControlPad)).
				Label(fieldName(p.field)).Ref(&p.input)
			ui.Show(func() bool { return p.hintNow() != "" }, func() {
				ui.Text(p.hintNow).Style(style.FontSize(11), style.TextColor(func() style.Color { return p.hintColor(k) }), style.MaxLines(2),
					style.Margin(0, design.ControlPad, design.Inset))
			})
		})
		p.optionRows()
	})
	p.announceProblems()
}

// textInput is the input of the prompt's field: a text area for long text, a masked field for a secret, a line
// otherwise. A change of the draft clears the problem of the draft before it, and the footer follows the draft.
func (p *promptComposer) textInput() ui.Element {
	switch p.field.Type {
	case api.FieldTextarea:
		area := ui.TextAreaBase(p.draft).Lines(max(1, min(p.field.Rows, 6)), 6).Placeholder(fieldPlaceholder(p.field)).
			OnTextKey(p.key).OnChange(p.draftChanged)
		p.composing = area.Composing
		return area.Scrollbars(false)
	}
	in := ui.TextInputBase(p.draft).Password(p.field.Type == api.FieldPassword).Placeholder(fieldPlaceholder(p.field)).
		OnTextKey(p.key).OnChange(p.draftChanged)
	p.composing = in.Composing
	return in.Element
}

// draftChanged follows an edit of the draft: the problem of an earlier draft goes, typing leaves the options, and the
// footer's Save follows.
func (p *promptComposer) draftChanged() {
	p.selected.Set(noOption)
	if problem := p.problem.Peek(); problem.message != "" && problem.draft != p.draft.Peek() {
		p.problem.Set(promptProblem{})
	}
	redrawHost(p.host)
}

// hintNow is the line under the input: the problem of the draft, else how to start a new line in a text area.
func (p *promptComposer) hintNow() string {
	if problem := p.problem.Get(); problem.message != "" {
		return problem.message
	}
	switch {
	case p.field.Type == api.FieldTextarea && len(p.options) > 0:
		return "⇧↵ for a new line, ⇥ for options"
	case p.field.Type == api.FieldTextarea:
		return "⇧↵ for a new line"
	}
	return ""
}

func (p *promptComposer) hintColor(k *design.TokenSet) style.Color {
	if p.problem.Get().message != "" {
		return k.Danger
	}
	return k.Secondary
}

// announceProblems reads each new problem out to assistive technology.
func (p *promptComposer) announceProblems() {
	c := ui.Current()
	ui.Watch(func() string { return p.problem.Get().message }, func(message, was string) {
		if message != "" && message != was {
			c.Announce(message)
		}
	})
}

// refuse shows why the prompt refused draft, and redraws the footer.
func (p *promptComposer) refuse(message, draft string) {
	p.problem.Set(promptProblem{message: message, draft: draft})
	redrawHost(p.host)
}

func (p *promptComposer) primary() *design.KeyHint {
	if option, ok := p.selectedOption(); ok {
		return &design.KeyHint{Title: optionVerb(option), Key: palette.KeyLabel("↵")}
	}
	disabled := p.pending || p.composing() || (p.field.Required && strings.TrimSpace(p.draft.Peek()) == "")
	return &design.KeyHint{Title: p.label, Key: palette.KeyLabel("↵"), Disabled: disabled}
}

func (p *promptComposer) key(key ui.TextKey) bool {
	if p.optionKey(key) {
		return true
	}
	if key.Key != ui.KeyEnter || (key.Mods != 0 && key.Mods != palette.Mod) {
		return false
	}
	p.draft.Set(key.Text())
	if key.Mods == palette.Mod {
		p.selected.Set(noOption)
	}
	p.enter()
	return true
}

// enter opens the selected option, or sends the draft when no option is selected.
func (p *promptComposer) enter() {
	if option, ok := p.selectedOption(); ok {
		p.openOption(option)
		return
	}
	p.continuePrompt()
}

func (p *promptComposer) continuePrompt() {
	h := p.host
	if p.pending || p.composing() || h == nil {
		return
	}
	if menu, ok := h.(search.ActionMenuHost); ok && menu.ActionMenuOpen() {
		return
	}
	draft := p.draft.Peek()
	text := draft
	if p.field.Type != api.FieldTextarea && p.field.Type != api.FieldPassword {
		text = strings.TrimSpace(text)
	}
	value := api.TextValue(text)
	if err := api.ValidateFieldValue(p.field, value); err != nil {
		p.refuse(fieldErrorCopy(p.field, err), draft)
		return
	}
	p.send(h, value, draft)
}

// invokeSubmit runs the prompt's submit action with the main value and every option's value.
func (p *promptComposer) invokeSubmit(h search.Host, submit *api.Action, value api.FormValue, draft string) {
	s := p.session
	if s.deps.Invoke == nil || submit == nil || submit.Ref == nil {
		p.refuse(unavailableMessage, draft)
		return
	}
	p.problem.Set(promptProblem{})
	p.pending = true
	redrawHost(h)
	complete := beginOutcomeAction(h, func() bool { return !s.dismissed })
	form := api.FormValues{p.field.ID: value}
	for id, option := range p.values {
		form[id] = option
	}
	in := api.Invocation{Ref: *submit.Ref, Form: form}
	s.deps.Invoke(s.extID, in, func(result api.Result, failure *api.Failure) {
		p.pending = false
		redrawHost(h)
		if result.DataChanged {
			s.revalidateMutation()
		}
		if !complete(failure == nil) || p.draft.Peek() != draft {
			return
		}
		if failure != nil {
			p.refuse(failure.Message, draft)
			return
		}
		s.finish(h, s.extID, p.label, result, nil)
	})
}
