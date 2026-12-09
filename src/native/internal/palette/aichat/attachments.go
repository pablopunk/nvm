package aichat

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/design"
)

// attachmentSize is the side of a picture's thumbnail in the composer, in DIPs.
const attachmentSize = 48

// attachLabel names the attach control.
const attachLabel = "Attach files"

// attachButton is the + before the input that opens the chooser for what the next message attaches. A click leaves the
// keyboard on the input, so what the user types after attaching reaches the message.
func attachButton(pick func()) {
	k := design.Tokens()
	button := ui.ButtonBase().Style(s.Padding(5), s.Radius(design.ControlRadius), s.Hover(s.Background(k.Interactive))).
		Label(attachLabel).KeepFocus().OnClick(pick)
	button.Children(func() {
		ui.Icon(design.Icon("plus")).Style(s.FontSize(14), s.TextColor(k.Secondary))
	})
}

// attachmentsRow is the row of what the next message carries: picture thumbnails, then file chips, each with a control
// that removes it by its index in that order. It is made again as the attachments change, and is empty without any.
func (x *ExtensionChat) attachmentsRow() {
	ui.Dynamic(func() {
		attached := x.attached.Get()
		if attached.Empty() {
			return
		}
		ui.Row().Style(s.Gap(8), s.Wrap(true), s.Padding(8, 8, 0, 8), s.Align(s.Center)).Children(func() {
			for index, image := range attached.Images {
				ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					width, height := fittedPicture(image, attachmentSize, attachmentSize)
					picture(image, width, height)
					removeButton(imageLabel(image, index), func() { x.removeAttachment(index) })
				})
			}
			for index, file := range attached.Files {
				ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					fileChip(file)
					removeButton(file.Name, func() { x.removeAttachment(len(attached.Images) + index) })
				})
			}
		})
	})
}

// removeButton is the control that takes the attachment named name off the message.
func removeButton(name string, remove func()) {
	k := design.Tokens()
	button := ui.ButtonBase().Style(s.Padding(3), s.Radius(10), s.Hover(s.Background(k.Interactive))).Label("Remove " + name).OnClick(remove)
	button.Children(func() {
		ui.Icon(design.Icon("x")).Style(s.FontSize(11), s.TextColor(k.Muted))
	})
}

// fileChip names an attached file with its icon.
func fileChip(file chat.File) {
	k := design.Tokens()
	ui.Row().Style(s.Gap(6), s.Padding(4, 8), s.Radius(6), s.Background(k.Interactive), s.BorderWidth(1), s.BorderColor(k.EdgeSubtle), s.Align(s.Center), s.MaxWidth(220)).Children(func() {
		ui.Icon(design.Icon("file")).Style(s.FontSize(12), s.TextColor(k.Muted))
		ui.Text(file.Name).Style(s.FontSize(12), s.TextColor(k.Strong), s.MaxLines(1))
	})
}

// messageFiles draws the files of a user message, right-aligned above its text as its pictures are.
func messageFiles(files []chat.File) {
	ui.Row().Style(s.Gap(6)).Children(func() {
		ui.Spacer()
		ui.Row().Style(s.Gap(6), s.Wrap(true), s.MaxWidth(440)).Children(func() {
			for _, file := range files {
				fileChip(file)
			}
		})
	})
}

// imageLabel names a picture for the controls that act on it: its file name, or its place in the row.
func imageLabel(image chat.Image, index int) string {
	if image.Name != "" {
		return image.Name
	}
	return "image " + strconv.Itoa(index+1)
}
