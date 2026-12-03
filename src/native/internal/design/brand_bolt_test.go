package design

import (
	"bytes"
	"testing"
)

func TestBrandBoltSwitchesToTheSmallBoltBelowItsSmallestSize(t *testing.T) {
	if BrandBolt(13) == BrandBolt(21) || BrandBolt(16) != BrandBolt(21) {
		t.Fatal("the bolt below 16 is the small one, and 16 and up share the full one")
	}
}

func TestFullBrandBoltHasThirtyEightDots(t *testing.T) {
	if got := bytes.Count(dotBoltSource, []byte("M")); got != 38 {
		t.Fatalf("dots = %d, want 38", got)
	}
}
