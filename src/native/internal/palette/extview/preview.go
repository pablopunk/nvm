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
		Body: func(h search.Host) {
			s.showsOn(h, func() { drawReadingBody(func() { drawnOn(h, s.previewLook, s.drawPreview) }) })
		},
	}
}

// previewLook is what a preview page shows: the view's preview and subtitle, which a refresh replaces, and its picture
// once it has loaded. A new look remakes the content inside the scroll view, which keeps its place.
type previewLook struct {
	preview  *api.PreviewSpec
	subtitle string
	image    *ui.Bitmap
	loaded   bool
}

func (s *Session) previewLook() previewLook {
	look := previewLook{preview: s.view.Preview, subtitle: s.view.Subtitle}
	if look.preview != nil {
		look.image, look.loaded = s.loadedImage(imageRef(look.preview.Image))
	}
	return look
}

// loadedImage is the picture of ref and whether its load ended, a nil picture with true when it failed.
func (s *Session) loadedImage(ref string) (*ui.Bitmap, bool) {
	s.guard.Lock()
	defer s.guard.Unlock()
	bm, loaded := s.images[ref]
	return bm, loaded
}

func (s *Session) drawPreview(look previewLook) {
	preview := look.preview
	if preview != nil && preview.Image != nil {
		drawPreviewImage(imageRef(preview.Image), look)
	}
	switch {
	case preview != nil && preview.Markdown != "":
		drawMarkdown(preview.Markdown, s.markdown)
	case preview != nil && preview.Text != "":
		drawPlainText(preview.Text)
	default:
		drawPlainText(look.subtitle)
	}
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
		ui.Text(text).Style(style.FontSize(11), style.TextColor(t.Secondary))
	})
}

// drawPreviewImage draws the preview's image, or a short note while it loads or when it cannot be loaded.
func drawPreviewImage(ref string, look previewLook) {
	if ref == "" {
		return
	}
	switch {
	case look.image != nil:
		ui.Image(look.image).Style(style.Grow(1))
	case look.loaded:
		drawPlainText("This image could not be loaded.")
	default:
		drawPlainText("Loading the image…")
	}
}
