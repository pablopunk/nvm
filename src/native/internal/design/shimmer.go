package design

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The shimmer is a soft band of light that crosses a line of text now and then, the mark of work in progress that the
// AI tools of the day share. Its numbers follow Codex's open source status line: a raised-cosine band a quarter of
// the text wide, sweeping in about a second and a half and then resting.
const (
	shimmerSweep     = 1400 * time.Millisecond
	shimmerRest      = 1600 * time.Millisecond
	shimmerBandShare = 0.28
	shimmerBandMin   = 3
	shimmerLevels    = 16
)

// breathPeriod is how long the bolt takes to breathe in and out once.
const breathPeriod = 2400 * time.Millisecond

// breathFloor is how faint the bolt gets between breaths.
const breathFloor = 0.35

// ShimmerText is text, followed live, in base color, that a soft band of lit color crosses now and then, as a status of
// work in progress shows. The caller styles the line, its size, weight and lines. Where the desktop asks for less motion
// it is still text in base color.
func ShimmerText(text func() string, base, lit s.Color) ui.Element {
	c := ui.Current()
	phase := ui.Loop(shimmerSweep+shimmerRest, ui.Linear)
	return ui.RichText(func() {
		ui.Spans(func() []ui.Span {
			if c.Preferences().ReduceMotion {
				return []ui.Span{{Text: text(), Style: s.TextColor(base)}}
			}
			return shimmerSpans([]rune(text()), base, lit, float64(phase.Get()))
		})
	})
}

// shimmerSpans cuts runes into runs of one brightness each, lit by the band where phase puts it.
func shimmerSpans(runes []rune, base, lit s.Color, phase float64) []ui.Span {
	var spans []ui.Span
	start, level := 0, -1
	for i := range runes {
		l := shimmerLevel(i, len(runes), phase)
		if l != level && i > start {
			spans = append(spans, shimmerRun(runes[start:i], base, lit, level))
			start = i
		}
		level = l
	}
	if start < len(runes) {
		spans = append(spans, shimmerRun(runes[start:], base, lit, level))
	}
	return spans
}

// shimmerRun is runes lit to level, out of shimmerLevels, from base to lit.
func shimmerRun(runes []rune, base, lit s.Color, level int) ui.Span {
	return ui.Span{Text: string(runes), Style: s.TextColor(base.Mix(lit, float32(level)/shimmerLevels))}
}

// shimmerLevel is how lit rune i of n is at phase, from 0 to shimmerLevels: the band sweeps from before the text to
// past it during the sweep, then the text rests unlit.
func shimmerLevel(i, n int, phase float64) int {
	sweepShare := float64(shimmerSweep) / float64(shimmerSweep+shimmerRest)
	t := phase / sweepShare
	if t >= 1 {
		return 0
	}
	width := max(shimmerBandMin, shimmerBandShare*float64(n))
	center := -width + t*(float64(n)+2*width)
	d := math.Abs(float64(i) + 0.5 - center)
	if d >= width {
		return 0
	}
	lit := 0.5 * (1 + math.Cos(math.Pi*d/width))
	return int(math.Round(lit * shimmerLevels))
}

// BreathingBolt is the Nevermind bolt at size in color, breathing slowly while the app works for the user. Where the
// desktop asks for less motion it holds still.
func BreathingBolt(size float64, color s.Color) ui.Element {
	c := ui.Current()
	breath := ui.Loop(breathPeriod, ui.Linear)
	return ui.Icon(BrandBolt(size)).Style(s.FontSize(size), s.TextColor(color), ui.LiveOpacity(func() float32 {
		if c.Preferences().ReduceMotion {
			return 1
		}
		return breathOpacity(breath.Get())
	}))
}

// breathOpacity is the bolt's opacity at phase of a breath: full at its start and end, faintest halfway, eased.
func breathOpacity(phase float32) float32 {
	swing := 0.5 + 0.5*math.Cos(2*math.Pi*float64(phase))
	return breathFloor + (1-breathFloor)*float32(swing)
}
