package app

import (
	"runtime"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// ---- generic form view ----

type FormField struct {
	Label       string
	Value       string
	Placeholder string
	Multiline   bool
}

// formSaveHintOn is the form's footer Save on goos, named with its key, the palette's modifier with Enter, as the
// prompt composer names its Enter.
func formSaveHintOn(goos string) *design.KeyHint {
	return &design.KeyHint{Title: "Save", Key: palette.KeyLabelOn("⌃↵", goos)}
}

// formView is a palette sub-view with stacked fields; the palette's modifier with Enter submits. onSubmit returns an
// error text or "". The first field is the page's input, so the palette gives it the keyboard.
func (p *App) formView(title string, fields []*FormField, onSubmit func(vals []string) string) *palette.View {
	values := formValues(fields)
	errText := ui.NewSignal("")
	firstField := new(ui.Element)
	submit := func() {
		vals := make([]string, len(values))
		for i, value := range values {
			vals[i] = value.Peek()
		}
		failure := onSubmit(vals)
		errText.Set(failure)
		if failure == "" {
			p.Pop()
		}
	}
	return &palette.View{
		Title: title, HideInput: true, Input: firstField,
		Primary:       func() *design.KeyHint { return formSaveHintOn(runtime.GOOS) },
		FooterPrimary: submit,
		OnKey: func(h search.Host, k ui.KeyEvent) bool {
			if k.Mods == mod && k.Key == ui.KeyEnter {
				submit()
				return true
			}
			return false
		},
		Body: func(h search.Host) {
			ui.Column().Style(s.Padding(18), s.Gap(10), s.Grow(1)).Children(func() {
				for i, f := range fields {
					field := design.FieldData{Label: f.Label, Placeholder: f.Placeholder, Value: values[i], Multiline: f.Multiline, Focus: i == 0}
					if i == 0 {
						field.Ref = firstField
					}
					design.FormField(field)
				}
				ui.Dynamic(func() {
					if failure := errText.Get(); failure != "" {
						design.FormError(failure)
					}
				})
			})
		},
	}
}

// formValues holds each field's text in a signal its input edits, starting from the field's value.
func formValues(fields []*FormField) []*ui.Signal[string] {
	values := make([]*ui.Signal[string], len(fields))
	for i, f := range fields {
		values[i] = ui.NewSignal(f.Value)
	}
	return values
}
