package dictation

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// openSettingsAndListMicrophones opens the settings page and runs its immediate refresh, as the host does after the
// first paint, and returns the page that refresh answers.
func openSettingsAndListMicrophones(t *testing.T, ext Extension, ctx api.Context) *api.View {
	t.Helper()
	opened := run(t, ext, ctx, RefOpenSettings, nil, nil).View
	if opened == nil || opened.Refresh == nil || !opened.Refresh.Immediate {
		t.Fatalf("opened %+v; want the page with an immediate refresh", opened)
	}
	return run(t, ext, ctx, opened.Refresh.Ref.ID, nil, nil).View
}

func settingsRow(t *testing.T, view *api.View, id string) api.SettingRow {
	t.Helper()
	if view == nil || view.Settings == nil {
		t.Fatalf("view %+v; want a settings page", view)
	}
	for _, row := range view.Settings.Rows {
		if row.ID == id {
			return row
		}
	}
	t.Fatalf("the settings page has no row %q", id)
	return api.SettingRow{}
}

// A download that fails is followed by the page's refresh, which stops and offers Retry Download.
func TestTheSettingsPageFollowsTheDownloadToItsFailureAndOffersRetry(t *testing.T) {
	ctx := newContext()
	ext := New(Legacy{})
	opened := openSettingsAndListMicrophones(t, ext, ctx)
	if opened.Refresh != nil {
		t.Fatal("the page refreshes with no download running")
	}
	downloading := run(t, ext, ctx, refInstallModel, nil, nil).View
	if downloading.Refresh == nil || len(settingsRow(t, downloading, SettingEngine).Also) != 0 {
		t.Fatalf("page %+v; want it refreshing with no second download offered", downloading)
	}
	ctx.dictation.model = api.DictationDeviceModel{Status: api.DictationModelFailed, Error: "connection reset"}
	failed := run(t, ext, ctx, refRefreshSettings, nil, nil)
	if failed.View == nil || failed.Navigation != "" || failed.View.Refresh != nil {
		t.Fatalf("refresh %+v; want the page as it stands, no longer refreshing", failed)
	}
	row := settingsRow(t, failed.View, SettingEngine)
	if !strings.Contains(row.Subtitle, "connection reset") || len(row.Also) != 1 || row.Also[0].Title != "Retry Download" {
		t.Fatalf("engine row %+v; want the failure and Retry Download", row)
	}
}

// A download the host cannot start, or that fails at once, says why and keeps the page open on the Retry offer.
func TestADownloadThatCannotStartSaysWhyAndKeepsThePageOpen(t *testing.T) {
	ctx := newContext()
	ctx.dictation.installErr = errors.New("on-device dictation is not available in this build")
	result := run(t, New(Legacy{}), ctx, refInstallModel, nil, nil)
	if result.Toast == nil || result.Toast.Tone != "error" || !strings.Contains(result.Toast.Message, "not available") {
		t.Fatalf("toast %+v; want the host's reason as an error", result.Toast)
	}
	if result.View == nil || result.Navigation != api.NavReplace {
		t.Fatalf("result %+v; want the settings page kept open", result)
	}

	ctx = newContext()
	ctx.dictation.installFails = "disk full"
	result = run(t, New(Legacy{}), ctx, refInstallModel, nil, nil)
	if result.Toast == nil || result.Toast.Tone != "error" || !strings.Contains(result.Toast.Message, "disk full") {
		t.Fatalf("toast %+v; want the failure as an error", result.Toast)
	}
	if row := settingsRow(t, result.View, SettingEngine); len(row.Also) != 1 || row.Also[0].Title != "Retry Download" {
		t.Fatalf("engine row %+v; want Retry Download", row)
	}
}

// A saved microphone that is not connected shows as a status row, never as a choice to step to, and the Microphone row
// stays to reset it to System Default, even when the host lists no microphone.
func TestASavedMicrophoneThatIsNotConnectedShowsAsAStatusBesideTheReset(t *testing.T) {
	ctx := newContext()
	ctx.dictation.devices = nil
	ctx.settings.choose(t, map[string]any{SettingDeviceID: "mic-gone"})
	ext := New(Legacy{})
	view := openSettingsAndListMicrophones(t, ext, ctx)
	row := settingsRow(t, view, SettingDeviceID)
	if row.Kind != api.SettingRowAction || row.Action == nil || row.Action.Ref.ID != refUseSystemMicrophone {
		t.Fatalf("row %+v; want the row to reset to System Default", row)
	}
	status := settingsRow(t, view, missingMicrophoneRowID)
	if status.Kind != api.SettingRowStatus || status.Setting != "" || status.Action != nil || status.Title != missingMicrophoneTitle {
		t.Fatalf("status %+v; want a row that only says the microphone is not connected", status)
	}
	if err := view.Settings.Validate(); err != nil {
		t.Fatalf("the page does not validate: %v", err)
	}
	reset := run(t, ext, ctx, refUseSystemMicrophone, nil, nil)
	if readSettings(ctx).DeviceID != defaultDeviceID || reset.Navigation != api.NavReplace {
		t.Fatalf("reset %+v, microphone %q; want System Default saved and the page kept open", reset, readSettings(ctx).DeviceID)
	}
	for _, row := range reset.View.Settings.Rows {
		if row.ID == missingMicrophoneRowID || row.ID == SettingDeviceID {
			t.Fatalf("row %q still shows after the reset", row.ID)
		}
	}
}

// With another microphone listed, the missing one is still only a status: the Microphone row steps through the
// system microphone and the listed ones.
func TestAMissingMicrophoneIsNeverAChoice(t *testing.T) {
	rows := microphoneRows(microphoneList{devices: []api.DictationDevice{{ID: "mic-1", Title: "USB Mic"}}, known: true}, "mic-gone")
	if len(rows) != 2 || rows[1].ID != missingMicrophoneRowID {
		t.Fatalf("rows %+v; want the Microphone row and the status", rows)
	}
	for _, choice := range rows[0].Choices {
		if choice.Value == "mic-gone" {
			t.Fatalf("choices %+v; want no choice of the missing microphone", rows[0].Choices)
		}
	}
	if err := api.SettingsView("Dictation", rows...).Settings.Validate(); err != nil {
		t.Fatal(err)
	}
}

// A host that cannot list the microphones shows why, beside a Use System Default action, never "Listing…" for good.
// Using System Default then saves it.
func TestMicrophonesThatCannotBeListedShowWhyBesideUseSystemDefault(t *testing.T) {
	ctx := newContext()
	ctx.dictation.devicesErr = errors.New("the audio helper is missing")
	ctx.settings.choose(t, map[string]any{SettingDeviceID: "mic-1"})
	ext := New(Legacy{})
	view := openSettingsAndListMicrophones(t, ext, ctx)
	row := settingsRow(t, view, SettingDeviceID)
	if row.Kind != api.SettingRowAction || row.Action == nil || row.Action.Ref.ID != refUseSystemMicrophone || row.Subtitle == listingMicrophonesHint {
		t.Fatalf("row %+v; want Use System Default, not the listing hint", row)
	}
	status := settingsRow(t, view, microphonesNotListedRowID)
	if status.Kind != api.SettingRowStatus || !strings.Contains(status.Subtitle, "audio helper is missing") {
		t.Fatalf("status %+v; want a status that says why the microphones are not listed", status)
	}
	if err := view.Settings.Validate(); err != nil {
		t.Fatalf("the page does not validate: %v", err)
	}
	failing := run(t, ext, unsavableContext{ctx}, refUseSystemMicrophone, nil, nil)
	if failing.Toast == nil || !strings.Contains(failing.Toast.Message, "disk is full") {
		t.Fatalf("toast %+v; want the save failure", failing.Toast)
	}
	run(t, ext, ctx, refUseSystemMicrophone, nil, nil)
	if readSettings(ctx).DeviceID != defaultDeviceID {
		t.Fatalf("microphone %q; want System Default saved", readSettings(ctx).DeviceID)
	}
}

func TestPreferencesCannotChooseAMicrophoneThatIsNotConnected(t *testing.T) {
	listed := func() ([]api.DictationDevice, error) {
		return []api.DictationDevice{{ID: "mic-1", Title: "USB Mic"}}, nil
	}
	check := MicrophoneChoiceCheck(listed)
	if err := check(json.RawMessage(`"mic-gone"`)); err == nil || !strings.Contains(err.Error(), "default") {
		t.Fatalf("check(mic-gone) = %v; want it refused, naming the default", err)
	}
	for _, id := range []string{`"mic-1"`, `"default"`} {
		if err := check(json.RawMessage(id)); err != nil {
			t.Fatalf("check(%s) = %v; want it accepted", id, err)
		}
	}
	unlisted := MicrophoneChoiceCheck(func() ([]api.DictationDevice, error) { return nil, errors.New("helper missing") })
	if err := unlisted(json.RawMessage(`"mic-1"`)); err == nil || !strings.Contains(err.Error(), "helper missing") {
		t.Fatalf("check with no device list = %v; want a new microphone refused, since it cannot be checked", err)
	}
	if err := unlisted(json.RawMessage(`"default"`)); err != nil {
		t.Fatalf("check of System Default with no device list = %v; want it accepted", err)
	}
}

// Clean with AI is a stored preference the host draws and saves as a toggle. Without an account that can use AI it
// keeps the stored value, says it takes effect after sign-in, and toggling still only saves. Drawing saves nothing.
func TestCleanWithAIKeepsItsStoredValueWithoutAnAccount(t *testing.T) {
	ctx := newContext()
	ctx.settings.choose(t, map[string]any{SettingCleanup: true})
	ctx.ai.available = false
	ext := New(Legacy{})
	row := settingsRow(t, run(t, ext, ctx, RefOpenSettings, nil, nil).View, SettingCleanup)
	if row.Kind != api.SettingRowToggle || row.Setting != SettingCleanup || row.Action != nil {
		t.Fatalf("row %+v; want the host's toggle over the stored setting", row)
	}
	if !strings.HasPrefix(row.Subtitle, "Takes effect after you sign in") {
		t.Fatalf("subtitle %q; want it to say it takes effect after sign-in", row.Subtitle)
	}
	if !readSettings(ctx).CleanupWithAI {
		t.Fatal("drawing the settings page changed AI cleaning")
	}
	ctx.ai.available = true
	signedIn := settingsRow(t, run(t, ext, ctx, RefOpenSettings, nil, nil).View, SettingCleanup)
	if signedIn.Subtitle != cleanupDescription {
		t.Fatalf("subtitle %q; want the plain description once AI is available", signedIn.Subtitle)
	}
}

// A dictation checks the account when it starts and when it stops: with AI unavailable at either moment, the stored
// Clean with AI preference stays on and the transcript is pasted as it was heard.
func TestDictationSkipsCleanupWhileAIIsUnavailable(t *testing.T) {
	for _, lostAt := range []string{"start", "stop"} {
		ctx := newContext()
		ctx.settings.choose(t, map[string]any{SettingCleanup: true})
		ext := New(Legacy{})
		ctx.ai.available = lostAt != "start"
		dictate(t, ext, ctx)
		ctx.ai.available = false
		ctx.dictation.transcript = "raw words"
		paste := pasted(t, dictate(t, ext, ctx))
		if paste.Text != "raw words" || len(ctx.ai.prompts) != 0 || !readSettings(ctx).CleanupWithAI {
			t.Fatalf("AI lost at %s: paste %q, prompts %v; want raw words, no AI call, the preference kept", lostAt, paste.Text, ctx.ai.prompts)
		}
	}
}

// unsavableContext is a context whose host cannot save any setting.
type unsavableContext struct{ fakeContext }

func (c unsavableContext) Settings() api.Settings { return unsavableSettings{c.settings} }

type unsavableSettings struct{ *fakeSettings }

func (unsavableSettings) Set(string, any) error { return errors.New("the disk is full") }
