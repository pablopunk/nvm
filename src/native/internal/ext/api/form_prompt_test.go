package api

import "testing"

func TestPromptLayoutOpensMostlyOneValueAsOneInput(t *testing.T) {
	text := func(id string, required bool) Field {
		field := FieldOf(id, FieldText, id)
		field.Required = required
		return field
	}
	submit := Run("save", "Save", nil)
	cases := map[string]struct {
		fields      []Field
		wantMain    string
		wantOptions int
	}{
		"one field":                  {[]Field{text("only", false)}, "only", 0},
		"one required, two optional": {[]Field{text("name", false), text("body", true), FieldOf("pin", FieldCheckbox, "Pin")}, "body", 2},
		"message then field":         {[]Field{{ID: "m", Type: FieldDescription, Description: "Hi"}, text("body", true)}, "body", 0},
		"two required":               {[]Field{text("a", true), text("b", true)}, "", 0},
		"no required":                {[]Field{text("a", false), text("b", false)}, "", 0},
		"path option":                {[]Field{text("a", true), FieldOf("f", FieldFile, "File")}, "", 0},
		"too many options": {[]Field{text("a", true), text("b", false), text("c", false), text("d", false), text("e", false),
			text("f", false)}, "", 0},
	}
	for name, tc := range cases {
		layout, ok := FormSpec{Fields: tc.fields, Submit: &submit}.PromptLayout()
		if ok != (tc.wantMain != "") || layout.Main.ID != tc.wantMain || len(layout.Options) != tc.wantOptions {
			t.Fatalf("%s: layout = %+v, %v; want main %q with %d options", name, layout, ok, tc.wantMain, tc.wantOptions)
		}
	}
	if _, ok := (FormSpec{Fields: []Field{text("a", false)}, Submit: &submit, SaveOnChange: true}).PromptLayout(); ok {
		t.Fatal("a settings form opened as one input")
	}
}
