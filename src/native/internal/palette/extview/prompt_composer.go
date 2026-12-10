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

// promptComposer is the page of a prompt: a short message, one input of the prompt's field, and the line under it that
// names the problem with the draft or how to start a new line. The draft and the problem are signals the input and
// the line follow; pending is read by the footer, which the palette redraws.
type promptComposer struct {
	session        *Session
	host           search.Host
	field          api.Field
	submit         *api.Action
	label, message string
	draft          *ui.Signal[string]
	problem        *ui.Signal[promptProblem]
	input          ui.Element
	composing      func() bool
	pending        bool
}

// promptProblem is what the prompt refused: the sentence it shows, and the draft it refused, so editing the draft
// clears it.
type promptProblem struct{ message, draft string }

func (s *Session) promptComposerPage() *palette.View {
	if s.palettePage != nil {
		return s.palettePage
	}
	spec := s.view.Form
	field := spec.Fields[len(spec.Fields)-1]
	draft := defaultFieldValue(field).Text
	p := &promptComposer{
		session: s, field: field, submit: spec.Submit,
		label: orDefault(spec.SubmitTitle, "Save"), message: field.Description,
		draft: ui.NewSignal(draft), problem: ui.NewSignal(promptProblem{message: field.Error, draft: draft}),
		composing: func() bool { return false },
	}
	if len(spec.Fields) == 2 {
		p.message = orDefault(spec.Fields[0].Description, spec.Fields[0].Label)
	}
	return &palette.View{
		Title: s.view.Title, Input: &p.input, FitBody: true,
		Body: p.draw, Primary: p.primary, FooterPrimary: p.continuePrompt, OnLeave: s.close,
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

// draftChanged follows an edit of the draft: the problem of an earlier draft goes, and the footer's Save follows.
func (p *promptComposer) draftChanged() {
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
	if p.field.Type == api.FieldTextarea {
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
	disabled := p.pending || p.composing() || (p.field.Required && strings.TrimSpace(p.draft.Peek()) == "")
	return &design.KeyHint{Title: p.label, Key: palette.KeyLabel("↵"), Disabled: disabled}
}

func (p *promptComposer) key(key ui.TextKey) bool {
	if key.Key != ui.KeyEnter || key.Mods != 0 {
		return false
	}
	p.draft.Set(key.Text())
	p.continuePrompt()
	return true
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
	s := p.session
	if s.deps.Invoke == nil || p.submit == nil || p.submit.Ref == nil {
		p.refuse(unavailableMessage, draft)
		return
	}
	p.problem.Set(promptProblem{})
	p.pending = true
	redrawHost(h)
	complete := beginOutcomeAction(h, func() bool { return !s.dismissed })
	in := api.Invocation{Ref: *p.submit.Ref, Form: api.FormValues{p.field.ID: value}}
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
