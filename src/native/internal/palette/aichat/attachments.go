package aichat

import (
	"strconv"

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
func attachButton(c *ui.Context, pick func()) {
	k := design.Tokens(c)
	button := ui.ButtonBase(c).Padding(5).Radius(design.ControlRadius).Label(attachLabel).KeepFocus()
	if button.Hovered() {
		button.Background(k.Interactive)
	}
	button.Children(func() {
		ui.Icon(c, design.Icon("plus")).FontSize(14).TextColor(k.Secondary)
	})
	if button.Clicked() {
		pick()
	}
}

// attachmentsRow is the row of what the next message carries: picture thumbnails, then file chips, each with a control
// that removes it by its index in that order.
func attachmentsRow(c *ui.Context, attached chat.Attachments, removeAt func(index int)) {
	removed := -1
	ui.Row(c).Gap(8).Wrap().Padding(8, 8, 0, 8).AlignItems(ui.Center).Children(func() {
		for index, image := range attached.Images {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				width, height := fittedPicture(image, attachmentSize, attachmentSize)
				picture(c, image, width, height)
				if removeButton(c, imageLabel(image, index)) {
					removed = index
				}
			})
		}
		for index, file := range attached.Files {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				fileChip(c, file)
				if removeButton(c, file.Name) {
					removed = len(attached.Images) + index
				}
			})
		}
	})
	if removed >= 0 {
		removeAt(removed)
	}
}

// removeButton is the control that takes the attachment named name off the message; it reports a click.
func removeButton(c *ui.Context, name string) bool {
	k := design.Tokens(c)
	remove := ui.ButtonBase(c).Padding(3).Radius(10).Label("Remove " + name)
	if remove.Hovered() {
		remove.Background(k.Interactive)
	}
	remove.Children(func() {
		ui.Icon(c, design.Icon("x")).FontSize(11).TextColor(k.Muted)
	})
	return remove.Clicked()
}

// fileChip names an attached file with its icon.
func fileChip(c *ui.Context, file chat.File) {
	k := design.Tokens(c)
	ui.Row(c).Gap(6).Padding(4, 8).Radius(6).Background(k.Interactive).Border(1, k.EdgeSubtle).AlignItems(ui.Center).
		MaxWidth(220).Children(func() {
		ui.Icon(c, design.Icon("file")).FontSize(12).TextColor(k.Muted)
		ui.Text(c, file.Name).FontSize(12).TextColor(k.Strong).MaxLines(1)
	})
}

// messageFiles draws the files of a user message, right-aligned above its text as its pictures are.
func messageFiles(c *ui.Context, files []chat.File) {
	ui.Row(c).Gap(6).Children(func() {
		ui.Spacer(c)
		ui.Row(c).Gap(6).Wrap().MaxWidth(440).Children(func() {
			for _, file := range files {
				fileChip(c, file)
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
