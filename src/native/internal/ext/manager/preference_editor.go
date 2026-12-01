package manager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// PreferenceSource is what the preference editor reads and writes. *Manager implements it.
type PreferenceSource interface {
	DeclaredPreferences() []ExtensionPreferences
	SettingValue(id, key string) (json.RawMessage, error)
	SaveSettingForUser(id, key string, value json.RawMessage) error
}

var (
	errPreferencesUnavailable = fmt.Errorf("preferences cannot be read before the extensions start: %w", api.ErrNotAvailable)
	// errPreferenceMoved refuses a change prepared on an older value, such as one the user changed while a question
	// waited.
	errPreferenceMoved = fmt.Errorf("the setting changed since this change was prepared; nothing changed: %w", api.ErrInvalidInput)
)

// PreferenceEditor reads and changes the declared settings of every extension for the user, as services.PreferenceEditor
// says. Reads run on the caller's goroutine and never wait for the UI thread. A save runs on the UI thread through onUI,
// because a built-in's host store, such as the Settings page's, changes state only that thread touches.
type PreferenceEditor struct {
	source      func() PreferenceSource
	onUI        func(func())
	afterChange func(extensionID string)
	// changedOnlyOnTheirPage names the settings only their own page changes, such as a shortcut a key recorder sets or
	// a privacy opt-in only the user may turn on, with where to change each one instead.
	changedOnlyOnTheirPage map[api.SettingRef]string
	// valueChecks refuse values the declaration cannot, such as a microphone that is not connected. They run on the
	// caller's goroutine, never on the UI thread, since they may ask the OS.
	valueChecks map[api.SettingRef]func(json.RawMessage) error
}

// NewPreferenceEditor returns the editor over source, which returns nil until the extensions start. afterChange, when
// set, runs on the UI thread after a value was saved, so the app can redraw what shows it.
func NewPreferenceEditor(source func() PreferenceSource, onUI func(func()), afterChange func(extensionID string),
	changedOnlyOnTheirPage map[api.SettingRef]string) PreferenceEditor {
	return PreferenceEditor{source: source, onUI: onUI, afterChange: afterChange, changedOnlyOnTheirPage: changedOnlyOnTheirPage}
}

// WithValueChecks returns the editor that also refuses the values checks reject, by setting.
func (e PreferenceEditor) WithValueChecks(checks map[api.SettingRef]func(json.RawMessage) error) PreferenceEditor {
	e.valueChecks = checks
	return e
}

// List returns the settings that match every word of query, as they are now.
func (e PreferenceEditor) List(ctx context.Context, query string) ([]api.PreferenceRecord, error) {
	source, err := e.startedSource(ctx)
	if err != nil {
		return nil, err
	}
	return matchingRecords(e.records(source), query), nil
}

// Plan prepares saving value as the setting, against its value now, and saves nothing.
func (e PreferenceEditor) Plan(ctx context.Context, extensionID, settingID string, value json.RawMessage) (protocol.PreferenceChange, error) {
	source, err := e.startedSource(ctx)
	if err != nil {
		return protocol.PreferenceChange{}, err
	}
	change, err := e.planOn(source, extensionID, settingID, value)
	if err == nil {
		err = e.checkValue(extensionID, settingID, value)
	}
	return change, err
}

// Set saves value as the setting and returns the setting as saved. A non-empty expect refuses the change when the value
// moved since that revision.
func (e PreferenceEditor) Set(ctx context.Context, extensionID, settingID string, value json.RawMessage, expect string) (api.PreferenceRecord, error) {
	if err := e.checkValue(extensionID, settingID, value); err != nil {
		return api.PreferenceRecord{}, err
	}
	var saved api.PreferenceRecord
	err := e.saveOnUIThread(ctx, func(source PreferenceSource) error {
		change, err := e.planOn(source, extensionID, settingID, value)
		if expect != "" && change.Revision != "" && change.Revision != expect {
			return errPreferenceMoved
		}
		if err != nil {
			return err
		}
		if err := source.SaveSettingForUser(extensionID, settingID, value); err != nil {
			return preferenceRefusal(err)
		}
		if e.afterChange != nil {
			e.afterChange(extensionID)
		}
		saved = change.Current
		saved.Value = e.valueNow(source, saved, value)
		return nil
	})
	return saved, err
}

// checkValue runs the setting's value check, when it has one, and marks a refusal as invalid input.
func (e PreferenceEditor) checkValue(extensionID, settingID string, value json.RawMessage) error {
	check := e.valueChecks[api.SettingRef{Extension: extensionID, Setting: settingID}]
	if check == nil {
		return nil
	}
	return preferenceRefusal(check(value))
}

// startedSource is the source once the extensions started, unless ctx already ended.
func (e PreferenceEditor) startedSource(ctx context.Context) (PreferenceSource, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	source := e.source()
	if source == nil {
		return nil, errPreferencesUnavailable
	}
	return source, nil
}

// saveOnUIThread runs save on the UI thread with the source, and waits for it; see platform.CallOnUI. Its caller must
// not be the UI thread, which would wait for itself: saves come only from extension and program service calls.
func (e PreferenceEditor) saveOnUIThread(ctx context.Context, save func(PreferenceSource) error) error {
	return platform.CallOnUI(ctx, e.onUI, func() error {
		source := e.source()
		if source == nil {
			return errPreferencesUnavailable
		}
		return save(source)
	})
}

// valueNow is the setting's value as stored after a save, or the saved value when it cannot be read back.
func (e PreferenceEditor) valueNow(source PreferenceSource, record api.PreferenceRecord, saved json.RawMessage) json.RawMessage {
	if value, err := source.SettingValue(record.ExtensionID, record.ID); err == nil {
		return value
	}
	return saved
}

// preferenceRefusal marks a save the extension's services refused as invalid input, so the caller reads its reason.
func preferenceRefusal(err error) error {
	if err == nil || errors.Is(err, api.ErrInvalidInput) || errors.Is(err, api.ErrNotAvailable) {
		return err
	}
	return fmt.Errorf("%w: %w", err, api.ErrInvalidInput)
}
