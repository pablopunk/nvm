package dictation

import "github.com/pablopunk/nvm/native/internal/ext/api"

const listingMicrophonesHint = "Listing the microphones…"

// microphoneList is the microphones the host listed last. Until the host has listed them once, they are not known, and
// no saved microphone counts as missing.
type microphoneList struct {
	devices []api.DictationDevice
	known   bool
}

func (s *session) lastListedMicrophones() microphoneList {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.microphones
}

// rememberMicrophones keeps what the host listed now. A host that cannot list them keeps the last list.
func (s *session) rememberMicrophones(devices []api.DictationDevice, err error) microphoneList {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil {
		s.microphones = microphoneList{devices: devices, known: true}
	}
	return s.microphones
}

// microphoneRows are the Microphone row, which steps through the system microphone and each listed one, and a status
// row when the saved microphone is not listed. With the system microphone the only one listed, the Microphone row is
// there only to reset a missing microphone, as a Use System Default action. Before the first list it is a status that
// names the saved choice.
func microphoneRows(listed microphoneList, savedID string) []api.SettingRow {
	if !listed.known {
		return []api.SettingRow{{ID: SettingDeviceID, Kind: api.SettingRowStatus, Title: "Microphone", Icon: "mic",
			Subtitle: listingMicrophonesHint, Accessory: displayTitleOf(nil, savedID)}}
	}
	choices := []api.SettingChoice{{Value: defaultDeviceID, Title: systemDefaultTitle}}
	for _, device := range listed.devices {
		if !isDefaultDevice(device.ID) {
			choices = append(choices, api.SettingChoice{Value: device.ID, Title: device.Title})
		}
	}
	missing := isMissingMicrophone(listed.devices, savedID)
	var rows []api.SettingRow
	switch {
	case len(choices) > 1:
		rows = append(rows, api.SettingRow{ID: SettingDeviceID, Kind: api.SettingRowChoice, Setting: SettingDeviceID,
			Title: "Microphone", Icon: "mic", ActionTitle: "Next Microphone", Choices: choices})
	case missing:
		reset := api.Run(refUseSystemMicrophone, "Use "+systemDefaultTitle, nil)
		rows = append(rows, api.SettingRow{ID: SettingDeviceID, Kind: api.SettingRowAction, Title: "Microphone",
			Icon: "mic", Accessory: savedID, Action: &reset})
	}
	if missing {
		rows = append(rows, missingMicrophoneRow())
	}
	return rows
}

// useSystemMicrophone saves the system microphone as the choice and keeps the settings page open on it.
func (e Extension) useSystemMicrophone(ctx api.Context) (api.Result, error) {
	if err := ctx.Settings().Set(SettingDeviceID, defaultDeviceID); err != nil {
		return e.settingsPageWithError(ctx, "The microphone was not saved: "+err.Error()), nil
	}
	_ = ctx.Settings().PublishDisplay(SettingDevice, displayTitleOf(e.session.lastListedMicrophones().devices, defaultDeviceID))
	return replaceView(ctx, e.settingsView(ctx)), nil
}
