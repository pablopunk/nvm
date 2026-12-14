package design

import "testing"

// TestShimmerBandSweepsThenRests lights the middle of the text halfway through the sweep, and nothing while it rests.
func TestShimmerBandSweepsThenRests(t *testing.T) {
	const n = 20
	sweepShare := float64(shimmerSweep) / float64(shimmerSweep+shimmerRest)
	middle := shimmerLevel(n/2, n, sweepShare/2)
	if middle < shimmerLevels-1 {
		t.Fatalf("the middle is lit %d of %d halfway through the sweep; want fully", middle, shimmerLevels)
	}
	if edge := shimmerLevel(0, n, sweepShare/2); edge != 0 {
		t.Fatalf("the first rune is lit %d halfway through the sweep; want unlit", edge)
	}
	for i := range n {
		if l := shimmerLevel(i, n, sweepShare+0.01); l != 0 {
			t.Fatalf("rune %d is lit %d while the shimmer rests", i, l)
		}
	}
}

// TestBreathIsFullAtItsEndsAndFaintestHalfway keeps the bolt whole when a breath starts and ends.
func TestBreathIsFullAtItsEndsAndFaintestHalfway(t *testing.T) {
	if breathOpacity(0) != 1 || breathOpacity(0.5) != breathFloor {
		t.Fatalf("breath = %v at start, %v halfway; want 1 and %v", breathOpacity(0), breathOpacity(0.5), breathFloor)
	}
}
