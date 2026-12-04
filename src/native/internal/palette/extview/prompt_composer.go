package extview

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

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

func (p *promptComposer) draw(c *ui.Context, h search.Host) {
	p.host = h
	k := design.Tokens(c)
	ui.Column(c).Padding(design.ControlPad, design.ControlPad, design.InnerInset).Gap(design.Inset).Children(func() {
		if p.message != "" {
			ui.Text(c, p.message).FontSize(13).TextColor(k.Secondary).MaxLines(3)
		}
		card := ui.Column(c).MinHeight(design.ControlHeight).Radius(design.ControlRadius)
		design.Lens(card, k).Children(func() {
			input := p.textInput(c).Bind(&p.input).
				Placeholder(fieldPlaceholder(p.field)).PlaceholderColor(k.Tertiary).FontSize(13).TextColor(k.Strong).
				Padding(design.Inset, design.ControlPad).OnTextKey(p.key).Label(fieldName(p.field))
			p.composing = input.Composing()
			if p.draft != p.errorDraft {
				p.error = ""
			}
			p.drawHint(c, k)
		})
	})
	if p.drawnDraft != p.draft || p.drawnErr != p.error {
		p.drawnDraft, p.drawnErr = p.draft, p.error
		c.AnimationFrame()
	}
}

func (p *promptComposer) textInput(c *ui.Context) ui.Element {
	switch p.field.Type {
	case api.FieldTextarea:
		return ui.TextAreaBase(c, &p.draft).Lines(max(1, min(p.field.Rows, 6)), 6).Scrollbars(false)
	case api.FieldPassword:
		return ui.TextInputBase(c, &p.draft).Password()
	default:
		return ui.TextInputBase(c, &p.draft)
	}
}

func (p *promptComposer) drawHint(c *ui.Context, k *design.TokenSet) {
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
	ui.Text(c, hint).FontSize(11).TextColor(color).MaxLines(2).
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
