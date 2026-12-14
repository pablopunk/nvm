package dictation

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"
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
	ctx.dictation.transcript = spokenTranscript
	paste = pasted(t, dictate(t, ext, ctx))
	if paste.Text != cleanedReply || !strings.Contains(ctx.ai.prompts[0], "Kubernetes") || paste.Paste.Concealed {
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

// Use Screen Text turned off while the microphone opens stops the screen read before it begins.
func TestScreenTextTurnedOffWhileTheMicrophoneOpensIsNeverRead(t *testing.T) {
	ctx := newContext()
	reads := &atomic.Int32{}
	ctx.ocr = fakeOCR{text: "Kubernetes dashboard", reads: reads}
	ctx.settings.choose(t, map[string]any{SettingCleanup: true, SettingScreen: true})
	ctx.dictation.onStart = func() { ctx.settings.choose(t, map[string]any{SettingScreen: false}) }
	ext := New(Legacy{})
	dictate(t, ext, ctx)
	ctx.dictation.transcript = spokenTranscript
	pasted(t, dictate(t, ext, ctx))
	if reads.Load() != 0 || strings.Contains(ctx.ai.prompts[0], "<screen>") {
		t.Fatalf("reads %d, prompt %q; want the screen never read", reads.Load(), ctx.ai.prompts[0])
	}
}

// Use Screen Text turned off while the transcript is on its way keeps the words already read out of the prompt.
func TestScreenTextTurnedOffWhileTranscribingLeavesThePrompt(t *testing.T) {
	ctx := newContext()
	ctx.ocr = fakeOCR{text: "Kubernetes dashboard"}
	ctx.settings.choose(t, map[string]any{SettingCleanup: true, SettingScreen: true})
	ext := New(Legacy{})
	dictate(t, ext, ctx)
	ctx.dictation.transcript = spokenTranscript
	ctx.dictation.onStop = func() { ctx.settings.choose(t, map[string]any{SettingScreen: false}) }
	if paste := pasted(t, dictate(t, ext, ctx)); paste.Text != cleanedReply {
		t.Fatalf("paste %q; want the dictation still cleaned", paste.Text)
	}
	if strings.Contains(ctx.ai.prompts[0], "Kubernetes") {
		t.Fatalf("prompt %q; want no screen words after the opt-in was turned off", ctx.ai.prompts[0])
	}
}

func TestAStoppedDictationWaitsOnlyBrieflyForAScreenReadStillRunning(t *testing.T) {
	started := time.Now()
	if terms := screenTermsIn(make(chan []string), privacyOptIns{cleanWithAI: true, screenText: true}); terms != nil {
		t.Fatalf("terms = %v, want none from a read still running", terms)
	}
	if waited := time.Since(started); waited > 2*screenWaitAtStop {
		t.Fatalf("waited %v, want at most about %v", waited, screenWaitAtStop)
	}
}
