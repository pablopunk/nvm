package design

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// widgetRingSize is the side of a gauge's lone ring and widgetPairRingSize of each of two, so two values keep room
// beside their rings; widgetRingStroke is the width of a ring's track.
const (
	widgetRingSize     = 40
	widgetPairRingSize = 32
	widgetRingStroke   = 4
	// widgetChartStroke is the width of a sparkline.
	widgetChartStroke = 1.5
	// widgetTrendTextWidth caps the text column of a trend card, so the sparkline keeps the rest.
	widgetTrendTextWidth = 124
)

// WidgetCardRing is one reading of a gauge card: Value over Label beside a ring filled to Fraction, from 0 to 1,
// tinted with Tone or, without one, the card's tone.
type WidgetCardRing struct {
	Value, Label, Tone string
	Fraction           float32
}

// widgetGauge is the gauge card: one or two readings side by side, each a ring and its value over its label. One
// reading shows its value larger.
func widgetGauge(d WidgetCardData, k *TokenSet) {
	valueFont, side, gap := fontRingValue, float32(widgetPairRingSize), float32(6)
	if len(d.Rings) == 1 {
		valueFont, side, gap = fontLoneRingValue, widgetRingSize, 10
	}
	ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(10), s.Align(s.Center)).Children(func() {
		for i, ring := range d.Rings {
			tone := ring.Tone
			if tone == "" {
				tone = d.Tone
			}
			ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(gap), s.Align(s.Center)).Children(func() {
				widgetRing(side, ring.Fraction, widgetTint(tone, k), k)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
					d.line(fmt.Sprintf("ring %d value", i+1), ring.Value, valueFont, k.Strong)
					if ring.Label != "" {
						d.line(fmt.Sprintf("ring %d label", i+1), ring.Label, fontRingLabel, k.Secondary)
					}
				})
			})
		}
	})
}

// widgetRing draws a track and, from twelve o'clock clockwise, the arc of its fraction.
func widgetRing(side, fraction float32, tint s.Color, k *TokenSet) {
	fraction = min(max(fraction, 0), 1)
	ui.Box().Style(s.Width(side), s.Height(side), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		radius := min(r.W, r.H)/2 - widgetRingStroke/2
		p.StrokePath((&ui.Path{}).Circle(cx, cy, radius), widgetRingStroke, k.Fill)
		if fraction > 0 {
			p.StrokePath(arcPath(cx, cy, radius, fraction), widgetRingStroke, tint)
		}
	})
}

// arcPath is the arc of a circle from twelve o'clock clockwise over fraction of the turn, as short straight segments.
func arcPath(cx, cy, radius, fraction float32) *ui.Path {
	const segments = 64
	steps := max(1, int(math.Ceil(float64(segments*fraction))))
	path := &ui.Path{}
	for i := 0; i <= steps; i++ {
		angle := 2*math.Pi*float64(fraction)*float64(i)/float64(steps) - math.Pi/2
		x, y := cx+radius*float32(math.Cos(angle)), cy+radius*float32(math.Sin(angle))
		if i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	return path
}

// widgetTrend is the trend card: the value, its label and its change on the left, value first as on a stat card, capped so the sparkline on the
// right keeps the rest of the card.
func widgetTrend(d WidgetCardData, k *TokenSet) {
	tint := widgetTint(d.Tone, k)
	ui.Column().Style(s.MinWidth(0), s.MaxWidth(widgetTrendTextWidth), s.Gap(1), s.Justify(s.Center)).Children(func() {
		d.line("value", d.Value, fontTrendValue, k.Strong)
		d.line("label", d.Label, fontTrendLabel, k.Secondary)
		if d.Detail != "" {
			d.line("change", d.Detail, fontTrendChange, tint)
		}
	})
	points := d.Points
	ui.Box().Style(s.Grow(1), s.MinWidth(32), s.Height(widgetContentHeight-16)).Draw(func(p *ui.Painter, r ui.Rect) {
		p.StrokePolyline(sparkline(points, r), widgetChartStroke, tint)
	})
}

// sparkline places values across box, oldest at the left, scaled between their lowest and highest finite values in
// float64, so close large numbers such as an index keep their shape. A flat series draws through the middle, and a value
// that is not finite breaks the line there.
func sparkline(values []float64, box ui.Rect) [][2]float32 {
	if len(values) < 2 {
		return nil
	}
	low, high := math.Inf(1), math.Inf(-1)
	for _, v := range values {
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			low, high = math.Min(low, v), math.Max(high, v)
		}
	}
	pad := float64(widgetChartStroke)
	top, height := float64(box.Y)+pad, float64(box.H)-2*pad
	points := make([][2]float32, len(values))
	for i, v := range values {
		x := box.X + box.W*float32(i)/float32(len(values)-1)
		switch {
		case math.IsNaN(v) || math.IsInf(v, 0):
			points[i] = [2]float32{x, float32(math.NaN())}
		case high > low:
			points[i] = [2]float32{x, float32(top + height*(1-(v-low)/(high-low)))}
		default:
			points[i] = [2]float32{x, box.Y + box.H/2}
		}
	}
	return points
}
