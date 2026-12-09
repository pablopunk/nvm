package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
	"github.com/pablopunk/nvm/native/internal/shortcuts"
)

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// shortcutRecorder holds the shortcut the last key press made for entry, until Enter saves it. A hyper recorder takes
// modifiers alone, as 1.x does for the Hyper key; keyed is set once a key joins them, and then held modifiers stop
// changing the recording.
type shortcutRecorder struct {
	entry       shortcuts.Entry
	accelerator string
	focus       ui.Handle
	labels      shortcuts.Labeler
	hyper       bool
	keyed       bool
	held        shortcuts.Modifiers
}

// shortcutRecorderView records the next key press as the shortcut of entry. Enter saves it and Escape goes back.
func (p *App) shortcutRecorderView(entry shortcuts.Entry) *palette.View {
	return p.recorderView(&shortcutRecorder{entry: entry, labels: p.labeler()})
}

// recorderView is the recorder page over recorder. The bindings are released while it is open, so its keys reach it
// rather than running the actions they name.
func (p *App) recorderView(recorder *shortcutRecorder) *palette.View {
	manager := p.shortcutsManager()
	manager.Suspend()
	return &palette.View{
		Title:     "Record Shortcut",
		HideInput: true,
		Hint:      "↵ Save   esc Back",
		Body:      func(h search.Host) { recorder.draw() },
		OnKey:     func(h search.Host) bool { return p.recorderKeys(h, recorder) },
		OnLeave: func() {
			if manager.Suspended() {
				manager.Resume()
			}
		},
	}
}

// recorderKeys takes the keys the input does not: Escape goes back and Enter saves what was recorded.
func (p *App) recorderKeys(h search.Host, recorder *shortcutRecorder) bool {
	c := ui.Current()
	// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
	switch {
	case c.Shortcut(0, ui.KeyEscape):
		h.Pop()
	case c.Shortcut(0, ui.KeyEnter):
		p.saveRecorded(h, recorder)
	default:
		return false
	}
	return true
}

func (p *App) saveRecorded(h search.Host, recorder *shortcutRecorder) {
	if recorder.accelerator == "" {
		h.Toast("Press a keyboard shortcut first")
		return
	}
	if recorder.hyper {
		p.saveHyperKey(h, recorder.accelerator)
		return
	}
	manager := p.shortcutsManager()
	if recorder.entry.ActionID == shortcuts.PaletteID {
		change, err := manager.SetPalette(recorder.accelerator)
		if err != nil {
			h.Toast(paletteChangeFailureMessage(err, recorder.labels.Label(recorder.accelerator), recorder.labels.Label(manager.PaletteAccelerator())))
			return
		}
		p.refreshMenubarMenu()
		h.Pop()
		h.Toast(p.paletteChangeMessage(change))
		return
	}
	if err := manager.SetAction(recorder.entry.ActionID, recorder.accelerator); err != nil {
		h.Toast(err.Error())
		return
	}
	h.Pop()
	h.Toast("Shortcut set: " + recorder.labels.Label(recorder.accelerator))
}

// draw centres the page's stage in the body: the recorded keys, or the prompt for them. The element takes the keys
// while it is focused. The palette moves focus to its search field when a view is pushed, so the element asks for
// focus on every frame it does not have it.
func (r *shortcutRecorder) draw() {
	c := ui.Current()
	if r.hyper {
		r.holdModifiers(recordedModifiers(c.Modifiers()))
	}
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
	ui.Column().Bind(&r.focus).Focusable().HandleInput(r.handleInput).Style(s.Grow(1), s.Padding(24), s.Gap(18), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		r.stage()
	})
	// TODO(mygo 1.0): c.Focused(h) is gone: el.Focused() in a binding, or .OnFocus(fn), on the ui.Element itself
	if !c.Focused(r.focus) {
		r.focus.Focus()
	}
}

// handleInput records the key a press makes, with the modifiers held. Enter and Escape go on to the palette.
func (r *shortcutRecorder) handleInput(ev ui.InputEvent) bool {
	if ev.Kind != ui.InputKeyDown {
		return false
	}
	key := ev.Key
	if key == ui.KeyUnknown {
		key = ev.PhysicalKey
	}
	if key == ui.KeyEnter || key == ui.KeyEscape {
		return false
	}
	if accelerator := shortcuts.Capture(recordedModifiers(ev.Mods), palette.KeyName(key)); accelerator != "" {
		r.accelerator, r.keyed = accelerator, true
	}
	return true
}

// holdModifiers records the modifiers held as the hyper key: each one pressed joins the recording. Modifier presses
// reach the view as modifier changes, not as key presses, so the frame reads them.
func (r *shortcutRecorder) holdModifiers(mods shortcuts.Modifiers) {
	if r.keyed {
		return
	}
	r.held = r.held.Or(mods)
	r.accelerator = shortcuts.ModifiersAccelerator(r.held)
}

// recordedModifiers names the held modifiers the way accelerators do: Super is Command on every platform.
func recordedModifiers(mods ui.Modifiers) shortcuts.Modifiers {
	return shortcuts.Modifiers{
		Command: mods&ui.Super != 0,
		Control: mods&ui.Ctrl != 0,
		Alt:     mods&ui.Alt != 0,
		Shift:   mods&ui.Shift != 0,
	}
}
