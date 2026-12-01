package dictation

import "github.com/pablopunk/nvm/native/internal/ext/api"

const (
	cleanupDescription        = "Send the transcript to Fast AI to correct punctuation, grammar, and transcription errors before pasting."
	cleanupWaitsForSignInHint = "Takes effect after you sign in. " + cleanupDescription
)

// cleanupRow is the AI cleaning switch over its stored preference. The host draws and saves it like any toggle. Without
// an account that can use AI it still shows and saves the stored value, and says it takes effect after sign-in: a
// dictation checks the account when it starts and stops, not this row.
func cleanupRow(aiAvailableNow bool) api.SettingRow {
	row := toggleRow(SettingCleanup, "Clean with AI", "sparkles", cleanupDescription)
	if !aiAvailableNow {
		row.Subtitle = cleanupWaitsForSignInHint
	}
	return row
}

func (e Extension) settingsPageWithError(ctx api.Context, message string) api.Result {
	result := replaceView(ctx, e.settingsView(ctx))
	result.Toast = errorToast(message)
	return result
}
