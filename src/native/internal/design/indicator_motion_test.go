package design

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// shownIndicator is an indicator the way the app shows it: made again for each sequence, its status a signal of its own.
func shownIndicator(sequence *ui.Signal[uint64], status *ui.Signal[string]) func() {
	return func() {
		ui.DynamicOn(sequence.Get, func(seq uint64) {
			IndicatorEntrance(seq, func() { ui.Text(status) })
		})
	}
}

func TestIndicatorEntrySettlesAndStatusUpdatesDoNotReplayIt(t *testing.T) {
	sequence := ui.NewSignal(uint64(1))
	status := ui.NewSignal("Listening")
	tester := ui.NewTester(shownIndicator(sequence, status), 320, 64)
	tester.Frame()
	if !tester.FrameRequested() {
		t.Fatal("newly shown indicator did not animate")
	}
	tester.Advance(250 * time.Millisecond)
	if tester.FrameRequested() {
		t.Fatal("settled indicator kept requesting frames")
	}
	status.Set("Transcribing")
	tester.Frame()
	if tester.FrameRequested() {
		t.Fatal("status update replayed the entry animation")
	}
	sequence.Set(2)
	tester.Frame()
	if !tester.FrameRequested() {
		t.Fatal("showing the hidden indicator again did not animate")
	}
	tester.Advance(250 * time.Millisecond)
	if tester.FrameRequested() {
		t.Fatal("reopened indicator kept requesting frames after settling")
	}
}

func TestIndicatorEntryRespectsReducedMotion(t *testing.T) {
	tester := ui.NewTesterWith(func() {
		IndicatorEntrance(1, func() { ui.Text("Listening") })
	}, 320, 64, ui.TesterOptions{ReduceMotion: true})
	tester.Frame()
	if tester.FrameRequested() {
		t.Fatal("reduced-motion indicator kept animating")
	}
}

func TestIndicatorActivityLoopsWhileMountedAndStopsWhenIdle(t *testing.T) {
	active := ui.NewSignal(true)
	tester := ui.NewTester(func() {
		ui.Show(active, pulsingBox)
	}, 40, 40)
	tester.Frame()
	if !tester.FrameRequested() {
		t.Fatal("active phase did not request another frame")
	}
	tester.Advance(2100 * time.Millisecond)
	if !tester.FrameRequested() {
		t.Fatal("active phase stopped requesting frames after two seconds")
	}
	active.Set(false)
	tester.Frame()
	if tester.FrameRequested() {
		t.Fatal("idle phase kept requesting frames after unmount")
	}
}

func TestIndicatorActivityRespectsReducedMotion(t *testing.T) {
	tester := ui.NewTesterWith(pulsingBox, 40, 40, ui.TesterOptions{ReduceMotion: true})
	tester.Frame()
	if tester.FrameRequested() {
		t.Fatal("reduced-motion activity kept requesting frames")
	}
}

// pulsingBox fades a box by the activity phase, as the indicator's glyph pulses with it.
func pulsingBox() {
	ui.Box().Style(ui.LiveOpacity(IndicatorActivity()))
}
