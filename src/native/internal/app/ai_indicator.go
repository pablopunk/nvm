package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/commands"
	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/palette/aicommands"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// The AI command indicator is a panel at the bottom of the display the cursor is on, like the dictation indicator. It
// never takes the keyboard, so the app the selection is in keeps focus.
const (
	aiPanelBottomGap = 96
)

// aiIndicator is the panel the AI commands show their status in. It is created on first use and runs on the UI thread.
type aiIndicator struct {
	app                *App
	window             *mygo.Window
	status             commands.Status
	width              int
	height             int
	recordingOperation string
	shown              *ui.Signal[commands.Status]
	entry              *ui.Signal[uint64]
}

// aiPanelFor returns the app's AI indicator, created on first use.
func (p *App) aiPanelFor() *aiIndicator {
	if p.aiPanel == nil {
		p.aiPanel = &aiIndicator{app: p}
	}
	return p.aiPanel
}

// show sets the panel to status, sizes it to fit and shows it without taking focus.
func (i *aiIndicator) show(status commands.Status) {
	w := i.windowFor()
	entering := !w.IsVisible()
	w.Update(func() {
		if entering {
			i.entry.Set(i.entry.Peek() + 1)
		}
		i.recordingOperation = ""
		i.status = status
		i.publishStatus()
	})
	if width, height := aicommands.Width(status), aicommands.Height(status); width != i.width || height != i.height {
		i.width, i.height = width, height
		x, y := aiPanelOrigin(i.app.cursorWorkArea(), width, height)
		w.SetSize(width, height)
		w.SetPosition(x, y)
	}
	if !w.IsVisible() {
		w.ShowInactive()
	}
}

// appendLevel advances the recording trace without showing or resizing the panel.
func (i *aiIndicator) appendLevel(take func() (float64, string, bool)) {
	if i.window == nil {
		take()
		return
	}
	i.window.Update(func() {
		level, operation, current := take()
		if !current || !i.window.IsVisible() || i.status.Activity != commands.ActivityRecording {
			return
		}
		i.appendRecordingSample(operation, level)
		i.publishStatus()
	})
}

// publishStatus hands the panel's view the status the model holds now; it runs on the UI thread.
func (i *aiIndicator) publishStatus() {
	if i.shown != nil {
		i.shown.Set(i.status)
	}
}

// hide closes the panel when it is open.
func (i *aiIndicator) hide() {
	if i.window != nil {
		i.window.Hide()
	}
}

// windowFor returns the panel's window, creating it on first use.
func (i *aiIndicator) windowFor() *mygo.Window {
	if i.window != nil {
		return i.window
	}
	i.shown = ui.NewSignal(i.status)
	i.entry = ui.NewSignal[uint64](0)
	i.height = aicommands.BaseHeight
	i.width = aicommands.BaseWidth
	x, y := aiPanelOrigin(i.app.cursorWorkArea(), i.width, i.height)
	i.window = mygo.NewWindow(mygo.WindowOptions{
		Title:             "AI Command",
		Width:             i.width,
		Height:            i.height,
		X:                 x,
		Y:                 y,
		Hidden:            true,
		Frameless:         true,
		Transparent:       true,
		CornerRadius:      design.IndicatorRadius,
		AlwaysOnTop:       true,
		SkipTaskbar:       true,
		Panel:             true,
		DisableResize:     true,
		DisableMove:       true,
		DisableMinimize:   true,
		DisableMaximize:   true,
		DisableFullScreen: true,
		Content: ui.View(func() {
			ui.DynamicOn(i.entry.Get, func(entry uint64) {
				design.IndicatorEntrance(entry, func() { aicommands.Indicator(i.shown.Get) })
			})
		}),
	})
	applyIndicatorAppearance(i.window)
	i.window.OnClosed(func() { i.window = nil })
	return i.window
}

// aiPanelOrigin places a panel of height at the bottom centre of area.
func aiPanelOrigin(area platform.Rect, width, height int) (int, int) {
	return area.X + (area.Width-width)/2, area.Y + area.Height - height - aiPanelBottomGap
}
