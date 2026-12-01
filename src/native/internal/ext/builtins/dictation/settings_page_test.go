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

// Without an account that can use AI, Clean with AI shows off and only says to sign in. Drawing the page saves nothing.
func TestCleanWithAIIsOffAndCannotBeTurnedOnWithoutAnAccount(t *testing.T) {
	ctx := newContext()
	ctx.settings.choose(t, map[string]any{SettingCleanup: true})
	ctx.ai.available = false
	ext := New(Legacy{})
	row := settingsRow(t, run(t, ext, ctx, RefOpenSettings, nil, nil).View, SettingCleanup)
	if row.Kind != api.SettingRowAction || row.Setting != "" || row.Accessory != "Off" || row.Subtitle != cleanupNeedsAccount {
		t.Fatalf("row %+v; want an action row that shows off and says to sign in", row)
	}
	if !readSettings(ctx).CleanupWithAI {
		t.Fatal("drawing the settings page changed AI cleaning")
	}
	result := run(t, ext, ctx, refCleanupNeedsAccount, nil, nil)
	if result.Toast == nil || result.Toast.Message != cleanupNeedsAccount || result.Navigation != api.NavReplace {
		t.Fatalf("result %+v; want the sign-in reason with the page kept open", result)
	}
}

// Turning AI cleaning on checks the account at that moment: an account that lost AI after the page was drawn is
// refused with the reason. Turning it off always works, and a value that cannot be saved says why.
func TestTurningCleanWithAIOnChecksTheAccountNow(t *testing.T) {
	ctx := newContext()
	ext := New(Legacy{})
	drawn := settingsRow(t, run(t, ext, ctx, RefOpenSettings, nil, nil).View, SettingCleanup)
	if drawn.Action == nil || drawn.Action.Ref.ID != refToggleCleanup || drawn.Accessory != "Off" {
		t.Fatalf("row %+v; want a switch the built-in runs, showing off", drawn)
	}
	ctx.ai.available = false
	refused := run(t, ext, ctx, refToggleCleanup, nil, nil)
	if readSettings(ctx).CleanupWithAI || refused.Toast == nil || refused.Toast.Message != cleanupNeedsAccount {
		t.Fatalf("toggle without AI: saved %t, toast %+v; want it refused with the reason", readSettings(ctx).CleanupWithAI, refused.Toast)
	}
	ctx.ai.available = true
	on := run(t, ext, ctx, refToggleCleanup, nil, nil)
	if !readSettings(ctx).CleanupWithAI || settingsRow(t, on.View, SettingCleanup).Accessory != "On" {
		t.Fatalf("toggle with AI: saved %t; want it on and shown on", readSettings(ctx).CleanupWithAI)
	}
	ctx.ai.available = false
	run(t, ext, ctx, refToggleCleanup, nil, nil)
	if readSettings(ctx).CleanupWithAI {
		t.Fatal("AI cleaning could not be turned off without an account")
	}
	ctx.ai.available = true
	failing := run(t, ext, unsavableContext{ctx}, refToggleCleanup, nil, nil)
	if failing.Toast == nil || failing.Toast.Tone != "error" || !strings.Contains(failing.Toast.Message, "disk is full") {
		t.Fatalf("toast %+v; want the save failure", failing.Toast)
	}
}

// unsavableContext is a context whose host cannot save any setting.
type unsavableContext struct{ fakeContext }

func (c unsavableContext) Settings() api.Settings { return unsavableSettings{c.settings} }

type unsavableSettings struct{ *fakeSettings }

func (unsavableSettings) Set(string, any) error { return errors.New("the disk is full") }
