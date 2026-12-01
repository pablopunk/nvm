package dictation

import (
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

func TestOnDeviceDictationStartsWithoutAnAccountOnceTheModelIsReady(t *testing.T) {
	ctx := newContext()
	ctx.dictation.available = false
	ctx.dictation.model.Status = api.DictationModelReady
	ctx.settings.choose(t, map[string]any{SettingDeviceID: "default", SettingEngine: "device"})
	dictate(t, New(Legacy{}), ctx)
	if len(ctx.dictation.starts) != 1 || ctx.dictation.starts[0].Engine != api.DictationEngineDevice {
		t.Fatalf("starts = %+v; want one dictation on the device", ctx.dictation.starts)
	}
}

func TestOnDeviceDictationWithoutItsModelStartsTheDownloadAndSaysSo(t *testing.T) {
	ctx := newContext()
	ctx.settings.choose(t, map[string]any{SettingDeviceID: "default", SettingEngine: "device"})
	dictate(t, New(Legacy{}), ctx)
	if len(ctx.dictation.starts) != 0 {
		t.Fatal("a dictation started on a model that is not downloaded")
	}
	if ctx.dictation.installs != 1 {
		t.Fatalf("installs = %d; want the download started", ctx.dictation.installs)
	}
	if last := ctx.indicators.last(); !strings.Contains(last.Subtitle, "downloading") {
		t.Fatalf("indicator = %q; want it to say the model is downloading", last.Subtitle)
	}
	dictate(t, New(Legacy{}), ctx)
	if ctx.dictation.installs != 1 {
		t.Fatalf("installs = %d; a running download was started again", ctx.dictation.installs)
	}
}

func TestTheSettingsPageOffersTheModelDownloadUntilItIsReady(t *testing.T) {
	ctx := newContext()
	if row := engineRow(api.DictationDeviceModel{Status: api.DictationModelReady}); len(row.Also) != 0 {
		t.Fatalf("engine row %+v offers a download of a ready model", row)
	}
	row := engineRow(api.DictationDeviceModel{})
	if len(row.Also) != 1 || row.Also[0].Action == nil || row.Also[0].Action.Ref.ID != refInstallModel {
		t.Fatalf("engine row %+v; want the download offered", row)
	}
	result := run(t, New(Legacy{}), ctx, refInstallModel, nil, nil)
	if ctx.dictation.installs != 1 || result.Toast == nil || !strings.Contains(result.Toast.Message, "670 MB") {
		t.Fatalf("installs = %d, toast = %+v; want the download started and announced with its size", ctx.dictation.installs, result.Toast)
	}
	if result.View == nil || result.Navigation != api.NavReplace || result.View.Refresh == nil || result.View.Refresh.Ref.ID != refRefreshSettings {
		t.Fatalf("result %+v; want the settings page kept open, refreshing while the model downloads", result)
	}
}

// With On This Device chosen and its model not ready, Retry keeps the recording and says where the model stands. The
// cloud runs only from its own Retry with Cloud action, and the device once its model is ready.
func TestHistoryRetryOnTheDeviceNeverFallsBackToTheCloud(t *testing.T) {
	ctx := newContext()
	ctx.dictation.retryText = "recovered"
	ctx.dictation.recordings = []api.SavedDictation{{ID: "dictation-a"}, {ID: "dictation-b"}}
	ctx.settings.choose(t, map[string]any{SettingDeviceID: "default", SettingEngine: "device"})
	ext := New(Legacy{})

	result := run(t, ext, ctx, refRetry, map[string]string{argID: "dictation-a"}, nil)
	if len(ctx.dictation.retryEngines) != 0 || len(ctx.dictation.deleted) != 0 {
		t.Fatalf("retry engines %v, deleted %v; want nothing retried and the recording kept", ctx.dictation.retryEngines, ctx.dictation.deleted)
	}
	if result.Toast == nil || !strings.Contains(result.Toast.Message, "downloading") || !strings.Contains(result.Toast.Message, retryOnCloudTitle) {
		t.Fatalf("toast %+v; want the model's state and the cloud action named", result.Toast)
	}
	if result.View == nil || result.Navigation != api.NavReplace {
		t.Fatalf("result %+v; want the history kept open", result)
	}
	if row := result.View.Items[0]; len(row.Actions) != 2 || row.Actions[0].Ref.ID != refRetryOnCloud {
		t.Fatalf("row actions %+v; want Retry with Cloud before Delete", row.Actions)
	}

	run(t, ext, ctx, refRetryOnCloud, map[string]string{argID: "dictation-a"}, nil)
	ctx.dictation.model.Status = api.DictationModelReady
	run(t, ext, ctx, refRetry, map[string]string{argID: "dictation-b"}, nil)
	want := []api.DictationEngine{api.DictationEngineCloud, api.DictationEngineDevice}
	if len(ctx.dictation.retryEngines) != 2 || ctx.dictation.retryEngines[0] != want[0] || ctx.dictation.retryEngines[1] != want[1] {
		t.Fatalf("retry engines = %v; want %v", ctx.dictation.retryEngines, want)
	}
}
