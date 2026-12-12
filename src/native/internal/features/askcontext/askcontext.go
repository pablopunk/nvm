// Package askcontext captures what the user is looking at, for a chat that asks about it: the text selected in the app
// the palette opened over, a picture of that app's window, and the names of the app and window.
//
// Layer: features. Running the command that asks is the user's consent, so nothing here asks again. Every source is a
// function the host binds to the summon the command ran in: a source the computer cannot provide is nil and is left out
// of the result, never failed. The sources run together and are all done before Capture returns, so the chat that
// carries the result opens after the capture, never over a palette that already moved on.
package askcontext

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

// captureTimeout bounds one capture, so a source that stops answering cannot keep the chat from opening.
const captureTimeout = 20 * time.Second

// Want says what the command asks for.
type Want struct {
	Selection bool
	Screen    bool
}

// Front names the app in front of the palette and its focused window. Either may be empty.
type Front struct {
	App         string
	WindowTitle string
}

// Sources are the ways this computer can read what the user looks at. A nil source is one the computer lacks.
type Sources struct {
	// Front names the app and window.
	Front func(ctx context.Context) Front
	// Selection returns the selected text, or "" when nothing is selected.
	Selection func(ctx context.Context) (string, error)
	// Picture returns a PNG of the window alone.
	Picture func(ctx context.Context) ([]byte, error)
	// Recognize reads the text of a PNG, for a picture the model cannot be given.
	Recognize func(ctx context.Context, png []byte) (string, error)
}

// Captured is what one capture found. Missing says, for each thing asked for and not found, why in the user's words.
type Captured struct {
	Front     Front
	Selection string
	PNG       []byte
	Missing   []string
}

// Capture reads what want asks for through sources, all at once, and returns when every source is done. A selection
// of only whitespace counts as none.
func Capture(ctx context.Context, sources Sources, want Want) Captured {
	ctx, cancel := context.WithTimeout(ctx, captureTimeout)
	defer cancel()
	var (
		out Captured
		wg  sync.WaitGroup
		mu  sync.Mutex
	)
	missing := func(reason string) {
		mu.Lock()
		out.Missing = append(out.Missing, reason)
		mu.Unlock()
	}
	run := func(task func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			task()
		}()
	}
	if sources.Front != nil {
		run(func() { out.Front = sources.Front(ctx) })
	}
	if want.Selection {
		run(func() { readSelection(ctx, sources, &out, &mu, missing) })
	}
	if want.Screen {
		run(func() { readPicture(ctx, sources, &out, &mu, missing) })
	}
	wg.Wait()
	return out
}

func readSelection(ctx context.Context, sources Sources, out *Captured, mu *sync.Mutex, missing func(string)) {
	if sources.Selection == nil {
		missing("This computer cannot read the selected text")
		return
	}
	text, err := sources.Selection(ctx)
	switch {
	case err != nil:
		missing(reasonOf(err, "The selected text could not be read"))
	case strings.TrimSpace(text) == "":
		missing("No text is selected")
	default:
		mu.Lock()
		out.Selection = text
		mu.Unlock()
	}
}

func readPicture(ctx context.Context, sources Sources, out *Captured, mu *sync.Mutex, missing func(string)) {
	if sources.Picture == nil {
		missing("This computer cannot capture the window")
		return
	}
	png, err := sources.Picture(ctx)
	if err != nil {
		missing(reasonOf(err, "The window could not be captured"))
		return
	}
	mu.Lock()
	out.PNG = png
	mu.Unlock()
}

// reasonOf is the copy of err, which the host words for the user, or fallback for an error that is not words.
func reasonOf(err error, fallback string) string {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || err.Error() == "" {
		return fallback
	}
	return err.Error()
}

// Empty reports whether nothing was captured: no selection, no picture. Names alone do not make a message.
func (c Captured) Empty() bool {
	return c.Selection == "" && len(c.PNG) == 0
}
