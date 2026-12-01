package dictation

import (
	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// The actions of the settings page that the host's rows do not run themselves.
const (
	refEditDictionary      = "edit-dictionary"
	refSaveDictionary      = "save-dictionary"
	refInstallModel        = "install-device-model"
	refRefreshSettings     = "refresh-settings"
	refCleanupNeedsAccount = "cleanup-needs-account"
	dictionaryHint         = "One preferred term per line"
	settingsSearchHint     = "Search Dictation Settings"
	cleanupNeedsAccount    = "Sign in to Nevermind to use AI cleaning."
	downloadRefreshMs      = 1000
)

// openSettings shows the settings page. Opening it also publishes the microphone's title, so the Settings page's
// Dictation row names the choice made here.
func (e Extension) openSettings(ctx api.Context) (api.Result, error) {
	publishDeviceTitle(ctx, readSettings(ctx).DeviceID)
	return pushView(ctx, settingsView(ctx)), nil
}

// settingsView is the Dictation settings page, with the microphones, the model and the AI state read now. The host
// draws each row over its declared setting and saves each change. While the model downloads, the page refreshes, so
// its row follows the download to the end or the failure.
func settingsView(ctx api.Context) api.View {
	model := deviceModelOrFailure(ctx)
	var rows []api.SettingRow
	if microphone, offered := microphoneRow(devicesOf(ctx), readSettings(ctx).DeviceID); offered {
		rows = append(rows, microphone)
	}
	rows = append(rows,
		engineRow(model),
		cleanupRow(cleanupAvailable(ctx)),
		dictionaryRow(),
		toggleRow(SettingClipboard, "Copy Transcription to Clipboard", "clipboard", "Keep the transcription on the clipboard after pasting."),
		toggleRow(SettingScreen, "Use Screen Text", "scan-text", "Read words from the screen to fix names and terms. Off unless you turn it on."),
	)
	view := api.SettingsView(settingsTitle, rows...)
	view.Placeholder = settingsSearchHint
	if model.Status == api.DictationModelDownloading {
		view.Refresh = &api.Refresh{IntervalMs: downloadRefreshMs, Ref: &api.ActionRef{ID: refRefreshSettings}}
	}
	return view
}

// refreshSettings is the settings page as it stands now, for the page's refresh.
func refreshSettings(ctx api.Context) (api.Result, error) {
	view := settingsView(ctx)
	return api.Result{View: &view}, nil
}

// deviceModelOrFailure is the on-device model's state, or a failed state that says why the host could not report it.
func deviceModelOrFailure(ctx api.Context) api.DictationDeviceModel {
	model, err := ctx.Dictation().DeviceModel()
	if err != nil {
		return api.DictationDeviceModel{Status: api.DictationModelFailed, Error: err.Error()}
	}
	return model
}

// microphoneRow steps through the system microphone and each listed one. A saved microphone that is not listed stays a
// choice, named as not connected, so the row is there to reset it to the system microphone.
func microphoneRow(devices []api.DictationDevice, savedID string) (api.SettingRow, bool) {
	choices := []api.SettingChoice{{Value: defaultDeviceID, Title: systemDefaultTitle}}
	for _, device := range devices {
		if !isDefaultDevice(device.ID) {
			choices = append(choices, api.SettingChoice{Value: device.ID, Title: device.Title})
		}
	}
	row := api.SettingRow{ID: SettingDeviceID, Kind: api.SettingRowChoice, Setting: SettingDeviceID, Title: "Microphone",
		Icon: "mic", ActionTitle: "Next Microphone"}
	if isMissingMicrophone(devices, savedID) {
		choices = append(choices, api.SettingChoice{Value: savedID, Title: missingMicrophoneTitle})
		row.Subtitle = missingMicrophoneHint
	}
	row.Choices = choices
	return row, len(choices) > 1
}

// engineRow chooses where speech becomes text and says where the on-device model's download stands. Until the model
// is downloaded, the row also offers to download it, or to retry a download that failed.
func engineRow(model api.DictationDeviceModel) api.SettingRow {
	row := api.SettingRow{ID: SettingEngine, Kind: api.SettingRowChoice, Setting: SettingEngine, Title: "Transcription",
		Subtitle: deviceModelDescription(model), Icon: "monitor", ActionTitle: "Switch", Choices: engineChoices}
	if model.Status != api.DictationModelReady && model.Status != api.DictationModelDownloading {
		install := api.Run(refInstallModel, downloadTitle(model), nil)
		row.Also = []api.SettingRow{{ID: refInstallModel, Kind: api.SettingRowAction, Title: install.Title, Action: &install}}
	}
	return row
}

func downloadTitle(model api.DictationDeviceModel) string {
	if model.Status == api.DictationModelFailed {
		return "Retry Download"
	}
	return "Download On-Device Model"
}

// cleanupRow is the AI cleaning switch. Without an account that can use AI it is shown off and cannot be turned on:
// its action only says to sign in.
func cleanupRow(available bool) api.SettingRow {
	if !available {
		signIn := api.Run(refCleanupNeedsAccount, "Sign In Required", nil)
		return api.SettingRow{ID: SettingCleanup, Kind: api.SettingRowAction, Title: "Clean with AI",
			Subtitle: cleanupNeedsAccount, Icon: "sparkles", Accessory: "Off", Action: &signIn}
	}
	return toggleRow(SettingCleanup, "Clean with AI", "sparkles",
		"Send the transcript to Fast AI to correct punctuation, grammar, and transcription errors before pasting.")
}

// cleanupAvailable reports whether the account can use AI, and saves AI cleaning off when it cannot, as the settings
// form did before the settings were declared.
func cleanupAvailable(ctx api.Context) bool {
	if aiAvailable(ctx) {
		return true
	}
	if readSettings(ctx).CleanupWithAI {
		_ = ctx.Settings().Set(SettingCleanup, false)
	}
	return false
}

// sayCleanupNeedsAccount keeps the settings page open and says why AI cleaning cannot be turned on.
func sayCleanupNeedsAccount(ctx api.Context) (api.Result, error) {
	result := replaceView(ctx, settingsView(ctx))
	result.Toast = &api.Toast{Message: cleanupNeedsAccount, Tone: "error"}
	return result, nil
}

// dictionaryRow opens the dictionary in an editor, since it is long-form text with one term per line.
func dictionaryRow() api.SettingRow {
	edit := api.Run(refEditDictionary, "Edit", nil)
	return api.SettingRow{ID: SettingDictionary, Kind: api.SettingRowAction, Title: "Custom Dictionary",
		Subtitle: "Preferred terms and spellings for AI cleanup.", Icon: "text", Action: &edit}
}

func toggleRow(setting, title, icon, subtitle string) api.SettingRow {
	return api.SettingRow{ID: setting, Kind: api.SettingRowToggle, Setting: setting, Title: title, Subtitle: subtitle,
		Icon: icon, ActionTitle: "Toggle"}
}

// editDictionary opens the dictionary in an editor. Saving stores the text as the dictionary setting.
func editDictionary(ctx api.Context) (api.Result, error) {
	view := api.EditorView("Custom Dictionary", readSettings(ctx).Dictionary, api.Run(refSaveDictionary, "Save", nil))
	view.Editor.Placeholder = dictionaryHint
	return pushView(ctx, view), nil
}

// saveDictionary stores the editor's text and goes back to the settings page.
func saveDictionary(ctx api.Context, text string) (api.Result, error) {
	if err := ctx.Settings().Set(SettingDictionary, text); err != nil {
		return api.Result{}, err
	}
	return ctx.Navigation().Pop(), nil
}

// installDeviceModel starts the on-device model's download and keeps the settings page open on the new state, which
// it then follows. A download that cannot start says why, and the page offers to retry it.
func installDeviceModel(ctx api.Context) (api.Result, error) {
	toast := startDeviceModelDownload(ctx)
	result := replaceView(ctx, settingsView(ctx))
	result.Toast = toast
	return result, nil
}
