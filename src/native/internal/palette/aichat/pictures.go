package aichat

import (
	"encoding/base64"
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/design"
)

// thumbnailLimit bounds how many decoded pictures stay in memory; the cache starts again past it.
const thumbnailLimit = 32

// thumbnails keeps the decoded pictures the chat draws, keyed by their data, so a frame does not decode them again.
// Only the UI thread draws, so it needs no lock.
var thumbnails = map[string]ui.ImageSource{}

// thumbnail returns the decoded picture of image, or nil when its bytes do not decode.
func thumbnail(image chat.Image) ui.ImageSource {
	key := thumbnailKey(image.Data)
	if src, ok := thumbnails[key]; ok {
		return src
	}
	if len(thumbnails) >= thumbnailLimit {
		thumbnails = map[string]ui.ImageSource{}
	}
	var src ui.ImageSource
	if data, err := base64.StdEncoding.DecodeString(image.Data); err == nil {
		if bitmap, err := ui.DecodeBitmap(data); err == nil {
			src = bitmap
		}
	}
	thumbnails[key] = src
	return src
}

// thumbnailKey names a picture's data by its length and its ends, which tell pictures apart without hashing them.
func thumbnailKey(data string) string {
	if len(data) <= 128 {
		return data
	}
	return fmt.Sprintf("%d:%s:%s", len(data), data[:64], data[len(data)-64:])
}

// picture draws image at width by height, or a placeholder where it does not decode.
func picture(image chat.Image, width, height float32) {
	k := design.Tokens()
	src := thumbnail(image)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if src == nil {
		// TODO(mygo 1.0): .Background(k.Interactive) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(k.EdgeSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(width), s.Height(height), s.Radius(6), s.Background(k.Interactive), s.BorderWidth(1), s.BorderColor(k.EdgeSubtle), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(design.Icon("image")).Style(s.FontSize(14), s.TextColor(k.Muted))
		})
		return
	}
	ui.Image(src).Style(s.Width(width), s.Height(height), s.Radius(6))
}

// fittedPicture is the size a picture of its own shape takes when it must fit a box of maxWidth by maxHeight.
func fittedPicture(image chat.Image, maxWidth, maxHeight float32) (float32, float32) {
	src := thumbnail(image)
	if src == nil {
		return maxWidth / 2, maxHeight / 2
	}
	w, h := ui.ImageSize(src)
	if w <= 0 || h <= 0 {
		return maxWidth / 2, maxHeight / 2
	}
	scale := min(1, maxWidth/w, maxHeight/h)
	return w * scale, h * scale
}

// messagePictures draws the pictures of a user message, right-aligned above its text as the desktop app's are.
func messagePictures(images []chat.Image) {
	ui.Row().Style(s.Gap(6)).Children(func() {
		ui.Spacer()
		ui.Row().Style(s.Gap(6), s.Wrap(true), s.MaxWidth(440)).Children(func() {
			for _, image := range images {
				width, height := fittedPicture(image, 200, 160)
				picture(image, width, height)
			}
		})
	})
}
