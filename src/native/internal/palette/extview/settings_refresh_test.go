package extview

import (
	"encoding/json"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/search"
)

// downloadPage is a settings page whose engine row offers a download under title, refreshing while one runs.
func downloadPage(title string, refreshing bool) api.View {
	download := api.Run("download", title, nil)
	view := api.SettingsView("Dictation Settings", api.SettingRow{ID: "engine", Kind: api.SettingRowChoice, Setting: "engine",
		Title: "Transcription", Choices: []api.SettingChoice{{Value: "cloud", Title: "Cloud"}, {Value: "device", Title: "Device"}},
		Also: []api.SettingRow{{ID: "download", Kind: api.SettingRowAction, Title: title, Action: &download}}})
	if refreshing {
		view.Refresh = &api.Refresh{IntervalMs: 1000, Ref: &api.ActionRef{ID: "refresh"}}
	}
	return view
}

func settingsRowActions(t *testing.T, row search.Item) []string {
	t.Helper()
	var titles []string
	for _, action := range row.Actions {
		titles = append(titles, action.Title)
	}
	return titles
}

// A settings row's download keeps the page open: its result replaces the page and toasts, and the palette never hides.
// The page's refresh then follows the download, and a failure offers Retry Download.
func TestASettingsDownloadKeepsThePageOpenAndItsRefreshOffersRetryOnFailure(t *testing.T) {
	downloading, failed := downloadPage("Download", true), downloadPage("Retry Download", false)
	log := &invokeLog{results: map[string]api.Result{
		"download": {View: &downloading, Navigation: api.NavReplace, Toast: &api.Toast{Message: "Downloading the on-device model"}},
		"refresh":  {View: &failed},
	}}
	st := &settingStore{values: map[string]json.RawMessage{"engine": json.RawMessage(`"device"`)}}
	deps := log.deps(fake.NewFS())
	deps.ReadSetting, deps.WriteSetting = st.deps(nil).ReadSetting, st.deps(nil).WriteSetting
	host := &fakeHost{}

	page := NewSession(deps, "nevermind.dictation", downloadPage("Download", false)).Open(host)
	download := actionNamed(t, settingsRow(t, page, "", "Transcription"), "Download")
	if download.Dismiss != search.DismissNever {
		t.Fatalf("download dismissal = %v; want the palette kept open", download.Dismiss)
	}
	download.Run(host)
	if host.hidden || host.pops != 1 || len(host.pushed) != 1 || len(host.toasts) != 1 {
		t.Fatalf("host %+v; want the page replaced in place with a toast, never hidden", host)
	}

	refreshing := NewSession(deps, "nevermind.dictation", downloading)
	refreshed := refreshing.Open(host)
	refreshing.refreshNow()
	if got := settingsRowActions(t, settingsRow(t, refreshed, "", "Transcription")); len(got) != 2 || got[1] != "Retry Download" {
		t.Fatalf("row actions after the failed refresh = %v; want Retry Download", got)
	}
	if refreshing.view.Refresh != nil {
		t.Fatal("the page kept refreshing after the download failed")
	}
}

// A status row only says where something stands: it draws muted, has no action and cannot be chosen.
func TestASettingsStatusRowCannotBeChosen(t *testing.T) {
	view := api.SettingsView("Dictation Settings", api.SettingRow{ID: "missing", Kind: api.SettingRowStatus,
		Title: "Chosen Microphone Not Connected", Subtitle: "Connect it again."})
	page := NewSession(Deps{}, "nevermind.dictation", view).Open(&fakeHost{})
	row := settingsRow(t, page, "", "Chosen Microphone Not Connected")
	if !row.Disabled || len(row.Actions) != 0 || row.ID != "missing" {
		t.Fatalf("row %+v; want a disabled row with no actions", row)
	}
}
