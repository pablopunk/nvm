package dictation

import (
	"slices"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// SettingLanguage is the language the user speaks, for the on-device model. languageAutomatic lets the model detect it.
const (
	SettingLanguage   = "language"
	languageAutomatic = "auto"
)

const languageDescription = "The language you speak, for On This Device transcription. Automatic detects it, " +
	"but is less accurate on short dictations."

// languageDefinition declares the language setting. Its choices are the languages the host's model lists, which the
// row offers, so the definition declares none.
func languageDefinition() api.SettingDefinition {
	return api.SettingDefinition{ID: SettingLanguage, Title: "Language", Type: api.SettingString,
		Value: jsonOf(languageAutomatic), Description: languageDescription}
}

// languageRow chooses Automatic or one of the languages the on-device model lists. A model that lists none has no row.
func languageRow(model api.DictationDeviceModel) (api.SettingRow, bool) {
	if len(model.Languages) == 0 {
		return api.SettingRow{}, false
	}
	choices := []api.SettingChoice{{Value: languageAutomatic, Title: "Automatic"}}
	for _, language := range model.Languages {
		choices = append(choices, api.SettingChoice{Value: language.Code, Title: language.Title})
	}
	return api.SettingRow{ID: SettingLanguage, Kind: api.SettingRowChoice, Setting: SettingLanguage, Title: "Language",
		Subtitle: languageDescription, Icon: "globe", ActionTitle: "Choose Language", Choices: choices}, true
}

// deviceLanguage is the language a dictation on the device names: the stored one when the model lists it, or empty,
// which lets the model detect it.
func deviceLanguage(stored string, model api.DictationDeviceModel) string {
	listed := slices.ContainsFunc(model.Languages, func(language api.DictationLanguage) bool { return language.Code == stored })
	if !listed {
		return ""
	}
	return stored
}
