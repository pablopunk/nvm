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

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
type promptComposer struct {
	session              *Session
	host                 search.Host
	field                api.Field
	submit               *api.Action
	label, message       string
	draft, error         string
	errorDraft           string
	drawnDraft, drawnErr string
	input                ui.Handle
	pending, composing   bool
}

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
		draft: draft, errorDraft: draft, error: field.Error,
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
	c := ui.Current()
	p.host = h
	k := design.Tokens()
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Column().Padding(design.ControlPad, design.ControlPad, design.InnerInset).Style(style.Gap(design.Inset)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if p.message != "" {
			// TODO(mygo 1.0): .TextColor(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(p.message).Style(style.FontSize(13), style.TextColor(k.Secondary), style.MaxLines(3))
		}
		card := ui.Column().Style(style.MinHeight(design.ControlHeight), style.Radius(design.ControlRadius))
		design.Lens(card, k).Children(func() {
			// TODO(mygo 1.0): .PlaceholderColor(k.Tertiary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.Strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
			input := p.textInput().Bind(&p.input).
				Placeholder(fieldPlaceholder(p.field)).Style(style.PlaceholderColor(k.Tertiary), style.FontSize(13), style.TextColor(k.Strong), style.Padding(design.Inset, design.ControlPad)).OnTextKey(p.key).Label(fieldName(p.field))
			p.composing = input.Composing()
			if p.draft != p.errorDraft {
				p.error = ""
			}
			p.drawHint(k)
		})
	})
	if p.drawnDraft != p.draft || p.drawnErr != p.error {
		p.drawnDraft, p.drawnErr = p.draft, p.error
		// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
		c.AnimationFrame()
	}
}

func (p *promptComposer) textInput() ui.Element {
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch p.field.Type {
	case api.FieldTextarea:
		// TODO(mygo 1.0): ui.TextAreaBase takes a signal in 1.0, not a pointer: keep p.draft in a *ui.Signal and pass it
		return ui.TextAreaBase(&p.draft).Lines(max(1, min(p.field.Rows, 6)), 6).Scrollbars(false)
	case api.FieldPassword:
		// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep p.draft in a *ui.Signal and pass it
		return ui.TextInputBase(&p.draft).Password(true)
	default:
		// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep p.draft in a *ui.Signal and pass it
		return ui.TextInputBase(&p.draft)
	}
}

func (p *promptComposer) drawHint(k *design.TokenSet) {
	c := ui.Current()
	var hint string
	color := k.Secondary
	if p.error != "" {
		hint, color = p.error, k.Danger
		if p.drawnErr != p.error {
			c.Announce(p.error)
		}
	} else if p.field.Type == api.FieldTextarea {
		hint = "⇧↵ for a new line"
	} else {
		return
	}
	// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Text(hint).Style(style.FontSize(11), style.TextColor(color), style.MaxLines(2)).
		Margin(0, design.ControlPad, design.Inset)
}

func (p *promptComposer) primary() *design.KeyHint {
	disabled := p.pending || p.composing || (p.field.Required && strings.TrimSpace(p.draft) == "")
	return &design.KeyHint{Title: p.label, Key: palette.KeyLabel("↵"), Disabled: disabled}
}

func (p *promptComposer) key(key ui.TextKey) bool {
	if key.Key != ui.KeyEnter || key.Mods != 0 {
		return false
	}
	p.draft = key.Text()
	p.continuePrompt()
	return true
}

func (p *promptComposer) continuePrompt() {
	h := p.host
	if p.pending || p.composing || h == nil {
		return
	}
	if menu, ok := h.(search.ActionMenuHost); ok && menu.ActionMenuOpen() {
		return
	}
	draft := p.draft
	text := draft
	if p.field.Type != api.FieldTextarea && p.field.Type != api.FieldPassword {
		text = strings.TrimSpace(text)
	}
	value := api.TextValue(text)
	if err := api.ValidateFieldValue(p.field, value); err != nil {
		p.error, p.errorDraft = fieldErrorCopy(p.field, err), draft
		return
	}
	s := p.session
	if s.deps.Invoke == nil || p.submit == nil || p.submit.Ref == nil {
		p.error, p.errorDraft = unavailableMessage, draft
		return
	}
	p.error, p.pending = "", true
	complete := beginOutcomeAction(h, func() bool { return !s.dismissed })
	in := api.Invocation{Ref: *p.submit.Ref, Form: api.FormValues{p.field.ID: value}}
	s.deps.Invoke(s.extID, in, func(result api.Result, failure *api.Failure) {
		p.pending = false
		if result.DataChanged {
			s.revalidateMutation()
		}
		if !complete(failure == nil) || p.draft != draft {
			return
		}
		if failure != nil {
			p.error, p.errorDraft = failure.Message, draft
			return
		}
		s.finish(h, s.extID, p.label, result, nil)
	})
}
