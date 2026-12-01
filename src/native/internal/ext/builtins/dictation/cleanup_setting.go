package dictation

import "github.com/pablopunk/nvm/native/internal/ext/api"

const cleanupDescription = "Send the transcript to Fast AI to correct punctuation, grammar, and transcription errors " +
	"before pasting. Needs an account that can use AI."

// cleanupRow is the AI cleaning switch over its stored preference. The host draws and saves it like any toggle. Its text
// does not depend on the account, so it never goes stale while the page is open: a dictation checks the account when it
// starts and stops, not this row.
func cleanupRow() api.SettingRow {
	return toggleRow(SettingCleanup, "Clean with AI", "sparkles", cleanupDescription)
}

func (e Extension) settingsPageWithError(ctx api.Context, message string) api.Result {
	result := replaceView(ctx, e.settingsView(ctx))
	result.Toast = errorToast(message)
	return result
}
