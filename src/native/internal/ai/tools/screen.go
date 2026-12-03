package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/features/screentext"
)

// Screen is the text of the window the palette opened over. A call binds to the summon it was asked in, resolves that
// app's window before the user is asked, and a read for a summon that ended reads nothing.
type Screen interface {
	Current() (screentext.Summon, error)
	Resolve(ctx context.Context, summon screentext.Summon) (screentext.Summon, error)
	Read(ctx context.Context, summon screentext.Summon) (string, error)
}

// maxScreenRunes bounds the window text the model receives.
const maxScreenRunes = 100000

// ReadScreenToolName is the tool that reads the text on screen, offered only where the computer can read one window.
const ReadScreenToolName = "read_screen"

// screenTools is read_screen over the frontmost window of the summon's app.
type screenTools struct {
	screen Screen
}

// read asks before every read: the window may show anything, and its text reaches the model.
func (s screenTools) read() agent.Tool {
	return agent.Tool{
		Name: ReadScreenToolName,
		Description: "Read the text shown in the window the user opened Nevermind over, recognized on this computer. " +
			"The user must allow each read. Call it when the user asks what is on their screen or in that window.",
		Label:            "Reading the text on screen",
		Schema:           json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
		Confirm:          true,
		ReadsPrivateData: true,
		Prepare:          s.prepareRead,
		Run:              s.runRead,
	}
}

// prepareRead binds the call to the running summon and resolves its app's frontmost window before the user is asked,
// on the turn's goroutine, and names the app and the window.
func (s screenTools) prepareRead(ctx context.Context, _ json.RawMessage) (agent.Prepared, error) {
	current, err := s.screen.Current()
	if err != nil {
		return agent.Prepared{}, err
	}
	summon, err := s.screen.Resolve(ctx, current)
	if err != nil {
		return agent.Prepared{}, err
	}
	return agent.Prepared{
		Input:        "Read the text on screen in " + windowLabel(summon) + "?",
		Target:       fmt.Sprintf("screen|%d", summon.Generation),
		Run:          s.readFrom(summon),
		PrivateInput: true,
	}, nil
}

// windowLabel names the app, and the window where the system names one.
func windowLabel(summon screentext.Summon) string {
	label := agent.VisiblePayload(summon.Window.DisplayName())
	if summon.Window.Title != "" {
		label += " — " + agent.VisiblePayload(summon.Window.Title)
	}
	return label
}

func (s screenTools) runRead(ctx context.Context, args json.RawMessage) (agent.Result, error) {
	prepared, err := s.prepareRead(ctx, args)
	if err != nil {
		return agent.Result{}, err
	}
	return prepared.Run(ctx, args)
}

// readFrom is the run that reads the window of the summon the user was asked about, and no other.
func (s screenTools) readFrom(summon screentext.Summon) agent.RunFunc {
	return func(ctx context.Context, _ json.RawMessage) (agent.Result, error) {
		text, err := s.screen.Read(ctx, summon)
		if err != nil {
			return agent.Result{}, err
		}
		app := summon.Window.DisplayName()
		if strings.TrimSpace(text) == "" {
			return agent.Result{Text: agent.UntrustedContent("No text was found on screen", sourceBody(app, "")), Outcome: "No text on screen"}, nil
		}
		clipped, cut := clipRunes(text, maxScreenRunes)
		note := ""
		if cut {
			note = fmt.Sprintf(" (cut to the first %d characters)", maxScreenRunes)
		}
		return agent.Result{
			Text:    agent.UntrustedContent("Text recognized on screen"+note, sourceBody(app, clipped)),
			Outcome: fmt.Sprintf("Read %d characters from %s", utf8.RuneCountInString(text), app),
		}, nil
	}
}

// sourceBody is an untrusted block's body: the app the text came from, then the text. The app's name is the app's own
// words, so it stays inside the block with the text.
func sourceBody(app, text string) string {
	body := "App: " + app
	if text != "" {
		body += "\n\n" + text
	}
	return body
}
