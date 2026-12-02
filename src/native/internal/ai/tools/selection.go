package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"unicode/utf8"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/features/selection"
)

// Selection is the selected text of the text field the palette held when it opened. A call binds to the summon it was
// asked in, and a read for a summon that ended reads nothing.
type Selection interface {
	Current() (selection.Summon, error)
	Read(ctx context.Context, summon selection.Summon) (string, error)
}

// maxSelectionRunes bounds the selected text the model receives.
const maxSelectionRunes = 100000

// ReadSelectionToolName is the tool that reads the selected text, offered only where the computer can read it.
const ReadSelectionToolName = "read_selection"

// selectionTools is read_selection over the summon's held text field.
type selectionTools struct {
	selection Selection
}

// read asks before every read: the selection may hold anything, and it reaches the model.
func (s selectionTools) read() agent.Tool {
	return agent.Tool{
		Name: ReadSelectionToolName,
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

// prepareRead binds the call to the running summon before the user is asked, and names its app and window.
func (s selectionTools) prepareRead(json.RawMessage) (agent.Prepared, error) {
	summon, err := s.selection.Current()
	if err != nil {
		return agent.Prepared{}, err
	}
	return agent.Prepared{
		Input:  "Read the text selected in " + sourceLabel(summon) + "?",
		Target: fmt.Sprintf("selection|%d", summon.Generation),
		Run:    s.readFrom(summon),
	}, nil
}

// sourceLabel names the app, and the window where the system names one.
func sourceLabel(summon selection.Summon) string {
	label := agent.VisiblePayload(summon.Source.DisplayName())
	if summon.Source.WindowTitle != "" {
		label += ", window “" + agent.VisiblePayload(summon.Source.WindowTitle) + "”"
	}
	return label
}

func (s selectionTools) runRead(ctx context.Context, args json.RawMessage) (agent.Result, error) {
	prepared, err := s.prepareRead(args)
	if err != nil {
		return agent.Result{}, err
	}
	return prepared.Run(ctx, args)
}

// readFrom is the run that reads the field of the summon the user was asked about, and no other.
func (s selectionTools) readFrom(summon selection.Summon) agent.RunFunc {
	return func(ctx context.Context, _ json.RawMessage) (agent.Result, error) {
		text, err := s.selection.Read(ctx, summon)
		if err != nil {
			return agent.Result{}, err
		}
		app := summon.Source.DisplayName()
		if text == "" {
			return agent.Result{Text: "No text is selected in " + app + ".", Outcome: "No selected text"}, nil
		}
		clipped, cut := clipRunes(text, maxSelectionRunes)
		note := ""
		if cut {
			note = fmt.Sprintf(" (cut to the first %d characters)", maxSelectionRunes)
		}
		return agent.Result{
			Text:    "Text selected in " + app + note + ":\n" + clipped,
			Outcome: fmt.Sprintf("Read %d characters from %s", utf8.RuneCountInString(text), app),
		}, nil
	}
}

// clipRunes cuts text to limit runes and reports whether it cut.
func clipRunes(text string, limit int) (string, bool) {
	if utf8.RuneCountInString(text) <= limit {
		return text, false
	}
	return string([]rune(text)[:limit]), true
}
