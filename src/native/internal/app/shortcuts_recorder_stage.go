package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/shortcuts"
)

// stage draws what the recorder shows: the recorded keys, the modifiers held so far, or the prompt for a shortcut.
func (r *shortcutRecorder) stage() {
	if r.accelerator != "" {
		keyRow(r.labels.Keycaps(r.accelerator))
		stageCaption("Save shortcut for “" + r.entry.Title + "”")
		return
	}
	if held := r.heldModifierNames(); len(held) > 0 {
		keyRow(heldKeyLabels(r.labels, held))
		stageCaption("Press a key with them")
		return
	}
	shortcutPrompt()
}

// heldModifierNames are the modifiers the stage spells out. Only the Hyper recorder does, as 1.x does: any other recorder
// records a key press, so a modifier held before it opened keeps its prompt.
func (r *shortcutRecorder) heldModifierNames() []string {
	c := ui.Current()
	if !r.hyper {
		return nil
	}
	return shortcuts.ModifierNames(recordedModifiers(c.Modifiers()))
}

// keyRow lays the large keys of a stage out in one centred row.
func keyRow(labels []string) {
	ui.Row().Style(s.Gap(14), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		for _, label := range labels {
			design.KeycapLarge(label)
		}
	})
}

// heldKeyLabels spells each held modifier as its key label, in the order the names came.
func heldKeyLabels(labeler shortcuts.Labeler, names []string) []string {
	labels := make([]string, len(names))
	for i, name := range names {
		labels[i] = labeler.Label(name)
	}
	return labels
}

// stageCaption is the line under the keys of a stage.
func stageCaption(text string) {
	// TODO(mygo 1.0): .TextColor(design.Tokens().Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(text).Style(s.FontSize(13), s.TextColor(design.Tokens().Muted))
}

// shortcutPrompt asks for a shortcut while none is held or recorded.
func shortcutPrompt() {
	k := design.Tokens()
	ui.Column().Style(s.Gap(4), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(k.Strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("Press a keyboard shortcut").Style(s.FontSize(15), s.FontWeight(600), s.TextColor(k.Strong))
		// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("Use at least one modifier, then press Enter").Style(s.FontSize(12), s.TextColor(k.Muted))
	})
}
