package menubar

import "github.com/pablopunk/nvm/native/internal/portable"

// DefaultIconStyle is the menuBarIconStyle an item draws when the setting is empty or unknown.
const DefaultIconStyle = portable.DefaultMenuBarStyle

// IconStyleNone is the menuBarIconStyle value that shows no Nevermind item in the bar. The item is not drawn in any
// style: the app removes it, and creates it again when another style is chosen.
const IconStyleNone = portable.MenuBarStyleNone

// IconHidden reports whether the menuBarIconStyle setting asks for no item.
func IconHidden(style string) bool {
	return style == IconStyleNone
}

// iconStyle is one menuBarIconStyle value: the glyph it draws, whether macOS tints it to the bar, and whether
// macOS shows it as the emoji title instead of an image.
type iconStyle struct {
	value      string
	glyph      string
	template   bool
	emojiTitle bool
}

// iconStyles draws every style of portable.MenuBarStyles but None, in the same order.
var iconStyles = []iconStyle{
	{value: DefaultIconStyle, glyph: "dot-bolt", template: true},
	{value: "bolt-filled", glyph: "bolt-filled", template: true},
	{value: "bolt-outline", glyph: "bolt-outline", template: true},
	{value: "emoji", glyph: "emoji", emojiTitle: true},
	{value: "app-icon", glyph: "app-icon"},
	{value: "gold-dot-bolt", glyph: "gold-dot-bolt"},
	{value: "gold-outline", glyph: "gold-outline"},
	{value: "gold-filled", glyph: "gold-filled"},
	{value: "gold-glossy", glyph: "gold-glossy"},
}

// NormalizeIconStyle returns style when it is a known menuBarIconStyle value, and DefaultIconStyle otherwise.
func NormalizeIconStyle(style string) string {
	return resolveIconStyle(style).value
}

// resolveIconStyle returns the style's definition, or the default's when style is unknown.
func resolveIconStyle(style string) iconStyle {
	if found, ok := lookupIconStyle(style); ok {
		return found
	}
	fallback, _ := lookupIconStyle(DefaultIconStyle)
	return fallback
}

func lookupIconStyle(style string) (iconStyle, bool) {
	for _, candidate := range iconStyles {
		if candidate.value == style {
			return candidate, true
		}
	}
	return iconStyle{}, false
}
