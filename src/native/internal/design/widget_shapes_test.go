package design

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSparklineKeepsTheShapeOfCloseLargeNumbersAndBreaksAtGaps(t *testing.T) {
	box := ui.Rect{X: 0, Y: 0, W: 100, H: 40}
	points := sparkline([]float64{7046.57, 7046.58, 7046.56}, box)
	if !(points[1][1] < points[0][1] && points[0][1] < points[2][1]) {
		t.Fatalf("close large values lost their order: %v", points)
	}
	flat := sparkline([]float64{5, 5, 5}, box)
	for _, p := range flat {
		if p[1] != 20 {
			t.Fatalf("a flat series is not drawn through the middle: %v", flat)
		}
	}
	gap := sparkline([]float64{1, math.NaN(), 3, math.Inf(1)}, box)
	if !math.IsNaN(float64(gap[1][1])) || !math.IsNaN(float64(gap[3][1])) || math.IsNaN(float64(gap[2][1])) {
		t.Fatalf("non-finite values did not break the line: %v", gap)
	}
}
