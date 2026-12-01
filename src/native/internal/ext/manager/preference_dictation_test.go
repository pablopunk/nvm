package manager

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	dictbuiltin "github.com/pablopunk/nvm/native/internal/ext/builtins/dictation"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/ext/services"
)

// TestPreferencesListAndChangeTheDictationSettings runs the preference editor over the real Dictation built-in: its
// declared settings are listed, the published microphone title is not, an engine it does not declare is refused, and
// keeping transcripts on the clipboard is saved.
func TestPreferencesListAndChangeTheDictationSettings(t *testing.T) {
	h := newHarness(t, func(opts *Options) { opts.BuiltIns = []api.Extension{dictbuiltin.New(dictbuiltin.Legacy{})} })
	h.waitRunning(dictbuiltin.ID)
	editor := NewPreferenceEditor(func() PreferenceSource { return h.m }, runAtOnce, nil, nil)

	records, err := editor.List(context.Background(), "dictation")
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, record := range records {
		listed[record.ID] = true
	}
	for _, id := range []string{dictbuiltin.SettingDeviceID, dictbuiltin.SettingEngine, dictbuiltin.SettingCleanup,
		dictbuiltin.SettingDictionary, dictbuiltin.SettingClipboard, dictbuiltin.SettingScreen} {
		if !listed[id] {
			t.Errorf("List(dictation) left out %q: %+v", id, records)
		}
	}
	if listed[dictbuiltin.SettingDevice] {
		t.Errorf("List(dictation) listed the published microphone title")
	}

	_, err = editor.Plan(context.Background(), dictbuiltin.ID, dictbuiltin.SettingEngine, json.RawMessage(`"whisper"`))
	if !errors.Is(err, api.ErrInvalidInput) || !strings.Contains(err.Error(), "accepts only") {
		t.Fatalf("plan of an unknown engine: %v; want it refused", err)
	}

	if _, err := editor.Set(context.Background(), dictbuiltin.ID, dictbuiltin.SettingClipboard, json.RawMessage(`true`), ""); err != nil {
		t.Fatalf("keeping transcripts on the clipboard: %v", err)
	}
	if value, err := h.m.SettingValue(dictbuiltin.ID, dictbuiltin.SettingClipboard); err != nil || string(value) != "true" {
		t.Fatalf("copy to clipboard = %s, %v; want it saved on", value, err)
	}
}

// TestNoExtensionOrAIProgramTurnsOnASettingThatSendsDataOut: AI cleanup and screen text send the user's words off the
// device, and the cloud engine sends their recordings, so Preferences refuses all three on both paths. An extension with preferences.write gets the refusal from its
// service call, an AI program gets it from the plan before anyone is asked, and neither is listed or saved.
func TestNoExtensionOrAIProgramTurnsOnASettingThatSendsDataOut(t *testing.T) {
	h := newHarness(t, func(opts *Options) { opts.BuiltIns = []api.Extension{dictbuiltin.New(dictbuiltin.Legacy{})} })
	h.waitRunning(dictbuiltin.ID)
	editor := NewPreferenceEditor(func() PreferenceSource { return h.m }, runAtOnce, nil, dictbuiltin.ChangedOnlyInDictationSettings())
	writer := services.New(services.Deps{Preferences: editor}, api.Manifest{APIVersion: "1.0",
		Identity:     api.Identity{ID: "acme.writer", Title: "Writer"},
		Capabilities: []api.Capability{api.CapabilityPreferences, api.CapabilityPreferencesWrite}})

	if err := h.m.WriteSetting(dictbuiltin.ID, dictbuiltin.SettingEngine, "device"); err != nil {
		t.Fatal(err)
	}
	unchanged := map[string]string{dictbuiltin.SettingCleanup: "false", dictbuiltin.SettingScreen: "false", dictbuiltin.SettingEngine: `"device"`}
	for setting, saved := range unchanged {
		_, err := editor.Plan(context.Background(), dictbuiltin.ID, setting, json.RawMessage(`true`))
		if !errors.Is(err, api.ErrInvalidInput) || !strings.Contains(err.Error(), "Dictation Settings") {
			t.Errorf("AI plan to turn %s on: %v; want it refused before asking", setting, err)
		}
		reply := setPreferenceAsExtension(writer, setting)
		if reply.Failure == nil || !strings.Contains(reply.Failure.Message, "Dictation Settings") {
			t.Errorf("extension turning %s on: %+v; want it refused", setting, reply)
		}
		if value, err := h.m.SettingValue(dictbuiltin.ID, setting); err != nil || string(value) != saved {
			t.Errorf("%s = %s, %v; want it still %s", setting, value, err, saved)
		}
	}
	records, err := editor.List(context.Background(), "dictation")
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range records {
		if _, refused := unchanged[record.ID]; refused {
			t.Errorf("List(dictation) offered %q, which Preferences cannot change", record.ID)
		}
	}
}

// setPreferenceAsExtension turns the Dictation setting on from a palette run of the extension the handler serves.
func setPreferenceAsExtension(handler *services.Handler, setting string) protocol.ServiceReply {
	args, _ := json.Marshal(protocol.PreferenceArgs{ExtensionID: dictbuiltin.ID, SettingID: setting, Value: json.RawMessage(`true`)})
	ctx := protocol.WithRequestMethod(context.Background(), protocol.MethodRun)
	return handler.Serve(ctx, protocol.ServiceCall{CallID: 1, Service: protocol.ServicePreferences, Op: protocol.OpSet, Args: args})
}

// A Preferences change of the microphone must name one that is connected, or "default".
func TestPreferencesRefuseAMicrophoneThatIsNotConnected(t *testing.T) {
	h := newHarness(t, func(opts *Options) { opts.BuiltIns = []api.Extension{dictbuiltin.New(dictbuiltin.Legacy{})} })
	h.waitRunning(dictbuiltin.ID)
	connected := func() ([]api.DictationDevice, error) {
		return []api.DictationDevice{{ID: "mic-1", Title: "USB Mic"}}, nil
	}
	editor := NewPreferenceEditor(func() PreferenceSource { return h.m }, runAtOnce, nil, nil).WithValueChecks(
		map[api.SettingRef]func(json.RawMessage) error{
			{Extension: dictbuiltin.ID, Setting: dictbuiltin.SettingDeviceID}: dictbuiltin.MicrophoneChoiceCheck(connected),
		})

	if _, err := editor.Plan(context.Background(), dictbuiltin.ID, dictbuiltin.SettingDeviceID, json.RawMessage(`"mic-gone"`)); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("plan of a missing microphone: %v; want it refused", err)
	}
	if _, err := editor.Set(context.Background(), dictbuiltin.ID, dictbuiltin.SettingDeviceID, json.RawMessage(`"mic-gone"`), ""); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("set of a missing microphone: %v; want it refused", err)
	}
	if _, err := editor.Set(context.Background(), dictbuiltin.ID, dictbuiltin.SettingDeviceID, json.RawMessage(`"mic-1"`), ""); err != nil {
		t.Fatalf("set of a connected microphone: %v", err)
	}
}
