package aicommands

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/commands"
	"github.com/pablopunk/nvm/native/internal/design"
)

// statusMark is what decides the indicator's badge and waveform: a new tone or activity makes them anew, so a new
// activity's loop starts at its own visual origin and a finished one stops.
type statusMark struct {
	tone     commands.Tone
	activity commands.Activity
}

func markOf(st commands.Status) statusMark {
	return statusMark{tone: st.Tone, activity: st.Activity}
}

func (m statusMark) live() bool {
	return m.tone == commands.ToneLoading && m.activity != commands.ActivityNone
}

func (m statusMark) recording() bool {
	return m.activity == commands.ActivityRecording
}

func (m statusMark) color(k *design.TokenSet) s.Color {
	switch m.tone {
	case commands.ToneError:
		return k.Danger
	case commands.ToneSuccess:
		return k.Success
	}
	return k.Accent
}

func (m statusMark) icon() *ui.SVG {
	switch {
	case m.tone == commands.ToneError:
		return design.Icon("circle-alert")
	case m.tone == commands.ToneSuccess:
		return design.Icon("check")
	case m.live() && !m.recording():
		return design.StatusGlyph("progress")
	case m.recording():
		return design.Icon("mic")
	}
	return design.Icon("sparkles")
}

// indicatorBadge draws the status glyph in its tinted disc; a live recording pulses it and other live work turns it,
// unless the desktop asks for less motion.
func indicatorBadge(m statusMark) {
	c := ui.Current()
	tone := m.color(design.Tokens())
	ui.Box().Style(s.Width(24), s.Height(24), s.Radius(12), s.Background(tone.Alpha(0.12)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		glyph := ui.Icon(m.icon()).Style(s.FontSize(15), s.TextColor(tone))
		if !m.live() {
			return
		}
		phase := design.IndicatorActivity()
		if m.recording() {
			glyph.Style(ui.LiveOpacity(func() float32 { return recordingPulseOpacity(c, phase.Get()) }))
			return
		}
		glyph.Style(ui.LivePose(func() s.Transform { return activityTurn(c, phase.Get()) }))
	})
}

func recordingPulseOpacity(c *ui.Context, phase float32) float32 {
	if reducedMotion(c) {
		return 1
	}
	return 0.78 + 0.22*2*min(phase, 1-phase)
}

func activityTurn(c *ui.Context, phase float32) s.Transform {
	if reducedMotion(c) {
		return s.Transform{}
	}
	return s.Transform{Rotate: 360 * phase}
}

func reducedMotion(c *ui.Context) bool {
	return c.Preferences().ReduceMotion
}

// recordingWaveform renders recent microphone levels around a common baseline while recording. Silence stays visible
// as a fine trace; with less motion it is a still trace.
func recordingWaveform(m statusMark, status func() commands.Status) {
	if !m.recording() {
		return
	}
	c := ui.Current()
	tone := m.color(design.Tokens())
	ui.Row().Style(s.Gap(1), s.Align(s.Center)).Children(func() {
		for i := range commands.WaveformSamples {
			height := func() float32 { return waveformBarHeight(c, status().Waveform[i]) }
			ui.Box().Style(s.Width(1), s.Height(height), s.Radius(1), s.Background(tone))
		}
	})
}

func waveformBarHeight(c *ui.Context, level float64) float32 {
	if reducedMotion(c) {
		level = 0.3
	}
	return max(float32(1), float32(min(1, max(0, level)))*20)
}
