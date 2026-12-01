package dictation

import "github.com/pablopunk/nvm/native/internal/ext/api"

// cleanupRow is the AI cleaning switch. The built-in runs it, not the host, so turning it on checks the account at that
// moment. Without an account that can use AI it shows off, since a dictation would not clean, and its action only says to
// sign in. Drawing the row never saves anything.
func cleanupRow(available, on bool) api.SettingRow {
	row := api.SettingRow{ID: SettingCleanup, Kind: api.SettingRowAction, Title: "Clean with AI", Icon: "sparkles",
		Subtitle: "Send the transcript to Fast AI to correct punctuation, grammar, and transcription errors before pasting."}
	if !available {
		signIn := api.Run(refCleanupNeedsAccount, "Sign In Required", nil)
		row.Subtitle, row.Accessory, row.Action = cleanupNeedsAccount, "Off", &signIn
		return row
	}
	toggle := api.Run(refToggleCleanup, "Toggle", nil)
	row.Accessory, row.Action = onOffText(on), &toggle
	return row
}

func onOffText(on bool) string {
	if on {
		return "On"
	}
	return "Off"
}

// toggleCleanup turns AI cleaning off, or on when the account can use AI now, and keeps the settings page open on the
// new value. A change that is refused or cannot be saved says why.
func toggleCleanup(ctx api.Context) (api.Result, error) {
	turnOn := !readSettings(ctx).CleanupWithAI
	if turnOn && !aiAvailable(ctx) {
		return settingsPageWithError(ctx, cleanupNeedsAccount), nil
	}
	if err := ctx.Settings().Set(SettingCleanup, turnOn); err != nil {
		return settingsPageWithError(ctx, "AI cleaning was not saved: "+err.Error()), nil
	}
	return replaceView(ctx, settingsView(ctx)), nil
}

// sayCleanupNeedsAccount keeps the settings page open and says why AI cleaning cannot be turned on.
func sayCleanupNeedsAccount(ctx api.Context) (api.Result, error) {
	return settingsPageWithError(ctx, cleanupNeedsAccount), nil
}

func settingsPageWithError(ctx api.Context, message string) api.Result {
	result := replaceView(ctx, settingsView(ctx))
	result.Toast = errorToast(message)
	return result
}
