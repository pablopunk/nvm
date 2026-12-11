package dictation

import (
	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// The actions of the settings page that the host's rows do not run themselves.
const (
	refEditDictionary  = "edit-dictionary"
	refSaveDictionary  = "save-dictionary"
	refInstallModel    = "install-device-model"
	refRefreshSettings = "refresh-settings"
	refListMicrophones = "list-microphones"
	dictionaryHint     = "One preferred term per line"
	settingsSearchHint = "Search Dictation Settings"
	downloadRefreshMs  = 1000
)

// openSettings shows the settings page at once, with the microphones last listed. Listing them again runs after the
// first paint, and each time the page shows again, as the page's refresh; it also publishes the next microphone's title
// for the Settings page's Dictation row.
func (e Extension) openSettings(ctx api.Context) (api.Result, error) {
	return pushView(ctx, e.settingsView(ctx)), nil
}

// settingsView is the Dictation settings page, with the microphones last listed and the model and the AI state read
// now. The host draws each row over its declared setting and saves each change. Its refresh lists the microphones;
// while the model downloads, the page refreshes every second instead, so its row follows the download to the end or
// the failure, and those refreshes never list the microphones.
func (e Extension) settingsView(ctx api.Context) api.View {
	model := deviceModelOrFailure(ctx)
	settings := readSettings(ctx)
	rows := microphoneRows(e.session.lastListedMicrophones(), settings.Microphones)
	rows = append(rows, engineRow(model))
	if language, ok := languageRow(model); ok {
		rows = append(rows, language)
	}
	rows = append(rows,
		cleanupRow(),
		dictionaryRow(),
		toggleRow(SettingClipboard, "Copy Transcription to Clipboard", "clipboard", "Keep the transcription on the clipboard after pasting."),
		toggleRow(SettingScreen, "Use Screen Text", "scan-text", "Read words from the screen to fix names and terms. Off unless you turn it on."),
	)
	view := api.SettingsView(settingsTitle, rows...)
	view.Placeholder = settingsSearchHint
	view.Refresh = &api.Refresh{Immediate: true, Ref: &api.ActionRef{ID: refListMicrophones}}
	if model.Status == api.DictationModelDownloading {
		view.Refresh = &api.Refresh{IntervalMs: downloadRefreshMs, Ref: &api.ActionRef{ID: refRefreshSettings}}
	}
	return view
}

// refreshSettings is the settings page as it stands now, for the page's refresh.
func (e Extension) refreshSettings(ctx api.Context) (api.Result, error) {
	view := e.settingsView(ctx)
	return api.Result{View: &view}, nil
}

// listMicrophones lists the microphones again, saves the ones dictation has not seen, publishes the next one's title
// and answers the settings page with them.
func (e Extension) listMicrophones(ctx api.Context) (api.Result, error) {
	e.listAndLearn(ctx)
	return e.refreshSettings(ctx)
}

// deviceModelOrFailure is the on-device model's state, or a failed state that says why the host could not report it.
func deviceModelOrFailure(ctx api.Context) api.DictationDeviceModel {
	model, err := ctx.Dictation().DeviceModel()
	if err != nil {
		return api.DictationDeviceModel{Status: api.DictationModelFailed, Error: err.Error()}
	}
	return model
}

// engineRow chooses where speech becomes text and says where the on-device model's download stands. Until the model
// is downloaded, the row also offers to download it, or to retry a download that failed.
func engineRow(model api.DictationDeviceModel) api.SettingRow {
	row := api.SettingRow{ID: SettingEngine, Kind: api.SettingRowChoice, Setting: SettingEngine, Title: "Transcription",
		Subtitle: deviceModelDescription(model), Icon: "monitor", ActionTitle: "Choose Transcription", Choices: engineChoices}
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
func (e Extension) installDeviceModel(ctx api.Context) (api.Result, error) {
	toast := startDeviceModelDownload(ctx)
	result := replaceView(ctx, e.settingsView(ctx))
	result.Toast = toast
	return result, nil
}
