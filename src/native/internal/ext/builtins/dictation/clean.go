package dictation

import (
	"context"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/dictation/cleanup"
)

// screenReadTimeout bounds the reading of the screen words, so the cleanup never waits long for them.
const screenReadTimeout = 2 * time.Second

// fastCleanupOptions are the model options of the cleanup, which the recording warms when it starts.
var fastCleanupOptions = api.AIOptions{Model: api.ModelFast, System: cleanup.System}

// cleanTranscript returns the transcript as the fast model corrects it when cleaning is on, and the transcript as heard
// when cleaning is off or the model fails or runs past its deadline. The opt-ins are read once more right before the
// request leaves, after the route is ready, so one turned off while the dictation stopped still applies.
func cleanTranscript(ctx api.Context, transcript string, optIns privacyOptIns, settings Settings, screenTerms []string) cleanup.Result {
	if !optIns.cleanWithAI {
		return cleanup.Result{Text: transcript}
	}
	request := cleanup.Request{Transcript: transcript, Terms: cleanup.NewTerms(settings.Dictionary, screenTerms),
		Ready: func() error { return ctx.AI().Prepare(fastCleanupOptions) },
		Consent: func() (clean, screen bool) {
			now := optInsStillOn(ctx, optIns)
			return now.cleanWithAI, now.screenText
		}}
	return cleanup.Clean(ctx.Std(), fastCompleter(ctx), request, cleanupWarning(ctx))
}

// fastCompleter answers one prompt on the fast tier, with the cleanup's system instruction.
func fastCompleter(ctx api.Context) cleanup.Completer {
	return func(_ context.Context, system, user string) (string, error) {
		options := fastCleanupOptions
		options.System = system
		return ctx.AI().Ask(user, options)
	}
}

// cleanupWarning logs why a transcript was pasted as heard.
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
