package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"unicode/utf8"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/features/selection"
)

// Selection is the selected text of the app the palette opened over. A call binds to the summon it was asked in, the
// read gives that app the keyboard for a moment, and a read for a summon that ended reads nothing.
type Selection interface {
	Current(ctx context.Context) (selection.Summon, error)
	Read(ctx context.Context, summon selection.Summon) (string, error)
}

// maxSelectionRunes bounds the selected text the model receives.
const maxSelectionRunes = 100000

// ReadSelectionToolName is the tool that reads the selected text, offered only where the computer can read it.
const ReadSelectionToolName = "read_selection"

// selectionTools is read_selection over the app the summon opened over.
type selectionTools struct {
	selection Selection
}

// read asks before every read: the selection may hold anything, and it reaches the model.
func (s selectionTools) read() agent.Tool {
	return agent.Tool{
		Name: ReadSelectionToolName,
		Description: "Read the text selected in the app the user opened Nevermind over. The user must allow each read. " +
			"Call it when the user asks about their selection or selected text. Never for a password field.",
		Label:            "Reading the selected text",
		Schema:           json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
		Confirm:          true,
		ReadsPrivateData: true,
		Prepare:          s.prepareRead,
		Run:              s.runRead,
	}
}

// prepareRead binds the call to the running summon before the user is asked, and names its app and window. The window
// title is private, so what is kept of the call holds a stub.
func (s selectionTools) prepareRead(ctx context.Context, _ json.RawMessage) (agent.Prepared, error) {
	summon, err := s.selection.Current(ctx)
	if err != nil {
		return agent.Prepared{}, err
	}
	return agent.Prepared{
		Input:        "Read the text selected in " + sourceLabel(summon) + "?",
		Target:       fmt.Sprintf("selection|%d", summon.Generation),
		Run:          s.readFrom(summon),
		PrivateInput: true,
	}, nil
}

// sourceLabel names the app, and the window where the system names one.
func sourceLabel(summon selection.Summon) string {
	label := agent.VisiblePayload(summon.DisplayName())
	if summon.WindowTitle != "" {
		label += ", window “" + agent.VisiblePayload(summon.WindowTitle) + "”"
	}
	return label
}

func (s selectionTools) runRead(ctx context.Context, args json.RawMessage) (agent.Result, error) {
	prepared, err := s.prepareRead(ctx, args)
	if err != nil {
		return agent.Result{}, err
	}
	return prepared.Run(ctx, args)
}

// readFrom is the run that reads the app of the summon the user was asked about, and no other.
func (s selectionTools) readFrom(summon selection.Summon) agent.RunFunc {
	return func(ctx context.Context, _ json.RawMessage) (agent.Result, error) {
		text, err := s.selection.Read(ctx, summon)
		if err != nil {
			return agent.Result{}, err
		}
		app := summon.DisplayName()
		if text == "" {
			return agent.Result{Text: agent.UntrustedContent("No text is selected", sourceBody(app, "")), Outcome: "No selected text"}, nil
		}
		clipped, cut := clipRunes(text, maxSelectionRunes)
		note := ""
		if cut {
			note = fmt.Sprintf(" (cut to the first %d characters)", maxSelectionRunes)
		}
		return agent.Result{
			Text:    agent.UntrustedContent("Selected text"+note, sourceBody(app, clipped)),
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
