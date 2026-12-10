package design

import (
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestLoadingPlaceholdersNeverScheduleFrames(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		tester := ui.NewTesterWith(func() { LoadingRow(); LoadingCell(false); LoadingCell(true) }, 720, 470, ui.TesterOptions{ReduceMotion: reduced})
		tester.Frame()
		if tester.FrameRequested() {
			t.Fatal("static placeholders requested animation frames")
		}
	}
}
