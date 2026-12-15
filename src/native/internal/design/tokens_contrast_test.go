package design

import (
	"fmt"
	"reflect"
	"sort"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type contrastPair struct {
	name   string
	fg, bg s.Color
}

// TestTokenTextPairsMeetWCAGAA checks every text color the palette draws on a surface it draws on, in both
// appearances, against WCAG 2.1 AA for normal text. The tokens are read through Tokens, the same path the renderer
// uses.
func TestTokenTextPairsMeetWCAGAA(t *testing.T) {
	for _, mode := range []struct {
		name string
		dark bool
	}{{"light", false}, {"dark", true}} {
		rendered := tokensAsRendered(t, mode.dark)
		for _, pair := range textOnSurfacePairs(mode.name, rendered) {
			t.Run(pair.name, func(t *testing.T) {
				fg, bg := toDesignColor(pair.fg), toDesignColor(pair.bg)
				if !AA(fg, bg, false) {
					t.Errorf("%s measures %.2f:1, want at least 4.5:1", pair.name, Contrast(fg, bg))
				}
			})
		}
	}
}

// tokensAsRendered returns the tokens a view renders with in the requested appearance. It resolves every color of
// Tokens through the theme of a tester view, so the test follows the same path as the renderer, and checks that each
// shows as TokensFor's.
func tokensAsRendered(t *testing.T, dark bool) *TokenSet {
	t.Helper()
	var theme *ui.Theme
	tt := ui.NewTesterWith(func() { theme = ui.Untrack(ui.Current().Theme) }, 64, 64, ui.TesterOptions{Dark: dark})
	tt.Frame()
	if theme == nil {
		t.Fatal("the view did not render")
	}
	want := TokensFor(dark)
	for name, got := range tokenColors(Tokens()) {
		if shown := theme.Resolve(got); shown != tokenColors(want)[name] {
			t.Fatalf("dark=%v: Tokens().%s shows as %v, TokensFor has %v", dark, name, shown, tokenColors(want)[name])
		}
	}
	return want
}

// tokenColors lists the colors of a token set by field name, and the tones as Tones[name].
func tokenColors(k *TokenSet) map[string]s.Color {
	colors := map[string]s.Color{}
	v := reflect.ValueOf(k).Elem()
	for i := range v.NumField() {
		if col, ok := v.Field(i).Interface().(s.Color); ok {
			colors[v.Type().Field(i).Name] = col
		}
	}
	for name, col := range k.Tones {
		colors["Tones["+name+"]"] = col
	}
	return colors
}

// textOnSurfacePairs lists the text colors the palette uses and the surfaces each one sits on.
func textOnSurfacePairs(mode string, k *TokenSet) []contrastPair {
	surfaces := []struct {
		name  string
		color s.Color
	}{{"panel", k.Panel}, {"raised", k.Raised}, {"interactive", k.Interactive}, {"selected", k.Selected}}
	texts := []struct {
		name  string
		color s.Color
	}{{"strong", k.Strong}, {"primary", k.Primary}, {"secondary", k.Secondary}, {"tertiary", k.Tertiary}, {"muted", k.Muted}}

	var pairs []contrastPair
	for _, surface := range surfaces {
		for _, text := range texts {
			pairs = append(pairs, contrastPair{
				name: fmt.Sprintf("%s %s on %s", mode, text.name, surface.name),
				fg:   text.color,
				bg:   surface.color,
			})
		}
	}
	pairs = append(pairs, contrastPair{name: mode + " accent text on accentFill", fg: k.AccentText, bg: k.AccentFill})
	for _, tone := range sortedToneNames(k) {
		for _, surface := range []struct {
			name  string
			color s.Color
		}{{"panel", k.Panel}, {"selected", k.Selected}} {
			pairs = append(pairs, contrastPair{
				name: fmt.Sprintf("%s %s tone on %s", mode, tone, surface.name),
				fg:   k.Tones[tone],
				bg:   surface.color,
			})
		}
	}
	pairs = append(pairs, contrastPair{name: mode + " danger on panel", fg: k.Danger, bg: k.Panel})
	return pairs
}

func sortedToneNames(k *TokenSet) []string {
	names := make([]string, 0, len(k.Tones))
	for name := range k.Tones {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func toDesignColor(c s.Color) Color {
	return Color{R: c.R, G: c.G, B: c.B, A: c.A}
}

func TestPrimaryFooterContrast(t *testing.T) {
	for _, dark := range []bool{false, true} {
		k := TokensFor(dark)
		ink := toDesignColor(k.GoldGlassText)
		for _, backdrop := range []s.Color{k.Panel, k.Selected, k.Sunken} {
			lens := Over(toDesignColor(k.FloatingTint), toDesignColor(backdrop))
			button := Over(toDesignColor(k.GoldGlass), lens)
			key := Over(toDesignColor(k.Fill), button)
			for _, surface := range []Color{button, key} {
				if !AA(ink, surface, false) {
					t.Errorf("dark=%v: footer ink on %+v measures %.2f:1, want at least 4.5:1", dark, surface, Contrast(ink, surface))
				}
			}
		}
	}
}
