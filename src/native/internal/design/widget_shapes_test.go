package design

import (
	"image"
	"math"
	"strings"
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

// TestListTitleStaysReadableBesideTheWidestBadge is the layout the live PR widget broke: a long title beside a badge
// at its limit. The badge column is capped, so the title keeps most of the line and the badge shows whole.
func TestListTitleStaysReadableBesideTheWidestBadge(t *testing.T) {
	long := "Make the extension builder render every widget it writes and report what was cut"
	card := WidgetCardData{Kind: WidgetList, Header: "Open pull requests", Count: "12", Page: 1, Pages: 4, Items: []WidgetCardItem{
		{Title: long, Badge: "#1234567", Tone: "green"},
		{Title: "Short", Badge: "10:00"},
	}}
	fits := FitWidgetStrip([]WidgetCardData{card, card, card})
	var title *WidgetTextFit
	for i := range fits {
		switch fits[i].Slot {
		case "item 1 title":
			if fits[i].Card == 0 {
				title = &fits[i]
			}
		case "header", "item 1 badge", "item 2 title", "item 2 badge":
			if fits[i].Shown != fits[i].Total {
				t.Errorf("%s of card %d is cut to %d of %d characters", fits[i].Slot, fits[i].Card, fits[i].Shown, fits[i].Total)
			}
		}
	}
	if title == nil {
		t.Fatalf("a %d-character title fits a third of the strip: %+v", len(long), fits)
	}
	if title.Shown < 16 || title.Total != len(long) {
		t.Fatalf("the title shows %d of %d characters beside the widest badge; want at least 16", title.Shown, title.Total)
	}
}

// TestRingFillsNothingAtZeroAndTheWholeTurnAtOne renders a ring empty, half and full and compares the track at three
// and nine o'clock: a half ring fills the right side only, a full one both, an empty one neither.
func TestRingFillsNothingAtZeroAndTheWholeTurnAtOne(t *testing.T) {
	const side = 40
	k := TokensFor(false)
	ring := func(fraction float32) image.Image {
		tt := ui.NewTester(func() { widgetRing(side, fraction, k.Tones["red"], k) }, side, side)
		tt.Frame()
		return tt.Image()
	}
	empty, half, full := ring(0), ring(0.5), ring(1)
	right, left := image.Pt(side-widgetRingStroke/2, side/2), image.Pt(widgetRingStroke/2, side/2)
	same := func(a, b image.Image, at image.Point) bool { return a.At(at.X, at.Y) == b.At(at.X, at.Y) }
	if same(empty, full, right) || same(empty, full, left) {
		t.Fatal("a full ring draws the same track as an empty one")
	}
	if !same(half, full, right) || !same(half, empty, left) {
		t.Fatal("a half ring does not fill the right side only")
	}
}

func TestRepeatedWidgetTextIsMeasuredInItsOwnSlot(t *testing.T) {
	text := strings.Repeat("Long text ", 12)
	wide := WidgetCardData{Kind: WidgetList, Header: "List", Items: []WidgetCardItem{{Title: text}}}
	narrow := wide
	narrow.Items = []WidgetCardItem{{Title: text, Badge: "12345678"}}
	var shown [2]int
	for _, fit := range FitWidgetStrip([]WidgetCardData{narrow, wide}) {
		if fit.Slot == "item 1 title" {
			shown[fit.Card] = fit.Shown
		}
	}
	if shown[0] == 0 || shown[0] >= shown[1] {
		t.Fatalf("the same title shows %d characters with a badge and %d without", shown[0], shown[1])
	}
}

func TestHoldingTheModifierKeepsAnItemTitleTheWidthTheBuilderMeasured(t *testing.T) {
	title := strings.Repeat("Review the widget card layout ", 3)
	measured := WidgetCardData{Kind: WidgetList, Header: "Pulls", Items: []WidgetCardItem{{Title: title}}}
	numbered := measured
	numbered.Focused, numbered.ShowNumbers = true, true
	numbered.Items = []WidgetCardItem{{Title: title, OnClick: func() {}}}
	shown := func(card WidgetCardData) float32 {
		for _, fit := range FitWidgetStrip([]WidgetCardData{card, card, card}) {
			if fit.Card == 0 && fit.Slot == "item 1 title" {
				return fit.width
			}
		}
		t.Fatal("item 1 title was not measured")
		return 0
	}
	if got, want := shown(numbered), shown(measured); got != want {
		t.Fatalf("the title is %v wide with ⌘ held and %v as the builder measures it", got, want)
	}
}
