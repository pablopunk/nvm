package app

import (
	"reflect"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
)

// TestPaletteReadsDesignTokens checks that the palette's views take their tokens from the design package in both
// appearances: each color of design.Tokens, which follows the theme, shows as design.TokensFor's. The contrast of every
// text pair those tokens draw, and the known failures, live in package design.
func TestPaletteReadsDesignTokens(t *testing.T) {
	for _, dark := range []bool{false, true} {
		theme := renderedTheme(t, dark)
		want := tokenColorsByName(design.TokensFor(dark))
		for name, got := range tokenColorsByName(design.Tokens()) {
			if shown := theme.Resolve(got); shown != want[name] {
				t.Fatalf("dark=%v: Tokens().%s shows as %v, TokensFor has %v", dark, name, shown, want[name])
			}
		}
	}
}

// renderedTheme returns the theme a view renders with in the requested appearance, the one the renderer resolves
// token colors through.
func renderedTheme(t *testing.T, dark bool) *ui.Theme {
	t.Helper()
	var theme *ui.Theme
	tt := ui.NewTesterWith(func() { theme = ui.Untrack(ui.Current().Theme) }, 64, 64, ui.TesterOptions{Dark: dark})
	tt.Frame()
	if theme == nil {
		t.Fatal("the view did not render")
	}
	return theme
}

// tokenColorsByName lists the colors of a token set by field name.
func tokenColorsByName(k *design.TokenSet) map[string]s.Color {
	colors := map[string]s.Color{}
	v := reflect.ValueOf(k).Elem()
	for i := range v.NumField() {
		if col, ok := v.Field(i).Interface().(s.Color); ok {
			colors[v.Type().Field(i).Name] = col
		}
	}
	return colors
}
