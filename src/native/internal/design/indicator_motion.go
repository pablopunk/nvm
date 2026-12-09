package design

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type indicatorEntryKey struct{ sequence uint64 }

// IndicatorEntrance plays once when a hidden indicator is shown. Status updates retain the same sequence, so they
// never restart entry. MyGo owns frame scheduling and completes keyframes immediately when reduced motion is enabled.
func IndicatorEntrance(sequence uint64, body func()) {
	c := ui.Current()
	panel := ui.Column().Key(indicatorEntryKey{sequence}).Style(s.Width(s.Fill), s.Height(s.Fill))
	if sequence != 0 {
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.Keyframes(frames, options…), made once; play again with its Play (see docs/ui/migration.md#animation)
		progress := panel.Keyframes("entry", []ui.Keyframe{
			{Value: 0},
			{At: 180 * time.Millisecond, Value: 1, Ease: ui.EaseOut},
		})
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		panel.Style(ui.LiveOpacity(progress))
		if !c.Preferences().ReduceMotion {
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			panel.Translate(0, 4*(1-progress))
		}
	}
	panel.Children(body)
}

// IndicatorContentTransition crossfades status copy without moving the panel or its neighbours.
func IndicatorContentTransition() ui.ContentTransition {
	return ui.ContentTransition{Animation: &ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}}
}

// IndicatorActivity returns a looping phase only while a live activity indicator is built.
// Rebuilding with another activity key starts the new phase at its own visual origin.
func IndicatorActivity(activity string, reducedMotion bool) float32 {
	if reducedMotion || activity == "" {
		return 0
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.Keyframes(frames, options…), made once; play again with its Play (see docs/ui/migration.md#animation)
	return ui.Box().Key(activity).Style(s.Position(s.Absolute), s.Width(0), s.Height(0)).Keyframes("ambient-activity", []ui.Keyframe{
		{Value: 0},
		{At: 1600 * time.Millisecond, Value: 1, Ease: ui.Linear},
	}, ui.KeyframeOptions{Repeat: ui.RepeatForever})
}
