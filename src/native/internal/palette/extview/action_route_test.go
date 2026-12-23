package extview

import (
	"encoding/json"
	"strconv"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// A drawn row's action runs the route it was issued with. A later batch whose row shares the item ID, or has none, must
// not retarget it, since Enter runs the drawn action until the new rows are drawn.
func TestADrawnRunActionKeepsItsRouteWhenALaterBatchSharesItsItemID(t *testing.T) {
	for _, id := range []string{"fire", ""} {
		t.Run("item id "+strconv.Quote(id), func(t *testing.T) {
			var invoked []string
			deps := Deps{Invoke: func(_ string, in api.Invocation, done func(api.Result, *api.Failure)) {
				invoked = append(invoked, in.Ref.Args["glyph"])
				done(api.Result{}, nil)
			}}
			item := func(glyph string) api.Item {
				primary := api.Run("paste", "Paste", map[string]string{"glyph": glyph})
				return api.Item{ID: id, Title: "Fire", Primary: &primary}
			}
			s := NewSession(deps, "acme.emoji", listItems(item("🔥")))
			drawn := s.row(item("🔥"))
			s.row(item("🧯"))
			drawn.Actions[0].Run(&fakeHost{})
			if len(invoked) != 1 || invoked[0] != "🔥" {
				t.Fatalf("the drawn action invoked %q, want the glyph it was drawn with", invoked)
			}
		})
	}
}

// A settings refresh that points a row at another setting key does not change what the drawn row's action edits.
func TestADrawnSettingsActionEditsTheKeyItWasDrawnWith(t *testing.T) {
	st := &settingStore{values: map[string]json.RawMessage{"units": json.RawMessage(`"imperial"`), "units-v2": json.RawMessage(`"imperial"`)}}
	choices := []api.SettingChoice{{Value: "metric", Title: "Metric"}, {Value: "imperial", Title: "Imperial"}}
	row := func(key string) api.SettingRow {
		return api.SettingRow{ID: "units", Kind: api.SettingRowChoice, Setting: key, Title: "Units", ActionTitle: "Next", Choices: choices}
	}
	s := NewSession(st.deps(fake.NewFS()), "acme.settings", api.SettingsView("Settings", row("units")))
	drawn := s.settingAction(row("units"))
	resent := s.settingAction(row("units-v2"))
	if drawn.Payload == resent.Payload {
		t.Fatal("a choice aimed at another setting key kept its payload, so an open action menu would not rebuild")
	}
	host := &fakeHost{}
	drawn.Run(host)
	settingsRow(t, host.pushed[0], "", "Metric").Actions[0].Run(host)
	if len(st.writes) != 1 || st.writes[0] != "units" {
		t.Fatalf("the drawn action wrote %v, want the key it was drawn with", st.writes)
	}
}

// An open view outlives the installation that drew it. Its row, its confirmation, its form and the follow-up of its
// result all name that installation, so the host can refuse them once another one answers for the extension.
func TestAViewsRunsNameTheInstallationThatDrewIt(t *testing.T) {
	drew, replacement := new(byte), new(byte)
	current := drew
	var named []any
	follow := api.Run("follow", "Follow", nil)
	record := func(_ string, in api.Invocation, done func(api.Result, *api.Failure)) {
		named = append(named, in.Installation)
		if in.Ref.ID == "paste" {
			done(api.Result{Next: &follow}, nil)
		}
	}
	deps := Deps{CommandSnapshotIdentity: func(string) any { return current }, Invoke: record, InvokeViewAction: record}
	s := NewSession(deps, "acme.emoji", listItems())
	paste := api.Run("paste", "Paste", nil)
	confirmed := api.Run("remove", "Remove", nil)
	confirmed.Confirm = &api.Confirmation{Title: "Remove?"}
	row, asks := s.action(paste), s.action(confirmed)
	current = replacement

	host := &fakeHost{}
	row.Run(host)
	asks.Run(host)
	host.pushed[0].Search("")[0].Actions[0].Run(host)
	s.submit(host, api.Invocation{Ref: api.ActionRef{ID: "save"}}, nil)
	s.loadMore(host, api.ActionRef{ID: "next"})
	s.invokeInPlace(api.ActionRef{ID: "filter"}, "category")
	s.invokeRefresh(api.ActionRef{ID: "refresh"}, func(api.Result, *api.Failure) {})
	if len(named) != 7 {
		t.Fatalf("%d runs, want the row, its follow-up, confirmation, submit, pagination, filter and refresh", len(named))
	}
	for i, installation := range named {
		if installation != drew {
			t.Errorf("run %d does not name the installation that drew the view", i)
		}
	}
}
