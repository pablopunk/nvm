package dictation

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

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
	opened := run(t, ext, ctx, RefOpenSettings, nil, nil).View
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

// A saved microphone that is not connected keeps the Microphone row, with System Default to reset it, even when the
// host lists no microphone.
func TestASavedMicrophoneThatIsNotConnectedKeepsTheRowToResetIt(t *testing.T) {
	ctx := newContext()
	ctx.dictation.devices = nil
	ctx.settings.choose(t, map[string]any{SettingDeviceID: "mic-gone"})
	row := settingsRow(t, run(t, New(Legacy{}), ctx, RefOpenSettings, nil, nil).View, SettingDeviceID)
	want := []api.SettingChoice{{Value: defaultDeviceID, Title: systemDefaultTitle}, {Value: "mic-gone", Title: missingMicrophoneTitle}}
	if len(row.Choices) != 2 || row.Choices[0] != want[0] || row.Choices[1] != want[1] || row.Subtitle != missingMicrophoneHint {
		t.Fatalf("row %+v; want System Default and the missing microphone, with the reset hint", row)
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
	if err := unlisted(json.RawMessage(`"mic-gone"`)); err != nil {
		t.Fatalf("check with no device list = %v; want it accepted, since it cannot be checked", err)
	}
}

// Without an account that can use AI, Clean with AI shows off, saves off, and only says to sign in.
func TestCleanWithAIIsOffAndCannotBeTurnedOnWithoutAnAccount(t *testing.T) {
	ctx := newContext()
	ctx.settings.choose(t, map[string]any{SettingCleanup: true})
	ctx.ai.available = false
	ext := New(Legacy{})
	row := settingsRow(t, run(t, ext, ctx, RefOpenSettings, nil, nil).View, SettingCleanup)
	if row.Kind != api.SettingRowAction || row.Setting != "" || row.Accessory != "Off" || row.Subtitle != cleanupNeedsAccount {
		t.Fatalf("row %+v; want an action row that shows off and says to sign in", row)
	}
	if readSettings(ctx).CleanupWithAI {
		t.Fatal("AI cleaning stayed saved on without an account")
	}
	result := run(t, ext, ctx, refCleanupNeedsAccount, nil, nil)
	if result.Toast == nil || result.Toast.Message != cleanupNeedsAccount || result.Navigation != api.NavReplace {
		t.Fatalf("result %+v; want the sign-in reason with the page kept open", result)
	}
}
