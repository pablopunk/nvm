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
	button := ui.ButtonBase().Style(s.Padding(5), s.Radius(design.ControlRadius)).Label(attachLabel).KeepFocus()
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if button.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(k.Interactive)
	}
	button.Children(func() {
		// TODO(mygo 1.0): .TextColor(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(design.Icon("plus")).Style(s.FontSize(14), s.TextColor(k.Secondary))
	})
	button.OnClick(func() {
		pick()
	})
}

// attachmentsRow is the row of what the next message carries: picture thumbnails, then file chips, each with a control
// that removes it by its index in that order.
func attachmentsRow(attached chat.Attachments, removeAt func(index int)) {
	removed := -1
	ui.Row().Style(s.Gap(8), s.Wrap(true), s.Padding(8, 8, 0, 8), s.Align(s.Center)).Children(func() {
		for index, image := range attached.Images {
			ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
				width, height := fittedPicture(image, attachmentSize, attachmentSize)
				picture(image, width, height)
				if removeButton(imageLabel(image, index)) {
					removed = index
				}
			})
		}
		for index, file := range attached.Files {
			ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
				fileChip(file)
				if removeButton(file.Name) {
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
func removeButton(name string) bool {
	k := design.Tokens()
	remove := ui.ButtonBase().Style(s.Padding(3), s.Radius(10)).Label("Remove " + name)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if remove.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		remove.Background(k.Interactive)
	}
	remove.Children(func() {
		// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(design.Icon("x")).Style(s.FontSize(11), s.TextColor(k.Muted))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return remove.Clicked()
}

// fileChip names an attached file with its icon.
func fileChip(file chat.File) {
	k := design.Tokens()
	// TODO(mygo 1.0): .Background(k.Interactive) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(k.EdgeSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Gap(6), s.Padding(4, 8), s.Radius(6), s.Background(k.Interactive), s.BorderWidth(1), s.BorderColor(k.EdgeSubtle), s.Align(s.Center), s.MaxWidth(220)).Children(func() {
		// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(design.Icon("file")).Style(s.FontSize(12), s.TextColor(k.Muted))
		// TODO(mygo 1.0): .TextColor(k.Strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
