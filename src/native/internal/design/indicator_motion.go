package design

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// indicatorEntry is how long a shown indicator takes to fade in and rise into place, and how far it rises.
const (
	indicatorEntry     = 180 * time.Millisecond
	indicatorEntryRise = 4
)

// IndicatorEntrance plays once as it is made, when sequence is not zero: the panel fades in and rises into place. The
// caller makes it again, in a ui.DynamicOn keyed by sequence, each time a hidden indicator is shown; status updates
// keep the sequence, so they never restart the entry. Under reduced motion the panel shows at once.
func IndicatorEntrance(sequence uint64, body func()) {
	panel := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill))
	if sequence != 0 {
		panel.Style(ui.LiveOpacity(indicatorEntryFade()), ui.LivePose(ui.AnimatedPose{Y: indicatorEntryRiseOffset()}))
	}
	panel.Children(body)
}

func indicatorEntryFade() *ui.Animated {
	return ui.Keyframes([]ui.Keyframe{
		{Value: 0},
		{At: indicatorEntry, Value: 1, Ease: ui.EaseOut},
	})
}

func indicatorEntryRiseOffset() *ui.Animated {
	return ui.Keyframes([]ui.Keyframe{
		{Value: indicatorEntryRise},
		{At: indicatorEntry, Value: 0, Ease: ui.EaseOut},
	})
}

// IndicatorContentTransition crossfades status copy without moving the panel or its neighbours.
func IndicatorContentTransition() ui.ContentTransition {
	return ui.ContentTransition{Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}}
}

// indicatorActivityPeriod is how long one loop of a live activity's phase takes.
const indicatorActivityPeriod = 1600 * time.Millisecond

// IndicatorActivity returns the looping phase of a live activity indicator, from 0 to 1, for as long as the component
// making it lasts: make it in the part of the view that shows while the activity runs, and the caller re-makes that
// part for another activity, which starts at its own visual origin. It rests while the desktop asks for less motion.
func IndicatorActivity() *ui.Animated {
	return ui.Loop(indicatorActivityPeriod, ui.Linear)
}
