package palette

import "testing"

func TestOnlyLauncherUsesRotatingPrompts(t *testing.T) {
	p := &Palette{phIndex: 1}
	for _, tc := range []struct {
		view View
		want string
	}{
		{View{Presentation: Root}, rootPlaceholders[1]},
		{View{Title: "Tickers"}, "Tickers"},
		{View{Title: "Drafts", Placeholder: "Choose a version"}, "Choose a version"},
	} {
		if got := p.placeholderOf(&tc.view); got != tc.want {
			t.Errorf("placeholder = %q, want %q", got, tc.want)
		}
	}
}

func TestConfirmationNamesTheAction(t *testing.T) {
	for _, view := range []*View{Confirm("Log out", "", nil), Decide("Log out", "", nil)} {
		rows := view.Search("")
		for _, row := range rows {
			if row.Actions[0].Title != row.Title {
				t.Errorf("Enter shows %q for %q", row.Actions[0].Title, row.Title)
			}
		}
	}
}
