package app

import (
	"context"
	"errors"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/features/askcontext"
	"github.com/pablopunk/nvm/native/internal/features/ocr"
	"github.com/pablopunk/nvm/native/internal/features/screenpic"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/safego"
)

// errNothingToAsk is the failure of a command that found nothing to ask about and gave no reason.
var errNothingToAsk = errors.New("there is nothing to ask about")

// summonFront is the app the palette opened over, read on the UI thread, before any capture runs off it.
type summonFront struct {
	pid  int
	name string
}

// frontAtSummon snapshots the app the palette opened over. It runs on the UI thread, where the palette's summon is read.
func (p *App) frontAtSummon() summonFront {
	record := p.windowFocus.load()
	front := summonFront{pid: record.target.PID, name: record.appName}
	if front.pid <= 0 && p.Palette != nil {
		if focus, known := p.Summoned(); known {
			front.pid = focus.PID
		}
	}
	return front
}

// contextSources are the ways this computer reads what the user looks at, bound to the summon the command ran in. A
// source the computer lacks is nil, so the capture leaves it out.
func (p *App) contextSources(front summonFront) askcontext.Sources {
	sources := askcontext.Sources{Front: func(ctx context.Context) askcontext.Front { return p.nameFront(ctx, front) }}
	switch {
	case p.selectionReadable():
		sources.Selection = p.readSummonSelection
	case p.primarySelectionReadable():
		sources.Selection = p.ports.PrimarySelection.ReadPrimarySelection
	}
	if p.screenReadable() {
		sources.Picture = p.captureSummonWindow
		sources.Recognize = p.recognizeWindowPicture
	}
	return sources
}

// primarySelectionReadable reports whether this computer keeps a primary selection the app can read.
func (p *App) primarySelectionReadable() bool {
	return p.ports.PrimarySelection != nil && p.ports.Capabilities.Supported(platform.CapabilitySelectionPrimary)
}

// nameFront names the app and the focused window of the summon, where the window system can.
func (p *App) nameFront(ctx context.Context, front summonFront) askcontext.Front {
	named := askcontext.Front{App: front.name}
	if p.ports.Windows == nil || front.pid <= 0 {
		return named
	}
	ctx, cancel := context.WithTimeout(ctx, selectionNameTimeout)
	defer cancel()
	window, err := p.ports.Windows.FocusedWindow(ctx, front.pid)
	if err != nil {
		return named
	}
	if named.App == "" {
		named.App = window.AppName
	}
	named.WindowTitle = window.Title
	return named
}

// readSummonSelection reads the selection of the app the summon opened over, through the guarded read.
func (p *App) readSummonSelection(ctx context.Context) (string, error) {
	summon, err := p.summons().Current(ctx)
	if err != nil {
		return "", err
	}
	return p.summons().Read(ctx, summon)
}

// captureSummonWindow captures the window the summon opened over, alone: the palette is not in the picture.
func (p *App) captureSummonWindow(ctx context.Context) ([]byte, error) {
	current, err := p.screenSummons().Current()
	if err != nil {
		return nil, err
	}
	resolved, err := p.screenSummons().Resolve(ctx, current)
	if err != nil {
		return nil, err
	}
	return p.screenSummons().Picture(ctx, resolved)
}

// recognizeWindowPicture reads the text of a window picture, for a model that cannot be given the picture.
func (p *App) recognizeWindowPicture(ctx context.Context, png []byte) (string, error) {
	result, err := p.screenWindowReader().ImagePNG(ctx, png, ocr.Options{})
	return result.Text, err
}

// StartAbout starts a chat about what the user looks at: it captures what about asks for, off the UI thread, and then,
// on the UI thread, creates the chat and calls done with it. With no prompt the capture waits in the chat's composer as
// attachments the user can remove, and they type the question; with a prompt it is sent along. A capture that found
// nothing starts no chat and done gets the reason.
func (c extensionChatPages) StartAbout(prompt string, about api.ChatContext, typedByUser bool, done func(chatID string, notes []string, err error)) {
	p := c.p
	front := p.frontAtSummon()
	sources := p.contextSources(front)
	seesPictures := p.contextChatSeesPictures()
	safego.Go("ask-ai.capture", func(ctx context.Context) {
		captured := askcontext.Capture(ctx, sources, askcontext.Want{Selection: about.Selection, Screen: about.Screen})
		bundle := captured.Bundle(ctx, sources, seesPictures, fitWindowPicture)
		p.onUI(func() {
			p.presentPalette()
			if captured.Empty() && len(bundle.Snippets) <= 1 && len(bundle.Pictures) == 0 {
				done("", nil, firstNote(bundle.Notes))
				return
			}
			id, notes, err := p.startAboutChat(prompt, bundle, typedByUser)
			done(id, notes, err)
		})
	})
}

// contextChatSeesPictures reports whether the model an Ask AI chat starts on takes pictures; where it does not, the
// capture is read as text instead.
func (p *App) contextChatSeesPictures() bool {
	if p.chats == nil {
		return false
	}
	_, tier := startedChatKind(apiKindContext)
	return p.chats.ModelSeesPictures(tier)
}

// fitWindowPicture fits a window's PNG to a picture a message carries.
func fitWindowPicture(png []byte) ([]byte, string, error) {
	data, mime, err := screenpic.Fit(png, screenpic.ChatMessage)
	return data, mime, err
}

// firstNote is the reason a capture found nothing: the first thing it could not read.
func firstNote(notes []string) error {
	if len(notes) == 0 {
		return errNothingToAsk
	}
	return errors.New(notes[0])
}

// startAboutChat creates the chat for bundle on the UI thread and returns its ID and what could not be attached.
func (p *App) startAboutChat(prompt string, bundle askcontext.Bundle, typedByUser bool) (string, []string, error) {
	pages := extensionChatPages{p: p}
	id, err := pages.Start(apiKindContext, "", "", false)
	if err != nil {
		return "", nil, err
	}
	images, notes := contextImages(bundle)
	notes = append(bundle.Notes, notes...)
	if prompt != "" {
		attached := chat.Attachments{Images: images}
		for _, snippet := range bundle.Snippets {
			attached.Snippets = append(attached.Snippets, chat.Snippet{Name: snippet.Name, Text: snippet.Text})
		}
		return id, notes, pages.Send(id, prompt, attached, typedByUser)
	}
	seed := contextSeed{}
	for _, image := range images {
		seed.images = append(seed.images, api.ChatImage{Title: image.Name, DataURL: image.DataURL()})
	}
	for _, snippet := range bundle.Snippets {
		seed.files = append(seed.files, p.contextHeld.hold(chat.Snippet{Name: snippet.Name, Text: snippet.Text}))
	}
	p.contextHeld.seed(id, seed)
	return id, notes, nil
}

// contextImages are the pictures of bundle as the chat takes them, and the reason for each it refused.
func contextImages(bundle askcontext.Bundle) ([]chat.Image, []string) {
	var images []chat.Image
	var notes []string
	for _, picture := range bundle.Pictures {
		image, err := chat.NewImage(picture.Name, picture.Data)
		if err != nil {
			notes = append(notes, err.Error())
			continue
		}
		images = append(images, image)
	}
	return images, notes
}

// presentPalette shows the palette when a capture ends with it hidden, as after a dictation started by its shortcut, so the
// chat that opens is seen.
func (p *App) presentPalette() {
	if p.Palette != nil && !p.Palette.Visible() {
		p.Show()
	}
}
