package aicommands

import (
	"strings"
	"unicode"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/commands"
	"github.com/pablopunk/nvm/native/internal/design"
)

const (
	BaseWidth           = 224
	BaseHeight          = 44
	expandedWidth       = 320
	recordingWidth      = 272
	messageLineHeight   = 16
	messageChromeHeight = 44
)

// Indicator makes the current state primary; the operation remains visible as quieter context.
func Indicator(s commands.Status) {
	c := ui.Current()
	c.Root().Style(style.Background(style.Transparent))
	k := design.Tokens()
	tone, icon := k.Accent, "sparkles"
	switch {
	case s.Tone == commands.ToneError:
		tone, icon = k.Danger, "circle-alert"
	case s.Tone == commands.ToneSuccess:
		tone, icon = k.Success, "check"
	case s.Activity == commands.ActivityRecording:
		icon = "mic"
	case s.Activity == commands.ActivityTranscribing:
		icon = "sparkles"
	}
	compact := compactIndicator(s)
	active := s.Tone == commands.ToneLoading && s.Activity != commands.ActivityNone
	phase := float32(0)
	if active {
		phase = design.IndicatorActivity(string(s.Activity)+":status", c.Preferences().ReduceMotion)
	}
	pulse := 2 * min(phase, 1-phase)
	design.IndicatorPane(func() {
		ui.Row().Style(style.Grow(1), style.Padding(6, 10), style.Gap(10), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .Background(tone.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(24), style.Height(24), style.Radius(12), style.Background(tone.Alpha(0.12)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				source := design.Icon(icon)
				if active && s.Activity != commands.ActivityRecording {
					source = design.StatusGlyph("progress")
				}
				// TODO(mygo 1.0): .TextColor(tone) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				glyph := ui.Icon(source).Style(style.FontSize(15), style.TextColor(tone))
				if active && s.Activity == commands.ActivityRecording && !c.Preferences().ReduceMotion {
					// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
					glyph.Style(ui.LiveOpacity(0.78 + 0.22*pulse))
				}
				if active && s.Activity != commands.ActivityRecording && !c.Preferences().ReduceMotion {
					// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
					glyph.Rotate(360 * phase)
				}
			})
			primary, context := s.Subtitle, s.Title
			if primary == "" {
				primary, context = context, ""
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if compact {
				// TODO(mygo 1.0): .TextColor(k.Strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(primary).Style(style.Grow(1), style.FontSize(13), style.FontWeight(500), style.TextColor(k.Strong), style.SingleLine(true)).
					ContentTransition(design.IndicatorContentTransition())
				if context != "" {
					// TODO(mygo 1.0): .Background(k.EdgeStrong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(1), style.Height(12), style.Background(k.EdgeStrong))
					// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(context).Style(style.FontSize(11), style.TextColor(k.Muted), style.SingleLine(true))
				}
			} else {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					if context != "" {
						// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(context).Style(style.FontSize(11), style.TextColor(k.Muted), style.SingleLine(true))
					}
					// TODO(mygo 1.0): .TextColor(k.Strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(primary).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(k.Strong)).
						ContentTransition(design.IndicatorContentTransition())
				})
			}
			if s.Activity == commands.ActivityRecording {
				waveform(s.Waveform, tone, c.Preferences().ReduceMotion)
			}
		})
	})
}

func compactIndicator(s commands.Status) bool {
	return s.Tone != commands.ToneError && indicatorColumns(s.Title) <= 18 &&
		indicatorColumns(s.Subtitle) <= 20 && indicatorColumns(s.Title)+indicatorColumns(s.Subtitle) <= 24 &&
		!strings.ContainsAny(s.Title, "\r\n") && !strings.ContainsAny(s.Subtitle, "\r\n")
}

// Width keeps short live states compact and gives explanations room to wrap.
func Width(s commands.Status) int {
	if compactIndicator(s) {
		if s.Activity == commands.ActivityRecording {
			return recordingWidth
		}
		return BaseWidth
	}
	return expandedWidth
}

// Height reserves full message lines for explanations, including explicit breaks and wide glyphs.
func Height(s commands.Status) int {
	if compactIndicator(s) {
		return BaseHeight
	}
	lines := 0
	for _, line := range strings.Split(s.Subtitle, "\n") {
		lines += max(1, (indicatorColumns(line)+31)/32)
	}
	return max(64, messageChromeHeight+lines*messageLineHeight)
}

func indicatorColumns(text string) int {
	columns := 0
	for _, r := range text {
		columns++
		if r == 'W' || r == 'M' || unicode.Is(unicode.Han, r) || r >= 0x2e80 {
			columns++
		}
	}
	return columns
}

// waveform renders recent microphone levels around a common baseline. Silence stays visible as a fine trace.
func waveform(samples [commands.WaveformSamples]float64, tone style.Color, reduceMotion bool) {
	ui.Row().Style(style.Gap(1), style.Align(style.Center)).Children(func() {
		for _, level := range samples {
			if reduceMotion {
				level = 0.3
			}
			height := max(float32(1), float32(min(1, max(0, level)))*20)
			// TODO(mygo 1.0): .Height(height) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(1), style.Height(height), style.Radius(1), style.Background(tone))
		}
	})
}
