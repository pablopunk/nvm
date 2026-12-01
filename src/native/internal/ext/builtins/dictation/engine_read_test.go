package dictation

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// engineUnreadableContext is a context whose host fails to read the Transcription setting.
type engineUnreadableContext struct{ fakeContext }

func (c engineUnreadableContext) Settings() api.Settings { return engineUnreadableSettings{c.settings} }

type engineUnreadableSettings struct{ *fakeSettings }

func (s engineUnreadableSettings) Get(id string, into any) error {
	if id == SettingEngine {
		return errors.New("the settings file is locked")
	}
	return s.fakeSettings.Get(id, into)
}

// A fresh install has no engine saved, so dictation runs on the declared default, the cloud.
func TestAnUnsetEngineDictatesOnTheCloud(t *testing.T) {
	ctx := newContext()
	dictate(t, New(Legacy{}), ctx)
	if len(ctx.dictation.starts) != 1 || ctx.dictation.starts[0].Engine != api.DictationEngineCloud {
		t.Fatalf("starts = %+v; want one dictation on the cloud", ctx.dictation.starts)
	}
}

// An engine the host cannot read never becomes the cloud: the dictation does not start and says why.
func TestAnUnreadableEngineStopsTheDictationWithAVisibleError(t *testing.T) {
	ctx := newContext()
	dictate(t, New(Legacy{}), engineUnreadableContext{ctx})
	if len(ctx.dictation.starts) != 0 {
		t.Fatalf("starts = %+v; want no dictation when the engine cannot be read", ctx.dictation.starts)
	}
	last := ctx.indicators.last()
	if last.Status != api.IndicatorError || !strings.Contains(last.Subtitle, "Transcription setting") {
		t.Fatalf("indicator %+v; want an error that names the Transcription setting", last)
	}
}

// An ordinary retry with an unreadable engine keeps the recording and says why, never retrying on the cloud.
func TestAnUnreadableEngineStopsAnOrdinaryRetryWithAVisibleError(t *testing.T) {
	ctx := newContext()
	ctx.dictation.recordings = []api.SavedDictation{{ID: "dictation-a"}}
	result := run(t, New(Legacy{}), engineUnreadableContext{ctx}, refRetry, map[string]string{argID: "dictation-a"}, nil)
	if len(ctx.dictation.retryEngines) != 0 || len(ctx.dictation.deleted) != 0 {
		t.Fatalf("retry engines %v, deleted %v; want nothing retried and the recording kept", ctx.dictation.retryEngines, ctx.dictation.deleted)
	}
	if result.Toast == nil || result.Toast.Tone != "error" || !strings.Contains(result.Toast.Message, "Transcription setting") {
		t.Fatalf("toast %+v; want an error that names the Transcription setting", result.Toast)
	}
	if result.View == nil || result.Navigation != api.NavReplace {
		t.Fatalf("result %+v; want the history kept open", result)
	}
}

// The Transcription setting holds only the two declared engines. An unknown value or JSON null stops the dictation and
// the retry with an error that names the setting, and never runs on the cloud.
func TestAnEngineThatIsNotDeclaredStopsDictationAndRetryWithAVisibleError(t *testing.T) {
	for _, stored := range []string{`"tape"`, `""`, `null`} {
		ctx := newContext()
		ctx.settings.values[SettingEngine] = json.RawMessage(stored)
		ctx.dictation.recordings = []api.SavedDictation{{ID: "dictation-a"}}
		ext := New(Legacy{})
		dictate(t, ext, ctx)
		if len(ctx.dictation.starts) != 0 {
			t.Fatalf("engine %s: starts = %+v; want no dictation", stored, ctx.dictation.starts)
		}
		if last := ctx.indicators.last(); last.Status != api.IndicatorError || !strings.Contains(last.Subtitle, "Transcription setting") {
			t.Fatalf("engine %s: indicator %+v; want an error that names the Transcription setting", stored, last)
		}
		result := run(t, ext, ctx, refRetry, map[string]string{argID: "dictation-a"}, nil)
		if len(ctx.dictation.retryEngines) != 0 || result.Toast == nil || !strings.Contains(result.Toast.Message, "Transcription setting") {
			t.Fatalf("engine %s: retried on %v, toast %+v; want no retry and the setting named", stored, ctx.dictation.retryEngines, result.Toast)
		}
	}
}

// The declared engines read as themselves; an absent key reads as the declared default, the cloud.
func TestTheDeclaredEnginesAndAnAbsentKeyRead(t *testing.T) {
	for stored, want := range map[string]api.DictationEngine{`"cloud"`: api.DictationEngineCloud, `"device"`: api.DictationEngineDevice, "": api.DictationEngineCloud} {
		ctx := newContext()
		if stored != "" {
			ctx.settings.values[SettingEngine] = json.RawMessage(stored)
		}
		if got, err := readEngine(ctx.settings); err != nil || got != want {
			t.Fatalf("engine %q: readEngine = %q, %v; want %q", stored, got, err, want)
		}
	}
}

// A download that completes before its state is read again says the model is downloaded, not that it never started.
func TestADownloadThatCompletesAtOnceSaysTheModelIsDownloaded(t *testing.T) {
	ctx := newContext()
	ctx.dictation.model.Status = api.DictationModelReady
	if toast := downloadStartedToast(ctx, 670e6); toast.Tone == "error" || toast.Message != "The on-device model is downloaded" {
		t.Fatalf("toast %+v; want the model downloaded", toast)
	}
}
