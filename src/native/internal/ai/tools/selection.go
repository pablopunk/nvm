package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/features/selection"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// Selection is the selected text of the app the palette was opened over. It knows only the source the palette recorded
// at summon, and checks that source again before every read and replacement.
type Selection interface {
	Source() (platform.SelectionSource, bool)
	Read(ctx context.Context) (selection.Reading, error)
	Replace(ctx context.Context, text string) error
}

// maxSelectionRunes bounds the selected text the model receives and the replacement a call accepts.
const maxSelectionRunes = 100000

//lint:ignore ST1005 user-facing copy, shown as written
var errSelectionUnsupported = errors.New("This computer cannot read the selected text from Nevermind")

// selectionTools are read_selection and replace_selection over the recorded source.
type selectionTools struct {
	deps Deps
}

// read asks before every read: the selection may hold anything, and it reaches the model.
func (s selectionTools) read() agent.Tool {
	return agent.Tool{
		Name: "read_selection",
		Description: "Read the text selected in the app the user opened Nevermind over. The user must allow each read. " +
			"Call it when the user asks about their selection or selected text.",
		Label:            "Reading the selected text",
		Schema:           json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
		Confirm:          true,
		ReadsPrivateData: true,
		Prepare:          s.prepareRead,
		Run:              s.runRead,
	}
}

func (s selectionTools) prepareRead(json.RawMessage) (agent.Prepared, error) {
	source, err := s.source()
	if err != nil {
		return agent.Prepared{}, err
	}
	return agent.Prepared{
		Input:  "Read the text selected in " + agent.VisiblePayload(source.DisplayName()) + "?" + checkedTarget(source),
		Target: "selection|" + sourceKey(source),
	}, nil
}

func (s selectionTools) runRead(ctx context.Context, _ json.RawMessage) (agent.Result, error) {
	if s.deps.Selection == nil {
		return agent.Result{}, errSelectionUnsupported
	}
	reading, err := s.deps.Selection.Read(ctx)
	if err != nil {
		return agent.Result{}, err
	}
	app := reading.Source.DisplayName()
	if reading.Text == "" {
		return agent.Result{Text: "No text is selected in " + app + ", or the app does not share its selection.", Outcome: "No selected text"}, nil
	}
	text, cut := clipRunes(reading.Text, maxSelectionRunes)
	note := ""
	if cut {
		note = fmt.Sprintf(" (cut to the first %d characters)", maxSelectionRunes)
	}
	return agent.Result{
		Text:    "Text selected in " + app + note + ":\n" + text,
		Outcome: fmt.Sprintf("Read %d characters from %s", utf8.RuneCountInString(reading.Text), app),
	}, nil
}

// replace asks every time with the whole new text, which lands in another app.
func (s selectionTools) replace() agent.Tool {
	return agent.Tool{
		Name: "replace_selection",
		Description: "Replace the text read_selection read with new text, in the same app. The user must allow each " +
			"replacement. It refuses when the app, its text field or the selection changed since the read.",
		Label: "Replacing the selected text",
		Schema: json.RawMessage(fmt.Sprintf(`{"type":"object","properties":{`+
			`"text":{"type":"string","minLength":1,"maxLength":%d}},`+
			`"required":["text"],"additionalProperties":false}`, maxSelectionRunes)),
		Confirm:                true,
		DisclosesInPrivateTurn: true,
		Prepare:                s.prepareReplace,
		Run:                    s.runReplace,
	}
}

func (s selectionTools) prepareReplace(args json.RawMessage) (agent.Prepared, error) {
	source, err := s.source()
	if err != nil {
		return agent.Prepared{}, err
	}
	var in copyArgs
	if err := decodeArgs(args, &in); err != nil {
		return agent.Prepared{}, err
	}
	return agent.Prepared{
		Input: "Replace the text selected in " + agent.VisiblePayload(source.DisplayName()) + " with:\n" +
			agent.VisiblePayload(in.Text) + newlineBefore(strings.TrimSpace(checkedTarget(source))),
		Target: "selection|" + sourceKey(source) + "|" + selection.DigestOf(in.Text),
		Run:    s.replaceWith(in.Text),
	}, nil
}

// replaceWith is the run that writes exactly the text the user read in the question.
func (s selectionTools) replaceWith(text string) agent.RunFunc {
	return func(ctx context.Context, _ json.RawMessage) (agent.Result, error) {
		if err := s.deps.Selection.Replace(ctx, text); err != nil {
			return agent.Result{}, err
		}
		return agent.Result{Text: "Replaced the selected text.", Outcome: fmt.Sprintf("Replaced with %d characters", utf8.RuneCountInString(text))}, nil
	}
}

func (s selectionTools) runReplace(ctx context.Context, args json.RawMessage) (agent.Result, error) {
	prepared, err := s.prepareReplace(args)
	if err != nil {
		return agent.Result{}, err
	}
	return prepared.Run(ctx, args)
}

// source is the recorded source, or the reason a call cannot use one. It runs before the user is asked.
func (s selectionTools) source() (platform.SelectionSource, error) {
	if s.deps.Selection == nil {
		return platform.SelectionSource{}, errSelectionUnsupported
	}
	source, known := s.deps.Selection.Source()
	if !known {
		return platform.SelectionSource{}, selection.ErrNoRecordedSource
	}
	return source, nil
}

// checkedTarget tells the user how narrowly Nevermind can check the target, where it cannot name the text field.
func checkedTarget(source platform.SelectionSource) string {
	switch {
	case source.ControlKnown():
		return ""
	case source.Window != "":
		return " Nevermind checks its window, not the text field."
	}
	return " Nevermind checks the app, not its window or text field."
}

// newlineBefore puts note on a line of its own, or adds nothing for an empty note.
func newlineBefore(note string) string {
	if note == "" {
		return ""
	}
	return "\n" + note
}

func sourceKey(source platform.SelectionSource) string {
	return fmt.Sprintf("%s|%d|%s|%s", source.AppID, source.PID, source.Window, source.Control)
}

// clipRunes cuts text to limit runes and reports whether it cut.
func clipRunes(text string, limit int) (string, bool) {
	if utf8.RuneCountInString(text) <= limit {
		return text, false
	}
	return string([]rune(text)[:limit]), true
}
