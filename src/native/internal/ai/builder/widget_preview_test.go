package builder

import (
	"context"
	"encoding/base64"
	"regexp"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// widgetWrite installs a widget extension whose one render returns what extensions holds, and returns the result the
// model reads.
func widgetWrite(t *testing.T, extensions *fakeExtensions) (text string, pictures int, data string) {
	t.Helper()
	extensions.methods = []string{protocol.MethodWidgets, protocol.MethodRun}
	w := New(newFakeConversation(builderChat("chat-1")), extensions, synchronous)
	result, err := writeForTest(w, context.Background(), "chat-1", clockArgs(t))
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	if result.Private {
		t.Fatal("the masked preview marked the turn private, so the write that fixes its findings would be refused")
	}
	if len(result.Pictures) > 0 {
		data = result.Pictures[0].Data
	}
	return result.Text, len(result.Pictures), data
}

// cutTitle matches any shown length: each OS draws the strip in its own font.
var cutTitle = regexp.MustCompile(`item 1 title shows [1-7]?[0-9] of 80 characters`)

func TestWriteReportsHowItsWidgetsLayOutAndAttachesTheirPicture(t *testing.T) {
	extensions := newFakeExtensions()
	open := api.OpenURL("Open", "https://example.com")
	extensions.widgets = []api.Widget{
		{ID: "prs", Actions: []api.Action{open}, List: &api.ListCard{Header: "Open PRs", Count: 5, Items: []api.ListItem{
			{Title: "Make the extension builder render every widget it writes and report what was cut", Badge: "#375"},
			{Title: "Bump", Badge: "#1"}, {Title: "Docs", Badge: "#2"}, {Title: "Next page", Badge: "#3"},
		}}},
		{ID: "weather", Stat: &api.StatCard{Value: "17°", Label: "Overcast"}},
	}
	text, pictures, data := widgetWrite(t, extensions)
	for _, want := range []string{
		"returned 2 valid card(s)",
		`card 1 is a list of 4 item(s), 3 to a page (2 page(s)). item 1 title shows `,
		`card 2 is a stat; everything fits.`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("report lacks %q:\n%s", want, text)
		}
	}
	if !cutTitle.MatchString(text) {
		t.Errorf("report does not say how much of the long title shows:\n%s", text)
	}
	if strings.Contains(text, "Make the extension builder") {
		t.Errorf("the report quotes a card's text:\n%s", text)
	}
	png, err := base64.StdEncoding.DecodeString(data)
	if pictures != 1 || err != nil || !strings.HasPrefix(string(png), "\x89PNG") {
		t.Fatalf("pictures = %d, a PNG = %v (%v)", pictures, strings.HasPrefix(string(png), "\x89PNG"), err)
	}
}

func TestWriteReportsARefusedWidgetWithTheFixAndNoPicture(t *testing.T) {
	extensions := newFakeExtensions()
	extensions.widgets = []api.Widget{{ID: "prs", List: &api.ListCard{Header: "Open PRs", Items: []api.ListItem{{Title: "Fix", Badge: "pablopunk/nvm #375"}}}}}
	text, pictures, _ := widgetWrite(t, extensions)
	if !strings.Contains(text, "Badge is over 8 characters") ||
		strings.Contains(text, "pablopunk/nvm #375") || !strings.Contains(text, "needs updating") || pictures != 0 {
		t.Fatalf("pictures = %d, report:\n%s", pictures, text)
	}
}

func TestWriteReportsAFailedRenderAndWhatTheStripShows(t *testing.T) {
	extensions := newFakeExtensions()
	extensions.widgetsFailure = &api.Failure{Code: api.CodeInternal, Message: "gh: not logged in to any GitHub hosts"}
	text, pictures, _ := widgetWrite(t, extensions)
	if !strings.Contains(text, "Widgets could not render after the install.") || strings.Contains(text, "gh: not logged in") ||
		!strings.Contains(text, "keeps the cards it showed before, marked stale") || pictures != 0 {
		t.Fatalf("pictures = %d, report:\n%s", pictures, text)
	}
}

func TestWriteOfAnExtensionWithoutWidgetsRendersNone(t *testing.T) {
	extensions := newFakeExtensions()
	extensions.widgetsFailure = &api.Failure{Code: api.CodeInternal, Message: "must not run"}
	w := New(newFakeConversation(builderChat("chat-1")), extensions, synchronous)
	result, err := writeForTest(w, context.Background(), "chat-1", clockArgs(t))
	if err != nil || strings.Contains(result.Text, "Widgets") || len(result.Pictures) != 0 || result.Private {
		t.Fatalf("result = %+v, err %v", result, err)
	}
}
