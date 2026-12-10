package dictation

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

func savedIDs(saved []savedMicrophone) []string { return microphoneIDs(saved) }

func TestListingSavesNewMicrophonesAtTheEndAndNeverReordersTheOthers(t *testing.T) {
	ctx := newContext()
	ctx.settings.choose(t, map[string]any{SettingMicrophones: []savedMicrophone{{ID: defaultDeviceID}, {ID: "mic-1", Title: "Old Name"}}})
	ctx.dictation.devices = []api.DictationDevice{{ID: "mic-2", Title: "Desk Mic"}, {ID: "mic-1", Title: "USB Mic", IsDefault: true}}
	openSettingsAndListMicrophones(t, New(Legacy{}), ctx)
	saved := readSettings(ctx).Microphones
	if got := savedIDs(saved); !slices.Equal(got, []string{defaultDeviceID, "mic-1", "mic-2"}) {
		t.Fatalf("saved %v; want Desk Mic added after the others", got)
	}
	if saved[1].Title != "USB Mic" {
		t.Fatalf("title %q; want the name the host lists now", saved[1].Title)
	}
}

func TestADisconnectedMicrophoneStaysRememberedUntilForgotten(t *testing.T) {
	ctx := newContext()
	ctx.settings.choose(t, map[string]any{SettingMicrophones: []savedMicrophone{{ID: "airpods", Title: "AirPods"}, {ID: defaultDeviceID}}})
	ext := New(Legacy{})
	run(t, ext, ctx, refListMicrophoneOrder, nil, nil)
	page := run(t, ext, ctx, refListMicrophoneOrder, nil, nil).View
	airpods := page.Items[0]
	if airpods.ID != "airpods" || len(airpods.Accessories) != 1 || airpods.Accessories[0].Text != notConnectedAccessory {
		t.Fatalf("row %+v; want AirPods first, not connected", airpods)
	}
	if next := page.Items[1]; len(next.Accessories) != 1 || next.Accessories[0].Text != willUseAccessory || !strings.Contains(next.Subtitle, "USB Mic") {
		t.Fatalf("row %+v; want the system microphone, naming USB Mic, as the one the next dictation uses", next)
	}
	if len(airpods.Actions) != 1 || airpods.Actions[0].Ref.ID != refForgetMicrophone {
		t.Fatalf("actions %+v; want Forget Microphone", airpods.Actions)
	}
	forgot := run(t, ext, ctx, refForgetMicrophone, map[string]string{argID: "airpods"}, nil)
	if got := savedIDs(readSettings(ctx).Microphones); !slices.Equal(got, []string{defaultDeviceID, "mic-1"}) || forgot.Navigation != api.NavReplace {
		t.Fatalf("saved %v, result %+v; want AirPods forgotten and the page kept open", got, forgot)
	}
	run(t, ext, ctx, refForgetMicrophone, map[string]string{argID: defaultDeviceID}, nil)
	if !slices.Contains(savedIDs(readSettings(ctx).Microphones), defaultDeviceID) {
		t.Fatal("the system microphone was forgotten")
	}
}

func TestTheMicrophonesPageIsAReorderableList(t *testing.T) {
	ctx := newContext()
	view := run(t, New(Legacy{}), ctx, refOpenMicrophones, nil, nil).View
	if view == nil || view.OnReorder == nil || view.OnReorder.ID != refReorderMicrophones || view.Refresh == nil || !view.Refresh.Immediate {
		t.Fatalf("view %+v; want a reorderable list that lists the microphones after its first paint", view)
	}
	if err := view.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestEachMicrophoneShowsItsRankInItsTile(t *testing.T) {
	saved := []savedMicrophone{{ID: "usb", Title: "USB Mic"}, {ID: defaultDeviceID, Title: systemDefaultTitle}}
	view := microphoneOrderView(saved, microphoneList{})
	for i, item := range view.Items {
		if want := string(rune('1' + i)); item.Glyph != want || !item.TileGlyph {
			t.Fatalf("row %d glyph %q (tile %v), want %q in its tile", i, item.Glyph, item.TileGlyph, want)
		}
	}
}

func TestReorderingSavesTheOrderAndKeepsAMicrophoneLearnedMeanwhile(t *testing.T) {
	ctx := newContext()
	ctx.settings.choose(t, map[string]any{SettingMicrophones: []savedMicrophone{{ID: defaultDeviceID}, {ID: "mic-1"}, {ID: "mic-2"}}})
	ext := New(Legacy{})
	result, err := ext.RunAction(ctx, api.Invocation{Ref: api.ActionRef{ID: refReorderMicrophones}, ItemIDs: []string{"mic-1", defaultDeviceID, "gone"}, SelectedItemID: "mic-1"})
	if err != nil || result.Navigation != api.NavReplace {
		t.Fatalf("result %+v, %v; want the page shown in its new order", result, err)
	}
	if got := savedIDs(readSettings(ctx).Microphones); !slices.Equal(got, []string{"mic-1", defaultDeviceID, "mic-2"}) {
		t.Fatalf("saved %v; want the order the user put, mic-2 left at the end and unknown ids dropped", got)
	}
	if _, err := ext.RunAction(unsavableContext{ctx}, api.Invocation{Ref: api.ActionRef{ID: refReorderMicrophones}, ItemIDs: []string{"mic-2"}}); err == nil || !strings.Contains(err.Error(), "disk is full") {
		t.Fatalf("err %v; want the save failure, so the host puts the rows back", err)
	}
}

func TestMicrophonesThatCannotBeListedShowWhy(t *testing.T) {
	ctx := newContext()
	ctx.dictation.devicesErr = errors.New("the audio helper is missing")
	view := openSettingsAndListMicrophones(t, New(Legacy{}), ctx)
	status := settingsRow(t, view, microphonesNotListedRowID)
	if status.Kind != api.SettingRowStatus || !strings.Contains(status.Subtitle, "audio helper is missing") {
		t.Fatalf("status %+v; want a status that says why the microphones are not listed", status)
	}
	if err := view.Settings.Validate(); err != nil {
		t.Fatalf("the page does not validate: %v", err)
	}
}

func TestTheSavedOrderAlwaysHoldsTheSystemMicrophoneOnce(t *testing.T) {
	got := normalMicrophones([]savedMicrophone{{ID: "a"}, {ID: ""}, {ID: "a"}, {ID: "b"}})
	if ids := savedIDs(got); !slices.Equal(ids, []string{"a", "b", defaultDeviceID}) {
		t.Fatalf("normal %v", ids)
	}
	var many []savedMicrophone
	for i := range maxSavedMicrophones + 5 {
		many = append(many, savedMicrophone{ID: string(rune('A' + i))})
	}
	if got := normalMicrophones(many); len(got) != maxSavedMicrophones || got[len(got)-1].ID != defaultDeviceID {
		t.Fatalf("kept %d, last %q; want the bound with the system microphone kept", len(got), got[len(got)-1].ID)
	}
}
