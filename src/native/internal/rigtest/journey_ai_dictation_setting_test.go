//go:build rig

package rigtest

import "testing"

const (
	aiDictationQuestion      = "Change “Copy Transcription to Clipboard” in Dictation from off to on"
	aiDictationChanged       = "DICTATION-CLIPBOARD-ON-MARK"
	aiDictationScreenRefused = "DICTATION-SCREEN-REFUSED-MARK"
	aiDictationCloudRefused  = "DICTATION-ENGINE-REFUSED-MARK"
	clipboardSettingTitle    = "Copy Transcription to Clipboard"
	dictationSettingsHint    = "Search Dictation Settings"
)

// TestJourneyAIProgramChangesADictationSetting: Dictation's settings are declared, so Preferences().Set reaches them.
// The approval row asks to keep transcripts on the clipboard and Enter allows it. Screen text sends data off the
// device, so turning it on is refused before anyone is asked, as is moving transcription to the cloud. The Dictation
// settings page, opened from the Settings page, then shows the clipboard switch on.
func TestJourneyAIProgramChangesADictationSetting(t *testing.T) {
	app, fake := launchSignedInWithScript(t, "", scriptOf(
		programTurn(t, "call_dictation_clipboard", setDictationProgram("copyToClipboard", "true"), aiDictationChanged),
		programTurn(t, "call_dictation_screen", setDictationProgram("useScreenContext", "true"), aiDictationScreenRefused),
		programTurn(t, "call_dictation_engine", setDictationProgram("engine", `"cloud"`), aiDictationCloudRefused),
	))

	askFirstQuestion(t, app, "Keep my dictations on the clipboard")
	waitForApproval(t, app, aiDictationQuestion)
	shoot(t, app, "ai-dictation-1-asks")
	allowApproval(t, app)
	waitForTurnEnd(t, app, aiDictationChanged)
	modelReceived(t, fake, "(the user allowed it)")

	askFollowUp(t, app, "Also read my screen while I dictate")
	waitForTurnEnd(t, app, aiDictationScreenRefused)
	modelReceived(t, fake, "only the user changes it, in Dictation Settings")

	askFollowUp(t, app, "Now transcribe in the cloud")
	waitForTurnEnd(t, app, aiDictationCloudRefused)
	modelReceived(t, fake, "the cloud receives the user's recordings")

	openRootCommand(t, app, "Settings", "Search Settings")
	must(t, app.Type("Dictation"))
	waitForRow(t, app, "Dictation", elementWait)
	must(t, app.Key("Return"))
	_, err := app.WaitFor(dictationSettingsHint, elementWait)
	must(t, err)
	waitForRow(t, app, clipboardSettingTitle, elementWait)
	shoot(t, app, "ai-dictation-2-settings-page")
	must(t, app.Type("Copy"))
	waitForRow(t, app, clipboardSettingTitle, elementWait)
	_, err = app.WaitFor("On", elementWait)
	must(t, err)
	shoot(t, app, "ai-dictation-3-copy-to-clipboard-is-on")
}

// setDictationProgram sets one of Dictation's declared settings to the JSON value, by its ids.
func setDictationProgram(setting, value string) string {
	return "_, err := ctx.Preferences().Set(\"nevermind.dictation\", \"" + setting + "\", " + value + ")\nreturn nil, err"
}
