package dictation

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// microphoneCountingContext counts how often the host is asked to list the microphones.
type microphoneCountingContext struct {
	fakeContext
	listings *int
}

func (c microphoneCountingContext) Dictation() api.Dictation {
	return microphoneCountingDictation{c.dictation, c.listings}
}

type microphoneCountingDictation struct {
	*fakeDictation
	listings *int
}

func (d microphoneCountingDictation) Devices() ([]api.DictationDevice, error) {
	*d.listings++
	return d.fakeDictation.Devices()
}

// The settings page paints without listing the microphones: the first time it names the saved choice while they are
// listed, and later it shows the last list at once. Only the refresh after the first paint lists them, never a
// download's progress tick.
func TestTheSettingsPagePaintsBeforeTheMicrophonesAreListed(t *testing.T) {
	listings := 0
	ctx := microphoneCountingContext{newContext(), &listings}
	ext := New(Legacy{})
	opened := run(t, ext, ctx, RefOpenSettings, nil, nil).View
	if listings != 0 {
		t.Fatalf("listings = %d before the first paint; want none", listings)
	}
	if row := settingsRow(t, opened, SettingDeviceID); row.Kind != api.SettingRowStatus || row.Accessory != systemDefaultTitle {
		t.Fatalf("row %+v; want a status that names the saved choice while the microphones are listed", row)
	}
	if opened.Refresh == nil || !opened.Refresh.Immediate || opened.Refresh.Ref.ID != refListMicrophones {
		t.Fatalf("refresh %+v; want the microphones listed right after the first paint", opened.Refresh)
	}
	listed := run(t, ext, ctx, refListMicrophones, nil, nil).View
	if listings != 1 || listed.Refresh != nil {
		t.Fatalf("listings %d, refresh %+v; want one listing and no further refresh", listings, listed.Refresh)
	}
	if row := settingsRow(t, listed, SettingDeviceID); row.Kind != api.SettingRowChoice || len(row.Choices) != 2 {
		t.Fatalf("row %+v; want the listed microphones to choose from", row)
	}

	ctx.dictation.devices = append(ctx.dictation.devices, api.DictationDevice{ID: "mic-2", Title: "Desk Mic"})
	run(t, ext, ctx, refListMicrophones, nil, nil)
	reopened := run(t, ext, ctx, RefOpenSettings, nil, nil).View
	if row := settingsRow(t, reopened, SettingDeviceID); row.Kind != api.SettingRowChoice || len(row.Choices) != 3 {
		t.Fatalf("row %+v; want the last list, with Desk Mic, shown at once", row)
	}
	downloading := run(t, ext, ctx, refInstallModel, nil, nil).View
	before := listings
	for range 3 {
		run(t, ext, ctx, downloading.Refresh.Ref.ID, nil, nil)
	}
	if listings != before {
		t.Fatalf("listings %d after progress ticks; want %d, since a tick never lists the microphones", listings, before)
	}
}
