package aichat

import (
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
	placeholder := x.spec.Placeholder
	if placeholder == "" {
		placeholder = "Message AI"
	}
	card := ui.Column().Key("chat-composer").Style(s.MinHeight(design.ControlHeight), s.Radius(design.ControlRadius))
	design.Lens(card, k).Children(func() {
		if !x.attached.Empty() {
			attachmentsRow(x.attached, x.removeAttachment)
		}
		// The input comes first so it is the composer's first focusable, the one the page's keyboard lands on; the row
		// is reversed to show the attach control before it.
		ui.Row().Style(s.Reverse(true), s.Align(s.End)).Children(func() {
			left := float32(design.ControlPad)
			if x.attaches() {
				left = 4
			}
			// TODO(mygo 1.0): ui.TextAreaBase takes a signal in 1.0, not a pointer: keep x.draft in a *ui.Signal and pass it
			// TODO(mygo 1.0): .PlaceholderColor(k.Tertiary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.Strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
			input := ui.TextAreaBase(&x.draft).Lines(1, 6).Placeholder(placeholder).
				OnTextKey(x.composerKey).Bind(&x.input).
				Style(s.PlaceholderColor(k.Tertiary), s.FontSize(13), s.TextColor(k.Strong), s.Padding(8, design.ControlPad, 8, left), s.Grow(1)).Label(composerLabel)
			if x.pastesImages() {
				input.OnPaste(x.pasteImages)
			}
			x.composing = input.Composing()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if x.attaches() {
				ui.Row().Style(s.Height(design.ControlHeight), s.Padding(0, 0, 0, 6), s.Align(s.Center)).Children(func() {
					attachButton(x.pickAttachments)
				})
			}
		})
	})
}

// attaches reports whether the composer offers its attach control: the view takes pictures or files and the host can
// choose them.
func (x *ExtensionChat) attaches() bool {
	return (x.spec.Attach || x.spec.AttachFiles) && x.spec.PickFiles != nil
}

// pickAttachments opens the chooser; pictures stay pictures only where the view takes them.
func (x *ExtensionChat) pickAttachments() {
	x.spec.PickFiles(x.spec.Attach, x.addAttachments)
}

// pastesImages reports whether a paste may attach the clipboard's picture: the view takes pictures and the host reads them.
func (x *ExtensionChat) pastesImages() bool {
	return x.spec.Attach && x.spec.PasteImages != nil
}

// pasteImages takes a paste that carries no text when the clipboard holds a picture, and attaches it to the next message.
// A paste with text, or with nothing the host can read, goes on as typed text.
func (x *ExtensionChat) pasteImages(text string) bool {
	if text != "" {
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
	images, problem := chat.AddImages(x.attached.Images, incoming.Images)
	files, fileProblem := chat.AddFiles(x.attached.Files, incoming.Files)
	x.attached = chat.Attachments{Images: images, Files: files}
	x.input.Focus()
	if problem == "" {
		problem = fileProblem
	}
	if problem != "" && x.host != nil {
		x.host.Toast(problem)
	}
}

// removeAttachment takes an attachment off the next message: the picture at index, or past the pictures, the file.
func (x *ExtensionChat) removeAttachment(index int) {
	images, files := x.attached.Images, x.attached.Files
	if index < len(images) {
		x.attached.Images = append(images[:index:index], images[index+1:]...)
		return
	}
	index -= len(images)
	x.attached.Files = append(files[:index:index], files[index+1:]...)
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
	if text == "" && x.attached.Empty() {
		return false
	}
	if x.spec.Send == nil || x.sendBlocked() {
		return false
	}
	attached := x.attached
	x.page.list.ScrollToEnd()
	x.draft, x.attached = "", chat.Attachments{}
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
	if x.draft == "" && x.attached.Empty() {
		x.draft, x.attached = typed, attached
	}
}

func (x *ExtensionChat) canSend(text string) bool {
	return text != "" || !x.attached.Empty()
}
