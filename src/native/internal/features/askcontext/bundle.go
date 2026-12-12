package askcontext

import (
	"context"
	"strings"
)

// Snippet is a labelled piece of text for the message.
type Snippet struct {
	Name string
	Text string
}

// Picture is an image for the message, already fitted to what a message carries.
type Picture struct {
	Name     string
	MimeType string
	Data     []byte
}

// Bundle is what a message attaches for what was captured.
type Bundle struct {
	Snippets []Snippet
	Pictures []Picture
	// Notes are things asked for and not attached, in the user's words, for a toast.
	Notes []string
}

// Fitter fits a window's PNG to a picture a message carries, or fails when it cannot.
type Fitter func(png []byte) (data []byte, mimeType string, err error)

// Bundle builds the attachments of c. A picture goes as a picture when the model sees pictures and fit makes it fit;
// otherwise its text is read with Sources.Recognize and attached as a snippet, so the question still has its context.
func (c Captured) Bundle(ctx context.Context, sources Sources, seesPictures bool, fit Fitter) Bundle {
	bundle := Bundle{Notes: append([]string(nil), c.Missing...)}
	if names := c.Front.label(); names != "" {
		bundle.Snippets = append(bundle.Snippets, Snippet{Name: "Where: " + names, Text: c.Front.describe()})
	}
	if c.Selection != "" {
		bundle.Snippets = append(bundle.Snippets, Snippet{Name: "Selected text", Text: c.Selection})
	}
	if len(c.PNG) > 0 {
		bundle.addPicture(ctx, c, sources, seesPictures, fit)
	}
	return bundle
}

func (b *Bundle) addPicture(ctx context.Context, c Captured, sources Sources, seesPictures bool, fit Fitter) {
	if seesPictures && fit != nil {
		if data, mimeType, err := fit(c.PNG); err == nil {
			b.Pictures = append(b.Pictures, Picture{Name: "Screenshot", MimeType: mimeType, Data: data})
			return
		}
	}
	if sources.Recognize == nil {
		b.Notes = append(b.Notes, "The window could not be attached as a picture")
		return
	}
	text, err := sources.Recognize(ctx, c.PNG)
	if err != nil || strings.TrimSpace(text) == "" {
		b.Notes = append(b.Notes, "No text was found in the window")
		return
	}
	b.Snippets = append(b.Snippets, Snippet{Name: "Text on screen", Text: text})
}

// label is the short name of the front app and window for a chip.
func (f Front) label() string {
	switch {
	case f.App != "" && f.WindowTitle != "":
		return f.App + " — " + f.WindowTitle
	case f.App != "":
		return f.App
	}
	return f.WindowTitle
}

// describe is the text the model reads about where the question comes from.
func (f Front) describe() string {
	var lines []string
	if f.App != "" {
		lines = append(lines, "App: "+f.App)
	}
	if f.WindowTitle != "" {
		lines = append(lines, "Window: "+f.WindowTitle)
	}
	return strings.Join(lines, "\n")
}
