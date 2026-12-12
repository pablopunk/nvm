package widgetcard

import (
	"slices"
	"strings"
	"unicode"

	"github.com/pablopunk/nvm/native/internal/design"
)

func maskCard(card design.WidgetCardData) design.WidgetCardData {
	card.Value, card.Label, card.Detail = maskText(card.Value), maskText(card.Label), maskText(card.Detail)
	card.Header, card.Count, card.Empty = maskText(card.Header), maskText(card.Count), maskText(card.Empty)
	card.Title, card.Subtitle = maskText(card.Title), maskText(card.Subtitle)
	card.Items = slices.Clone(card.Items)
	for i, item := range card.Items {
		card.Items[i].Title, card.Items[i].Badge = maskText(item.Title), maskText(item.Badge)
	}
	card.Rings = slices.Clone(card.Rings)
	for i, ring := range card.Rings {
		card.Rings[i].Value, card.Rings[i].Label = maskText(ring.Value), maskText(ring.Label)
		card.Rings[i].Fraction = 0.5
	}
	card.Points = make([]float64, len(card.Points))
	card.Progress = 0.5
	return card
}

func maskText(text string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return r
		case unicode.IsPunct(r):
			return '·'
		default:
			return '•'
		}
	}, text)
}
