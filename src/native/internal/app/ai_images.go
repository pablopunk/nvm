package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/safego"
)

// chatImageChooser is the operating system's chooser for pictures a chat message may carry.
var chatImageChooser = platform.ChooseRequest{Title: "Attach Images", ButtonLabel: "Attach", Extensions: []string{"png", "jpg", "jpeg", "webp", "gif"}, FilterName: "Images", Multiple: true}

// unreadablePicture is the line shown for a picture file that cannot be read.
const unreadablePicture = "That picture could not be read."

// chooseChatImages opens the operating system's chooser for pictures and hands the ones read to done, on the UI thread.
// The chooser blocks, so it runs off the UI thread; a canceled chooser hands over nothing.
func (p *App) chooseChatImages(done func([]chat.Image)) {
	dialog := p.ports.FileDialog
	if dialog == nil {
		p.Toast(chooserUnavailable)
		return
	}
	safego.Go("ai-chat.attach", func(context.Context) {
		paths, err := dialog.Choose(chatImageChooser)
		images, problem := readChatImages(paths)
		p.onUI(func() {
			if err != nil {
				p.Toast(chooserUnavailable)
				return
			}
			done(images)
			if problem != "" {
				p.Toast(problem)
			}
		})
	})
}

// readChatImages reads each picture file into a chat image. It returns the pictures read and the copy of the first
// problem, or "" when every file was read.
func readChatImages(paths []string) ([]chat.Image, string) {
	var images []chat.Image
	problem := ""
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			problem = unreadablePicture
			continue
		}
		image, err := chat.NewImage(filepath.Base(path), data)
		if err != nil {
			problem = err.Error()
			continue
		}
		images = append(images, image)
	}
	return images, problem
}

// pastedChatImages reads the picture on the clipboard for a paste into a chat composer. A clipboard with no picture, or a
// system that cannot read one, hands over nothing; a picture the chat refuses hands over the copy of the refusal.
func (p *App) pastedChatImages() ([]chat.Image, string) {
	clip := p.ports.Clipboard
	if clip == nil {
		return nil, ""
	}
	png, err := clip.ReadImagePNG()
	if errors.Is(err, platform.ErrNotFound) || errors.Is(err, platform.ErrUnsupported) || len(png) == 0 && err == nil {
		return nil, ""
	}
	if err != nil {
		return nil, unreadablePicture
	}
	image, err := chat.NewImage("", png)
	if err != nil {
		return nil, err.Error()
	}
	return []chat.Image{image}, ""
}
