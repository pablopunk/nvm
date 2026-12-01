package dictation

import (
	"strings"
	"testing"
)

// An opt-in turned on while the microphone records waits for the next dictation: nothing the user did not agree to at
// the start leaves the device.
func TestAnOptInTurnedOnMidRecordingWaitsForTheNextDictation(t *testing.T) {
	ctx := newContext()
	ctx.ocr = fakeOCR{text: "Kubernetes dashboard"}
	ext := New(Legacy{})
	dictate(t, ext, ctx)
	ctx.settings.choose(t, map[string]any{SettingCleanup: true, SettingScreen: true, SettingClipboard: true})
	ctx.dictation.transcript = "raw words"
	paste := pasted(t, dictate(t, ext, ctx))
	if paste.Text != "raw words" || len(ctx.ai.prompts) != 0 {
		t.Fatalf("paste %q, prompts %v; want the raw words and no AI call", paste.Text, ctx.ai.prompts)
	}
	if !paste.Paste.Concealed || !paste.Paste.RestoreClipboard {
		t.Fatalf("paste options %+v; want the clipboard restored", paste.Paste)
	}

	dictate(t, ext, ctx)
	ctx.dictation.transcript = "open the dashboard"
	paste = pasted(t, dictate(t, ext, ctx))
	if paste.Text != "Cleaned." || !strings.Contains(ctx.ai.prompts[0], "Kubernetes") || paste.Paste.Concealed {
		t.Fatalf("paste %+v, prompts %v; want the next dictation cleaned with screen words and kept", paste, ctx.ai.prompts)
	}
}

// An opt-in turned off while the microphone records applies at once.
func TestAnOptInTurnedOffMidRecordingAppliesAtOnce(t *testing.T) {
	ctx := newContext()
	ctx.ocr = fakeOCR{text: "Kubernetes dashboard"}
	ctx.settings.choose(t, map[string]any{SettingCleanup: true, SettingScreen: true, SettingClipboard: true})
	ext := New(Legacy{})
	dictate(t, ext, ctx)
	ctx.settings.choose(t, map[string]any{SettingCleanup: false, SettingClipboard: false})
	ctx.dictation.transcript = "raw words"
	paste := pasted(t, dictate(t, ext, ctx))
	if paste.Text != "raw words" || len(ctx.ai.prompts) != 0 {
		t.Fatalf("paste %q, prompts %v; want the raw words and no AI call", paste.Text, ctx.ai.prompts)
	}
	if !paste.Paste.Concealed || !paste.Paste.RestoreClipboard {
		t.Fatalf("paste options %+v; want the clipboard restored", paste.Paste)
	}
}
