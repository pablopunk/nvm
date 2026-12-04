package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/safego"
)

// chatAttachmentChooser is the operating system's chooser for what a chat message attaches: any file.
var chatAttachmentChooser = platform.ChooseRequest{Title: "Attach Files", ButtonLabel: "Attach", Multiple: true}

// chatPictureExtensions are the file types a chat attaches as pictures the model sees.
var chatPictureExtensions = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".gif": true}

// unreadablePicture is the line shown for a picture file that cannot be read.
const unreadablePicture = "That picture could not be read."

// chooseChatAttachments opens the operating system's chooser and hands what was chosen to done, on the UI thread:
// pictures read as pictures when pictures is set, every other file by its path. The chooser blocks, so it runs off the
// UI thread; a canceled chooser hands over nothing.
func (p *App) chooseChatAttachments(pictures bool, done func(chat.Attachments)) {
	dialog := p.ports.FileDialog
	if dialog == nil {
		p.Toast(chooserUnavailable)
		return
	}
	safego.Go("ai-chat.attach", func(context.Context) {
		paths, err := dialog.Choose(chatAttachmentChooser)
		attached, problem := readChatAttachments(paths, pictures)
		p.onUI(func() {
			if err != nil {
				p.Toast(chooserUnavailable)
				return
			}
			done(attached)
			if problem != "" {
				p.Toast(problem)
			}
		})
	})
}

// readChatAttachments reads each picture file into a chat image when pictures is set, and attaches every other file by
// its path. It returns what was read and the copy of the first problem, or "" when every picture was read.
func readChatAttachments(paths []string, pictures bool) (chat.Attachments, string) {
	var attached chat.Attachments
	problem := ""
	for _, path := range paths {
		if !pictures || !chatPictureExtensions[strings.ToLower(filepath.Ext(path))] {
			attached.Files = append(attached.Files, chat.NewFile(path))
			continue
		}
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
		attached.Images = append(attached.Images, image)
	}
	return attached, problem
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
