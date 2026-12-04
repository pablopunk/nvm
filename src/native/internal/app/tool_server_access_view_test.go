package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/features/toolservers"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// narrowAccessWidth is narrower than any palette, so a long title, id, tool or program could only show cut on a row.
const narrowAccessWidth = 320

// TestAllowWaitsUntilTheWholeDetailsWereShownOnANarrowPalette: on a narrow palette the question's rows are short labels,
// none of the long values sits on a row where it would be cut, and Allow appears only once the details page, a wrapping
// editor holding every value whole, was opened.
func TestAllowWaitsUntilTheWholeDetailsWereShownOnANarrowPalette(t *testing.T) {
	longTitle := strings.TrimSpace("Weather " + strings.Repeat("and more ", 12))
	reaches := `Runs "/usr/local/bin/` + strings.Repeat("deep/", 20) + `mcp" "--flag"`
	requester := mcpRequester{title: longTitle, installation: toolservers.ExtensionInstallation{ID: "acme.weather", Revision: "r"}}
	offer := toolservers.AccessOffer{ServerID: "fixture", Reaches: reaches, Tool: toolservers.ToolDefinition{Name: "forecast"}}
	p := &App{}
	pal := palette.New(palette.Options{Root: p.mcpToolAccessView(nil, nil, requester, offer), Clock: fake.NewClock(), Synchronous: true})
	pal.Attach(&dragWindow{})
	pal.Show()
	tt := ui.NewTester(pal.View, narrowAccessWidth, 470)
	tt.Frame()
	if _, offered := tt.Find(mcpAccessAllow); offered {
		t.Fatalf("Allow is offered before the details were shown; texts %q", tt.Texts())
	}
	for _, long := range []string{longTitle, reaches, "forecast"} {
		if tt.HasText(long) {
			t.Fatalf("the question shows %q on a row, where it can be cut", long)
		}
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	details := mcpAccessDetails(requester, offer)
	for _, whole := range []string{`"` + longTitle + `"`, `("acme.weather")`, `"forecast"`, reaches} {
		if !strings.Contains(details, whole) {
			t.Fatalf("the details lack %q", whole)
		}
	}
	if _, open := tt.Find(mcpAccessDetailsName); !open {
		t.Fatalf("Show Details did not open the details editor; texts %q", tt.Texts())
	}
	pal.Pop()
	tt.Frame()
	if _, offered := tt.Find(mcpAccessAllow); !offered {
		t.Fatalf("Allow is not offered after the details were shown; texts %q", tt.Texts())
	}
}
