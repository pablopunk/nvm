package widgetcard

import (
	"bytes"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/ext/api"
)

func TestPagesHoldThreeItemsAndClampTheirEnds(t *testing.T) {
	for _, tc := range []struct{ items, page, from, to, pages int }{
		{0, 0, 0, 0, 1}, {3, 0, 0, 3, 1}, {7, 1, 3, 6, 3}, {7, 2, 6, 7, 3}, {7, 9, 6, 7, 3}, {7, -1, 0, 3, 3},
	} {
		if from, to, pages := Page(tc.items, tc.page); from != tc.from || to != tc.to || pages != tc.pages {
			t.Errorf("Page(%d, %d) = %d, %d, %d; want %d, %d, %d", tc.items, tc.page, from, to, pages, tc.from, tc.to, tc.pages)
		}
	}
}

func TestDataMapsEachTypeToItsLayout(t *testing.T) {
	list := Data(api.Widget{ID: "prs", Accent: api.ColorGreen, List: &api.ListCard{Header: "Open PRs", Count: 4,
		Items: []api.ListItem{{Title: "Fix", Badge: "#375", Color: api.ColorBlue}}}}, nil)
	if list.Kind != design.WidgetList || list.Count != "4" || list.Items[0].Badge != "#375" || list.Items[0].Tone != "blue" || list.Tone != "green" {
		t.Fatalf("list = %+v", list)
	}
	stat := Data(api.Widget{ID: "w", Stat: &api.StatCard{Value: "17°", Label: "Overcast", Icon: "nope"}}, func(string) string { return "" })
	if stat.Kind != design.WidgetStat || stat.Value != "17°" || stat.Icon != "" {
		t.Fatalf("stat = %+v", stat)
	}
	media := Data(api.Widget{ID: "m", Media: &api.MediaCard{Title: "Track", Progress: api.Fraction(0.5)}}, nil)
	if media.Kind != design.WidgetMedia || !media.HasProgress || media.Progress != 0.5 {
		t.Fatalf("media = %+v", media)
	}
}

func TestReportSaysWhichLineIsCutWithoutQuotingIt(t *testing.T) {
	long := strings.Repeat("A long pull request title ", 6)
	preview := Of([]api.Widget{{ID: "prs", List: &api.ListCard{Header: "Open PRs", Items: []api.ListItem{{Title: long, Badge: "#375"}}}}})
	if !strings.Contains(preview.Text, `card 1 is a list of 1 item(s)`) || !strings.Contains(preview.Text, "item 1 title shows ") ||
		strings.Contains(preview.Text, "A long pull request") || len(preview.Cards) != 1 {
		t.Fatalf("preview = %+v", preview)
	}
}

func TestPreviewPNGUsesMaskedText(t *testing.T) {
	const secret = "sk-live-PRIVATE123"
	makePreview := func(value string) Preview {
		return Of([]api.Widget{{ID: secret, Media: &api.MediaCard{Title: value, Subtitle: value}}})
	}
	preview := makePreview(secret)
	if strings.Contains(preview.Text, secret) || preview.Cards[0].Title != "••·••••·••••••••••" ||
		preview.Cards[0].Subtitle != preview.Cards[0].Title {
		t.Fatalf("preview did not mask its text: %+v", preview)
	}
	first, err := design.RenderWidgetStrip(preview.Cards, false, 1)
	if err != nil {
		t.Fatal(err)
	}
	second, err := design.RenderWidgetStrip(makePreview("ab-demo-DIFFERX456").Cards, false, 1)
	if err != nil || !bytes.Equal(first, second) {
		t.Fatalf("the rendered PNG changed when only the masked letters and digits changed: %v", err)
	}
}

func TestRefusalAndDraftUseTheSameSafeReason(t *testing.T) {
	const secret = "sk-live-PRIVATE123"
	widgets := []api.Widget{{ID: secret, List: &api.ListCard{Header: "Open", Items: []api.ListItem{{Title: secret, Badge: secret}}}}}
	err := api.ValidateWidgets(widgets)
	for _, text := range []string{Of(widgets).Text, UpdateRequest(err.Error())} {
		if strings.Contains(text, secret) || !strings.Contains(text, "item 1: Badge is over 8 characters") {
			t.Fatalf("wanted only the slot and rule, got %q", text)
		}
	}
}

func TestReportMeasuresEveryPageOfAList(t *testing.T) {
	long := strings.Repeat("A long pull request title ", 6)
	items := []api.ListItem{{Title: "One"}, {Title: "Two"}, {Title: "Three"}, {Title: long}}
	preview := Of([]api.Widget{{ID: "prs", List: &api.ListCard{Header: "Open PRs", Items: items}}})
	if !strings.Contains(preview.Text, "item 4 title shows ") || strings.Contains(preview.Text, "everything fits") {
		t.Fatalf("the report did not name the cut title on page two:\n%s", preview.Text)
	}
}

func TestMediaArtTakesItsPlaceBeforeItLoads(t *testing.T) {
	title := strings.Repeat("Track ", 60)
	shown := func(art *api.Image) int {
		card := Data(api.Widget{ID: "now", Media: &api.MediaCard{Title: title, Art: art}}, nil)
		for _, fit := range design.FitWidgetStrip([]design.WidgetCardData{card}) {
			if fit.Slot == "title" {
				return fit.Shown
			}
		}
		return -1
	}
	without, with := shown(nil), shown(&api.Image{Src: "https://example.com/art.png"})
	if with < 0 || with >= without {
		t.Fatalf("a title beside art shows %d characters, without art %d; want fewer beside art", with, without)
	}
}

func TestReportMeasuresACardAtItsWidthInAFullStrip(t *testing.T) {
	title := "A track title long enough for a third of the strip"
	preview := Of([]api.Widget{{ID: "now", Media: &api.MediaCard{Title: title}}})
	if !strings.Contains(preview.Text, "title shows ") {
		t.Fatalf("the report said a title fits that a full strip cuts:\n%s", preview.Text)
	}
	if !strings.Contains(preview.Text, "at most 3 cards from all extensions") || !strings.Contains(preview.Text, "measured at its narrowest") ||
		!strings.Contains(preview.Text, "the mark a failed refresh adds") {
		t.Fatalf("the report does not say it measures each card at its width in a full strip:\n%s", preview.Text)
	}
}

func TestReportMeasuresAListHeaderBesideTheMarkAFailedRenderAdds(t *testing.T) {
	list := design.WidgetCardData{Kind: design.WidgetList, Header: strings.Repeat("Pull requests waiting ", 4), Count: "12"}
	stale := list
	stale.Stale = true
	header := func(fits []design.WidgetTextFit) int {
		for _, fit := range fits {
			if fit.Card == 0 && fit.Slot == "header" {
				return fit.Shown
			}
		}
		t.Fatal("the header was not measured")
		return 0
	}
	if got, want := header(fitInAFullStrip([]design.WidgetCardData{list})), header(design.FitWidgetStrip([]design.WidgetCardData{stale, list, list})); got != want {
		t.Fatalf("the report shows %d characters of the header; a stale card in a full strip shows %d", got, want)
	}
}

func TestReportMeasuresEachCardAsIfItsSiblingsWereNotShown(t *testing.T) {
	title := strings.Repeat("Review the widget card layout ", 3)
	list := api.Widget{ID: "prs", List: &api.ListCard{Header: "PRs", Items: []api.ListItem{{Title: title}}}}
	stat := api.Widget{ID: "weather", Stat: &api.StatCard{Value: "8°", Label: "Clear"}}
	shown := func(widgets ...api.Widget) int {
		cards := make([]design.WidgetCardData, len(widgets))
		for i, w := range widgets {
			cards[i] = FirstPage(Data(w, nil))
		}
		for _, fit := range fitInAFullStrip(cards) {
			if fit.Card == 0 && fit.Slot == "item 1 title" {
				return fit.Shown
			}
		}
		t.Fatal("the title was not measured")
		return 0
	}
	if beside, alone := shown(list, stat, stat), shown(list); beside != alone {
		t.Fatalf("the list's title shows %d characters beside its own stats and %d when another extension's lists take their places", beside, alone)
	}
}

func TestReportMeasuresAListTitleWithTheNumbersCommandShows(t *testing.T) {
	title := strings.Repeat("Review the widget card layout ", 3)
	card := FirstPage(Data(api.Widget{ID: "prs", List: &api.ListCard{Header: "PRs", Items: []api.ListItem{{Title: title}}}}, nil))
	held := card
	held.Focused, held.ShowNumbers, held.Stale = true, true, true
	held.Items = []design.WidgetCardItem{{Title: title, OnClick: func() {}}}
	lists := design.WidgetCardData{Kind: design.WidgetList}
	shown := func(fits []design.WidgetTextFit) int {
		for _, fit := range fits {
			if fit.Card == 0 && fit.Slot == "item 1 title" {
				return fit.Shown
			}
		}
		t.Fatal("the title was not measured")
		return 0
	}
	if got, want := shown(fitInAFullStrip([]design.WidgetCardData{card})), shown(design.FitWidgetStrip([]design.WidgetCardData{held, lists, lists})); got != want {
		t.Fatalf("the report shows %d characters of the title; the strip shows %d while ⌘ numbers the rows", got, want)
	}
}
