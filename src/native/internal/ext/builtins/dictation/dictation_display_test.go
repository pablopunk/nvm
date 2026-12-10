package dictation

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

func TestLoadingCommandsPublishesTheNextMicrophoneTitle(t *testing.T) {
	ctx := newContext()
	ctx.settings.choose(t, map[string]any{SettingMicrophones: []savedMicrophone{{ID: "mic-1", Title: "USB Mic"}, {ID: defaultDeviceID}}})
	if _, err := New(Legacy{}).Commands(ctx); err != nil {
		t.Fatal(err)
	}
	if got := ctx.settings.displays[SettingDevice]; got != "USB Mic" {
		t.Fatalf("published %q; want the first connected microphone's title", got)
	}
}

func TestTheSystemMicrophoneIsPublishedWithTheDeviceItStandsFor(t *testing.T) {
	ctx := newContext()
	ctx.settings.choose(t, map[string]any{SettingMicrophones: []savedMicrophone{{ID: "mic-gone", Title: "Studio"}, {ID: defaultDeviceID}}})
	ctx.dictation.devices = []api.DictationDevice{{ID: "built-in", Title: "Built-in", IsDefault: true}}
	openSettingsAndListMicrophones(t, New(Legacy{}), ctx)
	if got := ctx.settings.displays[SettingDevice]; got != "System Default · Built-in" {
		t.Fatalf("published %q; want the system microphone and its device, since Studio is not connected", got)
	}
}

func TestWithoutAListTheFirstMicrophoneOfTheOrderIsPublished(t *testing.T) {
	ctx := newContext()
	ctx.dictation.devicesErr = api.ErrUnsupported
	if _, err := New(Legacy{}).Commands(ctx); err != nil {
		t.Fatal(err)
	}
	if got := ctx.settings.displays[SettingDevice]; got != systemDefaultTitle {
		t.Fatalf("published %q; want the first of the order", got)
	}
}
