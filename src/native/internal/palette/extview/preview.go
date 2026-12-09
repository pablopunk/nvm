package extview

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// previewPage is a read-only page of content the extension already has. Its body is Markdown when it has any, else
// plain text, else the view's subtitle. A preview image is drawn above its text once it has loaded.
func (s *Session) previewPage() *palette.View {
	if s.view.Preview != nil {
		s.requestImage(imageRef(s.view.Preview.Image))
	}
	return &palette.View{
		Title: s.view.Title, HideInput: true,
		Body: func(_ search.Host) { s.drawPreview() },
	}
}

func (s *Session) drawPreview() {
	preview := s.view.Preview
	drawReadingBody(func() {
		if preview != nil && preview.Image != nil {
			s.drawPreviewImage(preview.Image)
		}
		switch {
		case preview != nil && preview.Markdown != "":
			drawMarkdown(preview.Markdown, s.markdown)
		case preview != nil && preview.Text != "":
			drawPlainText(preview.Text)
		default:
			drawPlainText(s.view.Subtitle)
		}
	})
}

// drawReadingBody scrolls the content of a page that is read, inset from the pane like the text of a control. Its text
// is selectable, so part of it can be copied.
func drawReadingBody(content func()) {
	ui.ScrollView().Style(style.Grow(1)).Children(func() {
		ui.Column().Style(style.Gap(design.Inset), style.Padding(design.Inset, design.ReadingInset)).Selectable().Children(content)
	})
}

// drawNotice is the one-line body of a page the palette cannot fill.
func drawNotice(text string) {
	t := design.Tokens()
	ui.Column().Style(style.Grow(1), style.Padding(14)).Children(func() {
		// TODO(mygo 1.0): .TextColor(t.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(text).Style(style.FontSize(11), style.TextColor(t.Secondary))
	})
}

// drawPreviewImage draws the preview's image, or a short note while it loads or when it cannot be loaded.
func (s *Session) drawPreviewImage(image *api.Image) {
	ref := imageRef(image)
	if ref == "" {
		return
	}
	s.guard.Lock()
	bm, loaded := s.images[ref]
	s.guard.Unlock()
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case bm != nil:
		ui.Image(bm).Style(style.Grow(1))
	case loaded:
		drawPlainText("This image could not be loaded.")
	default:
		drawPlainText("Loading the image…")
	}
}
