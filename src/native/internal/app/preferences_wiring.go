package app

import (
	"encoding/json"
	"maps"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	dictbuiltin "github.com/pablopunk/nvm/native/internal/ext/builtins/dictation"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/settings"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
	"github.com/pablopunk/nvm/native/internal/ext/services"
	"github.com/pablopunk/nvm/native/internal/palette"
)

// extensionPreferenceEditor reads and changes every extension's declared settings for extensions and conversation
// programs. Saves run on the UI thread, which owns the Settings page's values; reads never wait for it.
func (p *App) extensionPreferenceEditor() services.PreferenceEditor {
	editor := manager.NewPreferenceEditor(p.preferenceSource, p.onUI, p.preferenceChanged, settingsChangedOnlyOnTheirPage())
	return editor.WithValueChecks(p.preferenceValueChecks())
}

// preferenceValueChecks refuse the values a declaration cannot: a Dictation microphone that is not connected.
func (p *App) preferenceValueChecks() map[api.SettingRef]func(json.RawMessage) error {
	microphone := api.SettingRef{Extension: dictbuiltin.ID, Setting: dictbuiltin.SettingDeviceID}
	return map[api.SettingRef]func(json.RawMessage) error{
		microphone: dictbuiltin.MicrophoneChoiceCheck(p.dictationEngine().Devices),
	}
}

// settingValueCheck runs the same value checks as Preferences for a settings row's save, such as an explicit
// microphone id, which must be one the host lists now. The settings page runs it off the UI thread.
func (p *App) settingValueCheck() func(extID, key string) func(json.RawMessage) error {
	checks := p.preferenceValueChecks()
	return func(extID, key string) func(json.RawMessage) error {
		return checks[api.SettingRef{Extension: extID, Setting: key}]
	}
}

// settingsChangedOnlyOnTheirPage are the settings Preferences refuses to change: the ones a key recorder sets, and the
// privacy opt-ins only the user may turn on.
func settingsChangedOnlyOnTheirPage() map[api.SettingRef]string {
	refused := settings.RecordedElsewhere()
	maps.Copy(refused, dictbuiltin.ChangedOnlyInDictationSettings())
	return refused
}

// preferenceSource is the extension manager, or nil before the extensions start. The nil is an untyped nil interface.
func (p *App) preferenceSource() manager.PreferenceSource {
	if m := p.extensionManager(); m != nil {
		return m
	}
	return nil
}

// preferenceChanged drops the root rows of the extension whose setting changed and runs the visible Settings page or
// page of that extension again, so they show the new value. It runs on the UI thread.
func (p *App) preferenceChanged(extensionID string) {
	p.forgetRootRowsOf(extensionID)
	if p.Palette == nil {
		return
	}
	p.RefreshTop(func(v *palette.View) bool {
		return v.ExtensionID == extensionID || v.ExtensionID == settings.ID
	})
}
