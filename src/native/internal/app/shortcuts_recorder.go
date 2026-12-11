package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
	"github.com/pablopunk/nvm/native/internal/shortcuts"
)

// shortcutRecorder holds the shortcut the last key press made for entry, until Enter saves it. A hyper recorder takes
// modifiers alone, as 1.x does for the Hyper key; keyed is set once a key joins them, and then held modifiers stop
// changing the recording. version is bumped after every change, so the stage shows the recording.
type shortcutRecorder struct {
	entry       shortcuts.Entry
	accelerator string
	labels      shortcuts.Labeler
	hyper       bool
	keyed       bool
	held        shortcuts.Modifiers
	version     *ui.Signal[uint64]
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
	var shown search.Host
	return &palette.View{
		Title:     "Record Shortcut",
		HideInput: true,
		Primary:   recorderSaveHint,
		FooterPrimary: func() {
			if shown != nil {
				p.saveRecorded(shown, recorder)
			}
		},
		Body: func(h search.Host) {
			shown = h
			recorder.draw()
		},
		OnKey: func(h search.Host, k ui.KeyEvent) bool { return p.recorderKeys(h, recorder, k) },
		OnLeave: func() {
			if manager.Suspended() {
				manager.Resume()
			}
		},
	}
}

// recorderSaveHint is the footer's Save, which Enter runs, as the prompt composer's footer names its Enter.
func recorderSaveHint() *design.KeyHint {
	return &design.KeyHint{Title: "Save", Key: palette.KeyLabel("↵")}
}

// recorderKeys takes the keys while the recorder is on top: Escape goes back, Enter saves what was recorded, and any
// other key press is recorded with the modifiers held. Enter and Escape with modifiers go on to the palette.
func (p *App) recorderKeys(h search.Host, recorder *shortcutRecorder, k ui.KeyEvent) bool {
	switch {
	case k.Mods == 0 && k.Key == ui.KeyEscape:
		h.Pop()
	case k.Mods == 0 && k.Key == ui.KeyEnter:
		p.saveRecorded(h, recorder)
	case k.Key == ui.KeyEscape || k.Key == ui.KeyEnter:
		return false
	default:
		recorder.record(k)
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

// draw centres the page's stage in the body: the recorded keys, or the prompt for them. The page hides the search
// field, so the palette's root keeps the keyboard and hands every key to recorderKeys. The Hyper recorder also follows
// the modifiers held, which reach the window as modifier changes, not as key presses.
func (r *shortcutRecorder) draw() {
	r.version = ui.NewSignal[uint64](0)
	if r.hyper {
		r.followHeldModifiers()
	}
	ui.Column().Style(s.Grow(1), s.Padding(24), s.Gap(18), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Dynamic(func() {
			r.version.Get()
			r.stage()
		})
	})
}

// followHeldModifiers records each modifier pressed while the Hyper recorder is open.
func (r *shortcutRecorder) followHeldModifiers() {
	c := ui.Current()
	ui.Watch(func() shortcuts.Modifiers { return recordedModifiers(c.Modifiers()) }, func(mods, _ shortcuts.Modifiers) {
		r.holdModifiers(mods)
		r.changed()
	})
}

// record keeps the shortcut a key press makes with the modifiers held. A modifier pressed alone has no key name; the
// key in its place on the keyboard stands in for a key the layout does not name.
func (r *shortcutRecorder) record(k ui.KeyEvent) {
	key := k.Key
	if key == ui.KeyUnknown {
		key = k.Physical
	}
	if accelerator := shortcuts.Capture(recordedModifiers(k.Mods), palette.KeyName(key)); accelerator != "" {
		r.accelerator, r.keyed = accelerator, true
		r.changed()
	}
}

// changed shows the recording as it is now.
func (r *shortcutRecorder) changed() {
	if r.version != nil {
		r.version.Set(r.version.Peek() + 1)
	}
}

// holdModifiers records the modifiers held as the hyper key: each one pressed joins the recording.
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
