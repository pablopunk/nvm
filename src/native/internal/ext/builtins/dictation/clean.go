package dictation

import (
	"context"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/dictation/cleanup"
)

// screenReadTimeout bounds the reading of the screen words, so the cleanup never waits long for them.
const screenReadTimeout = 2 * time.Second

// cleanTranscript returns the transcript as the fast model corrects it when cleaning is on, the tidied transcript when
// the model fails or runs past its deadline, and the transcript itself when cleaning is off. The opt-ins are read once
// more right before the request leaves, so one turned off while the dictation stopped still applies.
func cleanTranscript(ctx api.Context, transcript string, optIns privacyOptIns, settings Settings, screenTerms []string) cleanup.Result {
	if !optIns.cleanWithAI {
		return cleanup.Result{Text: transcript}
	}
	request := cleanup.Request{Transcript: transcript, Terms: cleanup.NewTerms(settings.Dictionary, screenTerms),
		Consent: func() (clean, screen bool) {
			now := optInsStillOn(ctx, optIns)
			return now.cleanWithAI, now.screenText
		}}
	return cleanup.Clean(ctx.Std(), fastCompleter(ctx), request, cleanupWarning(ctx))
}

// fastCompleter answers one prompt on the fast tier, with the cleanup's system instruction.
func fastCompleter(ctx api.Context) cleanup.Completer {
	return func(_ context.Context, system, user string) (string, error) {
		return ctx.AI().Ask(user, api.AIOptions{Model: api.ModelFast, System: system})
	}
}

// cleanupWarning logs why a transcript was pasted only tidied.
func cleanupWarning(ctx api.Context) func(error) {
	return func(err error) {
		ctx.Logs().Log(api.LogWarn, "Dictation AI cleanup failed", map[string]string{"message": err.Error()})
	}
}

// readScreenTerms reads the words on screen that the cleanup may need to spell as they appear.
func readScreenTerms(ctx api.Context) []string {
	result, err := ctx.OCR().Screen(api.OCROptions{TimeoutMs: screenReadTimeout.Milliseconds()})
	if err != nil {
		ctx.Logs().Log(api.LogWarn, "Dictation screen context unavailable", map[string]string{"message": err.Error()})
		return nil
	}
	return cleanup.ExtractScreenTerms(result.Text)
}
