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

// The settings page paints without listing the microphones: the first time it says it is listing them, and later it
// shows the last list at once. Only the page's refresh lists them, never a download's progress tick.
func TestTheSettingsPagePaintsBeforeTheMicrophonesAreListed(t *testing.T) {
	listings := 0
	ctx := microphoneCountingContext{newContext(), &listings}
	ext := New(Legacy{})
	opened := run(t, ext, ctx, RefOpenSettings, nil, nil).View
	if listings != 0 {
		t.Fatalf("listings = %d before the first paint; want none", listings)
	}
	if row := settingsRow(t, opened, SettingMicrophones); row.Accessory != listingMicrophonesHint {
		t.Fatalf("row %+v; want it to say the microphones are being listed", row)
	}
	if opened.Refresh == nil || !opened.Refresh.Immediate || opened.Refresh.Ref.ID != refListMicrophones {
		t.Fatalf("refresh %+v; want the microphones listed right after the first paint", opened.Refresh)
	}
	listed := run(t, ext, ctx, refListMicrophones, nil, nil).View
	if listings != 1 || listed.Refresh == nil || listed.Refresh.Ref.ID != refListMicrophones {
		t.Fatalf("listings %d, refresh %+v; want one listing, and the page still listing them when it shows again", listings, listed.Refresh)
	}
	if row := settingsRow(t, listed, SettingMicrophones); row.Accessory != "System Default · USB Mic" {
		t.Fatalf("row %+v; want the microphone the next dictation records from", row)
	}
	reopened := run(t, ext, ctx, RefOpenSettings, nil, nil).View
	if row := settingsRow(t, reopened, SettingMicrophones); row.Accessory == listingMicrophonesHint {
		t.Fatalf("row %+v; want the last list shown at once", row)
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
