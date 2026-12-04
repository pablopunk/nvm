package extview

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// chooseSetting opens the row's choice list and presses Enter on the choice titled choice.
func chooseSetting(t *testing.T, page *palette.View, row, choice string, host *fakeHost) {
	t.Helper()
	settingsRow(t, page, "", row).Actions[0].Run(host)
	list := host.pushed[len(host.pushed)-1]
	settingsRow(t, list, "", choice).Actions[0].Run(host)
}

// checkedChoiceSession is a settings page with one choice row whose saves pass a value check, and whose UI thread is a
// queue the test drains.
func checkedChoiceSession(st *settingStore, choices []api.SettingChoice, check func(json.RawMessage) error) (*Session, chan func()) {
	ui := make(chan func(), 4)
	deps := st.deps(fake.NewFS())
	deps.OnUI = func(fn func()) { ui <- fn }
	deps.SettingValueCheck = func(string, string) func(json.RawMessage) error { return check }
	view := api.SettingsView("Settings", api.SettingRow{ID: "mic", Kind: api.SettingRowChoice, Setting: "mic", Title: "Microphone", Choices: choices})
	return NewSession(deps, "acme.settings", view), ui
}

// A choice row checks the new value off the UI thread and saves it on the UI thread only when the check accepts it. A
// refused value is not saved and the check's reason shows.
func TestAChoiceIsCheckedOffTheUIThreadBeforeItIsSaved(t *testing.T) {
	st := &settingStore{values: map[string]json.RawMessage{"mic": json.RawMessage(`"default"`)}}
	refuse := false
	choices := []api.SettingChoice{{Value: "default", Title: "System Default"}, {Value: "usb", Title: "USB Mic"}}
	session, ui := checkedChoiceSession(st, choices, func(json.RawMessage) error {
		if refuse {
			return errors.New("the microphones cannot be listed now")
		}
		return nil
	})
	page := session.Palette()
	for _, refused := range []bool{true, false} {
		refuse = refused
		host := &fakeHost{}
		chooseSetting(t, page, "Microphone", "USB Mic", host)
		if len(st.writes) != 0 && refused {
			t.Fatal("the value was saved before its check answered")
		}
		(<-ui)()
		saved := string(st.values["mic"]) == `"usb"`
		if saved == refused || (refused && (len(host.toasts) != 1 || host.toasts[0] != "the microphones cannot be listed now")) {
			t.Fatalf("refused %t: saved %s, toasts %v; want a refused value kept out with its reason", refused, st.values["mic"], host.toasts)
		}
	}
}

// A choice row's action carries its choices, so a refresh that lists other choices is a new action, not the cached one.
func TestAChoiceActionChangesWhenItsChoicesChange(t *testing.T) {
	st := &settingStore{values: map[string]json.RawMessage{}}
	accept := func(json.RawMessage) error { return nil }
	before, _ := checkedChoiceSession(st, []api.SettingChoice{{Value: "default", Title: "System Default"}}, accept)
	after, _ := checkedChoiceSession(st, []api.SettingChoice{{Value: "default", Title: "System Default"}, {Value: "usb", Title: "USB Mic"}}, accept)
	first := settingsRow(t, before.Palette(), "", "Microphone").Actions[0]
	second := settingsRow(t, after.Palette(), "", "Microphone").Actions[0]
	first.Run, second.Run = nil, nil
	if first.Payload == second.Payload {
		t.Fatalf("payload %q both times; want the choices in the action's payload", first.Payload)
	}
}

// A newer choice supersedes a check still running for an older one: when the older check ends, its value is dropped, so
// it can never overwrite what the user chose after it.
func TestASlowCheckOfAnOlderChoiceIsDropped(t *testing.T) {
	st := &settingStore{values: map[string]json.RawMessage{"mic": json.RawMessage(`"default"`)}}
	choices := []api.SettingChoice{{Value: "default", Title: "System Default"}, {Value: "usb", Title: "USB Mic"}}
	session, ui := checkedChoiceSession(st, choices, func(json.RawMessage) error { return nil })
	page := session.Palette()
	chooseSetting(t, page, "Microphone", "USB Mic", &fakeHost{})
	chooseSetting(t, page, "Microphone", "System Default", &fakeHost{})
	(<-ui)()
	(<-ui)()
	if len(st.writes) != 1 {
		t.Fatalf("writes %v; want only the newest choice saved", st.writes)
	}
}
