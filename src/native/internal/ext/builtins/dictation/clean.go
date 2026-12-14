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
// the model fails or runs past its deadline, and the transcript itself when cleaning is off.
func cleanTranscript(ctx api.Context, transcript string, enabled bool, settings Settings, screenTerms []string) cleanup.Result {
	if !enabled {
		return cleanup.Result{Text: transcript}
	}
	request := cleanup.Request{Transcript: transcript, Language: settings.Language, Terms: cleanup.NewTerms(settings.Dictionary, screenTerms)}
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
