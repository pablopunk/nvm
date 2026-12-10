package dictation

import (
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
	if opened.Refresh == nil || opened.Refresh.IntervalMs != 0 {
		t.Fatal("the page refreshes on a timer with no download running")
	}
	downloading := run(t, ext, ctx, refInstallModel, nil, nil).View
	if downloading.Refresh == nil || len(settingsRow(t, downloading, SettingEngine).Also) != 0 {
		t.Fatalf("page %+v; want it refreshing with no second download offered", downloading)
	}
	ctx.dictation.model = api.DictationDeviceModel{Status: api.DictationModelFailed, Error: "connection reset"}
	failed := run(t, ext, ctx, refRefreshSettings, nil, nil)
	if failed.View == nil || failed.Navigation != "" || failed.View.Refresh == nil || failed.View.Refresh.IntervalMs != 0 {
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
	if row.Subtitle != cleanupDescription {
		t.Fatalf("subtitle %q; want the account-independent description", row.Subtitle)
	}
	if !readSettings(ctx).CleanupWithAI {
		t.Fatal("drawing the settings page changed AI cleaning")
	}
	ctx.ai.available = true
	signedIn := settingsRow(t, run(t, ext, ctx, RefOpenSettings, nil, nil).View, SettingCleanup)
	if signedIn.Subtitle != row.Subtitle {
		t.Fatalf("subtitle %q; want the same text whatever the account", signedIn.Subtitle)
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
