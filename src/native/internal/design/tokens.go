package design

import (
	"reflect"
	"sync"

	s "github.com/egoist/mygo/style"
)

// TokenSet is one appearance of Nevermind's palette, ported from src/backend/src/palette-ui/styles/theme.css: warm
// paper surfaces and a gold accent in light, ink blue-grey with the same gold in dark. Feature code reads
// colors only from a TokenSet, never from a literal.
type TokenSet struct {
	Bg, Surface, Border, Accent, AccentText s.Color
	Strong, Muted, Faint                    s.Color
	Danger, Success, Hairline               s.Color
	Panel, Raised, Interactive, Sunken      s.Color
	Canvas, Link                            s.Color
	Selected                                s.Color
	EdgeSubtle, EdgeStrong                  s.Color
	Secondary, Tertiary, Primary            s.Color
	AccentMuted, AccentSoft, AccentFill     s.Color
	AccentEmphasis, AccentContrast, Shadow  s.Color
	Hi, Lo, Wash                            s.Color
	// Lens is the glass of every control on the pane: a lighter glass with an edge, a lit top and a small drop.
	Lens, LensEdge, LensHi, LensLo s.Color
	// FloatingTint keeps blurred content from darkening the light footer.
	FloatingTint s.Color
	// Fill is the ink-at-alpha plate of a control nested in a lens, such as a select.
	Fill s.Color
	// PaneTint lies over the glass behind every pane, so its text keeps its contrast over a bright desktop.
	PaneTint s.Color
	// GoldGlass is the lens tinted gold: only the action Enter runs wears it.
	GoldGlass, GoldGlassEdge, GoldGlassText s.Color
	// KeyHi lights the top edge of a key cap, and Focus rings a control that has keyboard focus.
	KeyHi, Focus s.Color
	// Tones are the colors of the tinted titles and tiles, by tone name (yellow, blue, ...).
	Tones map[string]s.Color
}

// Tokens returns the token set that follows the window's appearance: each color is the light and the dark token as one
// s.LightDark pair, which the theme resolves as it paints, so a view made once shows the right set after the theme
// changes.
func Tokens() *TokenSet {
	return appearanceTokens()
}

var appearanceTokens = sync.OnceValue(func() *TokenSet { return pairTokens(lightTokens, darkTokens) })

// pairTokens makes the token set whose every color shows light's in a light theme and dark's in a dark one.
func pairTokens(light, dark *TokenSet) *TokenSet {
	paired := &TokenSet{Tones: map[string]s.Color{}}
	l, d, p := reflect.ValueOf(light).Elem(), reflect.ValueOf(dark).Elem(), reflect.ValueOf(paired).Elem()
	colorType := reflect.TypeFor[s.Color]()
	for i := range p.NumField() {
		if p.Field(i).Type() == colorType {
			p.Field(i).Set(reflect.ValueOf(s.LightDark(l.Field(i).Interface().(s.Color), d.Field(i).Interface().(s.Color))))
		}
	}
	for name, col := range light.Tones {
		paired.Tones[name] = s.LightDark(col, dark.Tones[name])
	}
	return paired
}

// TokensFor returns the light or the dark token set. Golden and contrast tests use it to name a set without
// a render.
func TokensFor(dark bool) *TokenSet {
	if dark {
		return darkTokens
	}
	return lightTokens
}

func rgba(hex string, a float32) s.Color { return s.Hex(hex).Alpha(a) }

var (
	lightTokens = &TokenSet{
		Canvas: s.Hex("#ece9e2"), Link: s.Hex("#745d00"),
		Panel: s.Hex("#f5f2eb"), Bg: s.Hex("#f5f2eb"), Raised: s.Hex("#faf8f3"), Surface: s.Hex("#faf8f3"), Interactive: s.Hex("#e8e4dc"),
		Selected: s.Hex("#ede6d3"), Sunken: s.Hex("#e3dfd7"),
		EdgeSubtle: rgba("#363129", 0.14), EdgeStrong: rgba("#363129", 0.24), Border: rgba("#363129", 0.24), Hairline: rgba("#363129", 0.14),
		Shadow: rgba("#3e3528", 0.26),
		Strong: s.Hex("#282721"), Primary: s.Hex("#34322c"), Secondary: s.Hex("#5e5a51"), Tertiary: s.Hex("#635e55"), Muted: s.Hex("#666157"), Faint: rgba("#666157", 0.75),
		Accent: s.Hex("#8a6a00"), AccentText: s.Hex("#242015"), AccentFill: s.Hex("#e6bd32"), AccentContrast: s.Hex("#242015"),
		AccentSoft: rgba("#8a6a00", 0.11), AccentMuted: rgba("#8a6a00", 0.22), AccentEmphasis: rgba("#8a6a00", 0.52),
		Danger: s.Hex("#9b4141"), Success: s.Hex("#356d45"),
		Hi: s.RGBA(255, 254, 250, 0.9), Lo: rgba("#3e3528", 0.13), Wash: rgba("#3e3528", 0.05),
		Lens: s.RGBA(255, 255, 255, 0.62), LensEdge: rgba("#1e1d19", 0.14), LensHi: s.RGBA(255, 255, 255, 0.9), LensLo: rgba("#1e1d19", 0.10),
		FloatingTint: s.RGBA(255, 254, 250, 0.92),
		Fill:         rgba("#1e1d19", 0.07), PaneTint: rgba("#f5f2eb", 0),
		GoldGlass: rgba("#e6bd32", 0.62), GoldGlassEdge: rgba("#8a6a00", 0.45), GoldGlassText: s.Hex("#2e2400"),
		KeyHi: s.RGBA(255, 255, 255, 0.55), Focus: rgba("#1e1d19", 0.55),
		Tones: map[string]s.Color{"yellow": s.Hex("#745d00"), "blue": s.Hex("#285d82"), "purple": s.Hex("#654c86"), "green": s.Hex("#376b45"),
			"red": s.Hex("#984646"), "orange": s.Hex("#875325"), "pink": s.Hex("#884f72"), "teal": s.Hex("#285d82"), "indigo": s.Hex("#654c86"), "gray": s.Hex("#5e5a51")},
	}

	darkTokens = &TokenSet{
		Canvas: s.Hex("#12151b"), Link: s.Hex("#d7c574"),
		Panel: s.Hex("#1a1f28"), Bg: s.Hex("#1a1f28"), Raised: s.Hex("#222834"), Surface: s.Hex("#222834"), Interactive: s.Hex("#29303d"),
		Selected: s.Hex("#343d4d"), Sunken: s.Hex("#0e1117"),
		EdgeSubtle: rgba("#d3e0f5", 0.10), EdgeStrong: rgba("#d3e0f5", 0.18), Border: rgba("#d3e0f5", 0.18), Hairline: rgba("#d3e0f5", 0.10),
		Shadow: s.RGBA(0, 0, 0, 0.55),
		Strong: s.Hex("#f0f3f7"), Primary: s.Hex("#e0e5ec"), Secondary: s.Hex("#b8c0cc"), Tertiary: s.Hex("#9ea8b6"), Muted: s.Hex("#9da8b5"), Faint: rgba("#8f99a7", 0.75),
		Accent: s.Hex("#f1cf54"), AccentText: s.Hex("#242015"), AccentFill: s.Hex("#e2bd39"), AccentContrast: s.Hex("#242015"),
		AccentSoft: rgba("#f1cf54", 0.12), AccentMuted: rgba("#f1cf54", 0.24), AccentEmphasis: rgba("#f1cf54", 0.5),
		Danger: s.Hex("#e2a6a6"), Success: s.Hex("#9fc9a8"),
		Hi: s.RGBA(220, 231, 249, 0.10), Lo: s.RGBA(0, 0, 0, 0.5), Wash: s.RGBA(0, 0, 0, 0.2),
		Lens: s.RGBA(255, 255, 255, 0.10), LensEdge: rgba("#f0f3f7", 0.16), LensHi: s.RGBA(255, 255, 255, 0.14), LensLo: s.RGBA(0, 0, 0, 0.35),
		FloatingTint: s.RGBA(255, 255, 255, 0.10),
		Fill:         rgba("#f0f3f7", 0.10), PaneTint: rgba("#10131a", 0.5),
		GoldGlass: rgba("#f1cf54", 0.86), GoldGlassEdge: rgba("#f1cf54", 0.55), GoldGlassText: s.Hex("#242015"),
		KeyHi: s.RGBA(255, 255, 255, 0.14), Focus: rgba("#f0f3f7", 0.6),
		Tones: map[string]s.Color{"yellow": s.Hex("#dfce84"), "blue": s.Hex("#a9c9df"), "purple": s.Hex("#c8b6df"), "green": s.Hex("#acd1b2"),
			"red": s.Hex("#e0aaaa"), "orange": s.Hex("#dfbd96"), "pink": s.Hex("#dfb2cc"), "teal": s.Hex("#a9c9df"), "indigo": s.Hex("#c8b6df"), "gray": s.Hex("#b8c0cc")},
	}
)
