package aichat

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/palette"
	"strings"
	"time"
)

// awaitingCopy sits beside the Allow button and names the key that refuses. Enter alone answers nothing.
func awaitingCopy() string {
	return "Waiting for you. " + palette.KeyLabel("⌃D") + " refuses it."
}

// activity has one stable home above the composer. Completed tool protocol entries never become conversation rows.
func (x *ExtensionChat) activity() {
	c := ui.Current()
	if x.presentation.activity < 0 {
		return
	}
	m := x.spec.Messages[x.presentation.activity]
	k := design.Tokens()
	label := "Thinking"
	if m.Tool != nil {
		label = humanToolLabel(m.Tool.Label, m.Tool.Name)
	}
	awaiting := m.Status == chat.StatusAwaiting
	box := ui.Column().Key("chat-live-activity").Style(s.Gap(4), s.Padding(4, 4, 8, 4))
	if !c.Preferences().ReduceMotion {
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
		// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
		box.Transition(ui.ElementTransition{Duration: 160 * time.Millisecond, Position: true, Enter: &ui.Motion{Y: 2}, Exit: &ui.Motion{Y: -2}})
	}
	box.Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !awaiting && !c.Preferences().ReduceMotion {
				ui.Spinner()
			} else {
				icon := "sparkles"
				if awaiting {
					icon = "shield-check"
				}
				// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(design.Icon(icon)).Style(s.FontSize(12), s.TextColor(k.Muted))
			}
			// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			text := ui.Text(label).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(k.Muted), s.SingleLine(true))
			if !c.Preferences().ReduceMotion {
				text.ContentTransition(ui.ContentTransition{Animation: &ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}})
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if awaiting {
			if m.Tool.Outcome != "" {
				// TODO(mygo 1.0): .TextColor(k.Strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(m.Tool.Outcome).Style(s.FontSize(12), s.TextColor(k.Strong), s.MaxLines(3))
			}
			if m.Tool.Input != "" {
				request, cut := compactRequest(m.Tool.Input)
				// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				shown := ui.Text(request).Style(s.FontSize(11), s.TextColor(k.Muted))
				if cut {
					// TODO(mygo 1.0): .MaxLines is an attribute now: put s.MaxLines(…) in the element's Style, given a signal or a function of the state
					shown.MaxLines(2)
				}
				if cut {
					// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(fullRequestHint(x.requestNeedsReading())).Style(s.FontSize(11), s.TextColor(k.Muted))
				}
			}
			answers := ui.Row().Key("question-answers").Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				x.allowButton()
				// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(awaitingCopy()).Style(s.FontSize(11), s.TextColor(k.Muted))
			})
			x.answersHadKeyboard = answers.FocusWithin()
		}
	})
}

var toolActivityLabels = map[string]string{
	"web_search": "Searching the web", "code_search": "Searching code", "fetch_content": "Reading a page",
	"get_search_content": "Reading a search result", "read_extension_api": "Reading the extension API",
	"list_capabilities": "Listing capabilities", "list_shortcuts": "Listing shortcuts", "read_app_logs": "Reading app logs",
	"list_extensions": "Listing extensions", "read_extension": "Reading an extension", "read_current_extension": "Reading the current extension",
	"write_extension": "Writing the extension", "read_preview_run": "Checking the preview run", "remove_extension": "Removing the extension",
	"validate_extension": "Validating the extension", "install_extension": "Installing the extension",
	"read_file": "Reading a file", "search_files": "Searching files", "list_folder": "Listing files", "list_apps": "Finding apps",
	"read_clipboard": "Reading the clipboard", "open_url": "Opening a link", "open_app": "Opening an app",
	"copy_text": "Copying text", "run_program": "Running a program",
	"describe_capabilities": "Reading what Nevermind can do", "read_selection": "Reading the selected text",
	"read_screen": "Reading the text on screen",
}

func humanToolLabel(label, name string) string {
	if label != "" && label != name && !strings.Contains(label, "_") {
		return label
	}
	if activity, ok := toolActivityLabels[name]; ok {
		return activity
	}
	if name == "" {
		name = label
	}
	name = strings.TrimSpace(strings.ReplaceAll(name, "_", " "))
	if name == "" {
		return "Working"
	}
	return "Using " + name
}
