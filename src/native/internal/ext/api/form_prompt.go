package api

// maxPromptOptions is how many optional fields a form can have and still open as one input. A form with more is a
// structured form, and shows every field as a row.
const maxPromptOptions = 4

// PromptLayout is a form that is one value: a message, the main input, and optional fields shown as rows under it.
type PromptLayout struct {
	Message *Field
	Main    Field
	Options []Field
}

// PromptLayout reports whether the form opens in one input: one enabled text-like field is Required (or alone), at
// most four others are optional text, checkbox or single-choice fields, a leading description is the message, and
// Submit is a Run action without confirmation.
func (f FormSpec) PromptLayout() (PromptLayout, bool) {
	if f.SaveOnChange || f.Submit == nil || f.Submit.Kind != ActionRun || f.Submit.Ref == nil || f.Submit.Confirm != nil {
		return PromptLayout{}, false
	}
	var layout PromptLayout
	fields := f.Fields
	if len(fields) > 0 && fields[0].Type == FieldDescription {
		layout.Message, fields = &fields[0], fields[1:]
	}
	main := mainPromptField(fields)
	if main < 0 {
		return PromptLayout{}, false
	}
	layout.Main = fields[main]
	for i, field := range fields {
		if i == main {
			continue
		}
		if field.Required || !isPromptOption(field.Type) {
			return PromptLayout{}, false
		}
		layout.Options = append(layout.Options, field)
	}
	if len(layout.Options) > maxPromptOptions {
		return PromptLayout{}, false
	}
	return layout, true
}

// mainPromptField is the index of the field the input edits: the only field, or the one Required field. It is -1 when
// there is none, more than one, or it is not an enabled text-like field.
func mainPromptField(fields []Field) int {
	main := -1
	if len(fields) == 1 {
		main = 0
	} else {
		for i, field := range fields {
			if !field.Required {
				continue
			}
			if main >= 0 {
				return -1
			}
			main = i
		}
	}
	if main < 0 || fields[main].Disabled || !isTextLikeField(fields[main].Type) {
		return -1
	}
	return main
}

// isTextLikeField reports whether a field type is typed as text in one input.
func isTextLikeField(fieldType FieldType) bool {
	return oneOf(fieldType, FieldText, FieldTextarea, FieldPassword, FieldEmail, FieldURL, FieldNumber, FieldDate)
}

// isPromptOption reports whether a field can be a row under a prompt's input: typed text, a flag, or one choice.
func isPromptOption(fieldType FieldType) bool {
	return isTextLikeField(fieldType) || oneOf(fieldType, FieldCheckbox, FieldDropdown, FieldSelect)
}
