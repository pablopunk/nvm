package aichat

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/design"
)

// composerLabel names the composer for assistive technology.
const composerLabel = "Message"

// composer is the lens under the transcript: what the next message attaches, then one row with the attach control
// before the input.
func (x *ExtensionChat) composer(k *design.TokenSet) {
	card := ui.Column().Key("chat-composer").Style(s.MinHeight(design.ControlHeight), s.Radius(design.ControlRadius))
	design.Lens(card, k).Children(func() {
		x.attachmentsRow()
		// The input comes first so it is the composer's first focusable, the one the page's keyboard lands on; the row
		// is reversed to show the attach control before it.
		ui.Row().Style(s.Reverse(true), s.Align(s.End)).Children(func() {
			area := ui.TextAreaBase(x.draft).Lines(1, 6).Placeholder(x.placeholder).OnTextKey(x.composerKey).OnPaste(x.pasteImages)
			x.composerArea = area
			area.Style(s.PlaceholderColor(k.Tertiary), s.FontSize(13), s.TextColor(k.Strong), s.Padding(8, design.ControlPad),
				s.PaddingLeft(x.composerLeftInset), s.Grow(1)).Label(composerLabel).Ref(&x.input)
			ui.Show(x.attachesNow, func() {
				ui.Row().Style(s.Height(design.ControlHeight), s.Padding(0, 0, 0, 6), s.Align(s.Center)).Children(func() {
					attachButton(x.pickAttachments)
				})
			})
		})
	})
}

// placeholder is the composer's prompt: the view's, or Message AI.
func (x *ExtensionChat) placeholder() string {
	x.follow()
	if x.spec.Placeholder == "" {
		return "Message AI"
	}
	return x.spec.Placeholder
}

// composerLeftInset is the room before the composer's text: less beside the attach control.
func (x *ExtensionChat) composerLeftInset() float64 {
	if x.attachesNow() {
		return 4
	}
	return design.ControlPad
}

// attaches reports whether the composer offers its attach control: the view takes pictures or files and the host can
// choose them.
func (x *ExtensionChat) attaches() bool {
	return (x.spec.Attach || x.spec.AttachFiles) && x.spec.PickFiles != nil
}

// attachesNow is attaches for a binding: it follows the chat.
func (x *ExtensionChat) attachesNow() bool {
	x.follow()
	return x.attaches()
}

// pickAttachments opens the chooser; pictures stay pictures only where the view takes them.
func (x *ExtensionChat) pickAttachments() {
	if x.attaches() {
		x.spec.PickFiles(x.spec.Attach, x.addAttachments)
	}
}

// pastesImages reports whether a paste may attach the clipboard's picture: the view takes pictures and the host reads them.
func (x *ExtensionChat) pastesImages() bool {
	return x.spec.Attach && x.spec.PasteImages != nil
}

// pasteImages takes a paste that carries no text when the clipboard holds a picture, and attaches it to the next message.
// A paste with text, or with nothing the host can read, goes on as typed text.
func (x *ExtensionChat) pasteImages(text string) bool {
	if text != "" || !x.pastesImages() {
		return false
	}
	images, problem := x.spec.PasteImages()
	if len(images) == 0 {
		if problem != "" && x.host != nil {
			x.host.Toast(problem)
		}
		return problem != ""
	}
	x.addAttachments(chat.Attachments{Images: images})
	return true
}

// addAttachments attaches pictures and files to the next message, as many as the limits allow, and says which limit
// refused the rest. The composer takes the keyboard back, as the chooser that picked them took it away.
func (x *ExtensionChat) addAttachments(incoming chat.Attachments) {
	attached := x.attached.Peek()
	images, problem := chat.AddImages(attached.Images, incoming.Images)
	files, fileProblem := chat.AddFiles(attached.Files, incoming.Files)
	x.attached.Set(chat.Attachments{Images: images, Files: files})
	x.focusComposer()
	if problem == "" {
		problem = fileProblem
	}
	if problem != "" && x.host != nil {
		x.host.Toast(problem)
	}
}

// removeAttachment takes an attachment off the next message: the picture at index, or past the pictures, the file.
func (x *ExtensionChat) removeAttachment(index int) {
	attached := x.attached.Peek()
	images, files := attached.Images, attached.Files
	if index < len(images) {
		x.attached.Set(chat.Attachments{Images: slices.Delete(slices.Clone(images), index, index+1), Files: files})
		return
	}
	index -= len(images)
	if index < len(files) {
		x.attached.Set(chat.Attachments{Images: images, Files: slices.Delete(slices.Clone(files), index, index+1)})
	}
}

// composerKey answers the composer's text: Enter sends what is typed, Shift+Enter breaks the line. Enter never allows a
// waiting question, so a stray or queued Enter cannot approve anything.
func (x *ExtensionChat) composerKey(key ui.TextKey) bool {
	if key.Key != ui.KeyEnter || key.Mods != 0 {
		return false
	}
	if x.send(key.Text()) {
		key.SetText("")
	}
	return true
}

// send hands the typed text and the attachments to the view. A message needs text or an attachment: an empty or blank
// composer sends nothing and answers nothing.
func (x *ExtensionChat) send(typed string) bool {
	text := strings.TrimSpace(typed)
	attached := x.attached.Peek()
	if text == "" && attached.Empty() {
		return false
	}
	if x.spec.Send == nil || x.sendBlocked() {
		return false
	}
	x.page.scrollToEnd()
	x.draft.Set("")
	x.attached.Set(chat.Attachments{})
	x.spec.Send(x.host, text, attached, func() { x.restoreUnsent(typed, attached) })
	return true
}

// sendBlocked reports whether a message cannot be sent now: the host says the turn still runs, or the transcript shows
// a reply arriving with no question waiting.
func (x *ExtensionChat) sendBlocked() bool {
	return x.spec.Answering || (x.presentation.busy && !x.awaitingAnswer())
}

// restoreUnsent puts a message the owner could not send back in the composer, unless the user started another one.
func (x *ExtensionChat) restoreUnsent(typed string, attached chat.Attachments) {
	if x.draft.Peek() == "" && x.attached.Peek().Empty() {
		x.draft.Set(typed)
		x.attached.Set(attached)
	}
}

// canSend reports whether text or an attachment makes a message. A binding calling it follows the attachments.
func (x *ExtensionChat) canSend(text string) bool {
	return text != "" || !x.attached.Get().Empty()
}
