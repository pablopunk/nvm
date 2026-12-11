package design

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// widgetRingSize is the side of a ring stat's ring, and widgetRingStroke the width of its track.
const (
	widgetRingSize   = 34
	widgetRingStroke = 4
	// widgetChartStroke is the width of a sparkline.
	widgetChartStroke = 1.5
)

// WidgetCardRing is one stat of a ring card: Value over Label beside a ring filled to Fraction, from 0 to 1, tinted
// with Tone or, without one, the card's tone.
type WidgetCardRing struct {
	Value, Label, Tone string
	Fraction           float32
}

// widgetRings is the ring card: one or two stats side by side, each a ring and its value over its label.
func widgetRings(d WidgetCardData, k *TokenSet) {
	ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(10), s.Align(s.Center)).Children(func() {
		for _, ring := range d.Rings {
			tone := ring.Tone
			if tone == "" {
				tone = d.Tone
			}
			tint := widgetTint(tone, k)
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Align(s.Center)).Children(func() {
				widgetRing(ring.Fraction, tint, k)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(ring.Value).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(k.Strong), s.SingleLine(true), s.MinWidth(0))
					if ring.Label != "" {
						ui.Text(ring.Label).Style(s.FontSize(11), s.TextColor(k.Secondary), s.SingleLine(true), s.MinWidth(0))
					}
				})
			})
		}
	})
}

// widgetRing draws a track and, from twelve o'clock clockwise, the arc of its fraction.
func widgetRing(fraction float32, tint s.Color, k *TokenSet) {
	fraction = min(max(fraction, 0), 1)
	ui.Box().Style(s.Width(widgetRingSize), s.Height(widgetRingSize), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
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

// widgetChart is the chart card: the caption, the value and its change on the left, the sparkline on the right.
func widgetChart(d WidgetCardData, k *TokenSet) {
	tint := widgetTint(d.Tone, k)
	ui.Column().Style(s.MinWidth(0), s.Gap(2), s.Justify(s.Center), s.MaxWidth(140)).Children(func() {
		if d.Header != "" {
			ui.Text(d.Header).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(k.Muted), s.SingleLine(true), s.MinWidth(0))
		}
		ui.Text(d.Title).Style(s.FontSize(17), s.FontWeight(600), s.TextColor(k.Strong), s.SingleLine(true), s.MinWidth(0))
		if d.Detail != "" {
			ui.Text(d.Detail).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(tint), s.SingleLine(true), s.MinWidth(0))
		}
	})
	chart := d.Chart
	ui.Box().Style(s.Grow(1), s.MinWidth(24), s.Height(WidgetCardHeight-2*cardPadY-8)).Draw(func(p *ui.Painter, r ui.Rect) {
		p.StrokePolyline(sparkline(chart, r), widgetChartStroke, tint)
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
