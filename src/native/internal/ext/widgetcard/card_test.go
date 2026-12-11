package widgetcard

import (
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
	if !strings.Contains(preview.Text, `card 1 "prs" is a list of 1 item(s)`) || !strings.Contains(preview.Text, "item 1 title shows ") ||
		strings.Contains(preview.Text, "A long pull request") || len(preview.Cards) != 1 {
		t.Fatalf("preview = %+v", preview)
	}
}
