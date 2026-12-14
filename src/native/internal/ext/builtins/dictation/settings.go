package dictation

import (
	"encoding/json"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// storageHistoryKey names the transcripts in the built-in's storage. The settings are declared, so the host keeps them.
const storageHistoryKey = "history"

// SettingDevice is the setting whose display text is the microphone's title. The Settings page shows it on its Dictation row.
const SettingDevice = "device"

// The declared settings, by the ids 1.x named them. SettingMicrophones is the microphones by priority.
const (
	SettingMicrophones = "microphones"
	SettingEngine      = "engine"
	SettingCleanup     = "cleanupWithAi"
	SettingDictionary  = "dictionary"
	SettingClipboard   = "copyToClipboard"
	SettingScreen      = "useScreenContext"
	defaultDeviceID    = "default"
)

// systemDefaultTitle names the system microphone when the host lists no title for it.
const systemDefaultTitle = "System Default"

// Settings are the dictation choices, read from the declared settings. Microphones are by priority, the system
// microphone among them.
type Settings struct {
	Microphones      []savedMicrophone
	CleanupWithAI    bool
	Dictionary       string
	CopyToClipboard  bool
	UseScreenContext bool
	Engine           api.DictationEngine
	// Language is the language the user speaks, or languageAutomatic.
	Language string
	// EngineUnreadable is why the host could not read the engine. A dictation or retry then does not run.
	EngineUnreadable error
}

var engineChoices = []api.SettingChoice{
	{Value: string(api.DictationEngineCloud), Title: "Cloud"},
	{Value: string(api.DictationEngineDevice), Title: "On This Device"},
}

// settingDefinitions declares the dictation settings with the values a new install starts with. The Dictionary is a
// string with one term per line: no declared type holds a list, and the cleanup prompt reads the lines as they are.
func settingDefinitions() []api.SettingDefinition {
	return []api.SettingDefinition{
		{ID: SettingDevice, Title: "Microphone", Type: api.SettingString},
		{ID: SettingMicrophones, Title: "Microphones", Value: jsonOf(initialMicrophones()),
			Description: `The microphones dictation has seen, by priority: it records from the first that works. "default" is the system microphone.`},
		{ID: SettingEngine, Title: "Transcription", Type: api.SettingString, Value: jsonOf(string(api.DictationEngineCloud)),
			Choices: engineChoices, Description: "Where speech becomes text: the cloud, or the free on-device model."},
		languageDefinition(),
		{ID: SettingCleanup, Title: "Clean with AI", Type: api.SettingBoolean, Value: jsonOf(false),
			Description: "Send the transcript to Fast AI to remove fillers, apply your spoken corrections and fix punctuation before pasting."},
		{ID: SettingDictionary, Title: "Custom Dictionary", Type: api.SettingString, Value: jsonOf(""),
			Description: "Preferred terms and spellings for AI cleanup, one per line."},
		{ID: SettingClipboard, Title: "Copy Transcription to Clipboard", Type: api.SettingBoolean, Value: jsonOf(false),
			Description: "Keep the transcription on the clipboard after pasting."},
		{ID: SettingScreen, Title: "Use Screen Text", Type: api.SettingBoolean, Value: jsonOf(false),
			Description: "Read words from the screen to fix names and terms."},
	}
}

func jsonOf(value any) json.RawMessage {
	raw, _ := json.Marshal(value)
	return raw
}

// A setting the host cannot read keeps its default, except the engine; see readEngine.
func readSettings(ctx api.Context) Settings {
	var settings Settings
	store := ctx.Settings()
	settings.Engine, settings.EngineUnreadable = readEngine(store)
	settings.Language = languageAutomatic
	_ = store.Get(SettingLanguage, &settings.Language)
	_ = store.Get(SettingMicrophones, &settings.Microphones)
	settings.Microphones = normalMicrophones(settings.Microphones)
	_ = store.Get(SettingCleanup, &settings.CleanupWithAI)
	_ = store.Get(SettingDictionary, &settings.Dictionary)
	_ = store.Get(SettingClipboard, &settings.CopyToClipboard)
	_ = store.Get(SettingScreen, &settings.UseScreenContext)
	return settings
}

// aiAvailable reports whether the model can answer for this account. An AI service that fails counts as unavailable.
func aiAvailable(ctx api.Context) bool {
	available, err := ctx.AI().IsAvailable()
	return err == nil && available
}
