package app

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pablopunk/nvm/native/internal/features/ocr"
	"github.com/pablopunk/nvm/native/internal/safego"
	"github.com/pablopunk/nvm/native/internal/search"
	"github.com/pablopunk/nvm/native/internal/shortcuts"
)

// paletteHideSettle is how long the palette is given to leave the screen before a capture of the whole screen.
const paletteHideSettle = 300 * time.Millisecond

// errNoScreenText is the failure of a read that found no text.
var errNoScreenText = errors.New("No text was found on screen")

// screenOCR is the OCR service that captures the screen, for the computers that cannot capture one window.
func (p *App) screenOCR() *ocr.Service {
	return ocr.New(ocr.Deps{Text: p.ports.Text, Capture: p.ports.Capture, FS: p.ports.FS, TempDir: screenReadDir()})
}

// copyScreenTextCommands is the Copy Text from Screen command, or none where this computer can neither capture the
// window the palette opened over nor the screen, and read its text.
func (p *App) copyScreenTextCommands() []command {
	window := p.screenReadable()
	if !window && !p.screenOCR().Availability(p.ports.Capabilities).Screen {
		return nil
	}
	return []command{{
		ID: shortcuts.CommandCopyScreenText, Title: "Copy Text from Screen", Icon: "scan-text",
		Keywords: "ocr screenshot recognize text copy screen window read", Dismiss: search.DismissNever, Hidden: true,
		Subtitle: "Read the text on screen and copy it",
		Run:      func(h search.Host) { p.copyScreenText(h, window) },
	}}
}

// copyScreenText reads the text on screen off the UI thread, copies it and says so. Where the window the palette opened
// over can be captured alone, the palette stays up until the capture is done and the window is read; elsewhere the
// palette leaves first and the whole screen is read.
func (p *App) copyScreenText(h search.Host, window bool) {
	front := p.frontAtSummon()
	if !window {
		h.Hide()
	}
	safego.Go("screen-text.copy", func(ctx context.Context) {
		if !window {
			<-p.ports.Clock.After(paletteHideSettle)
		}
		text, err := p.readScreenText(ctx, window, front)
		p.onUI(func() { p.finishCopyScreenText(h, window, text, err) })
	})
}

// readScreenText is the text of the window or the screen.
func (p *App) readScreenText(ctx context.Context, window bool, _ summonFront) (string, error) {
	if !window {
		result, err := p.screenOCR().Screen(ctx, ocr.Options{})
		return result.Text, err
	}
	current, err := p.screenSummons().Current()
	if err != nil {
		return "", err
	}
	resolved, err := p.screenSummons().Resolve(ctx, current)
	if err != nil {
		return "", err
	}
	return p.screenSummons().Read(ctx, resolved)
}

// finishCopyScreenText copies text, or says why it could not be read, and closes the palette over a copy.
func (p *App) finishCopyScreenText(h search.Host, window bool, text string, err error) {
	if err == nil && strings.TrimSpace(text) == "" {
		err = errNoScreenText
	}
	if err == nil {
		err = p.ports.Clipboard.WriteText(text)
	}
	if err != nil {
		p.say(h, window, err.Error())
		return
	}
	p.say(h, window, "Copied "+strconv.Itoa(utf8.RuneCountInString(text))+" characters from the screen")
	if window {
		h.Hide()
	}
}

// say shows a message in the palette while it is up, and as a notification once it has left.
func (p *App) say(h search.Host, paletteUp bool, message string) {
	if paletteUp {
		h.Toast(message)
		return
	}
	p.notifySystem("Copy Text from Screen", message)
}
