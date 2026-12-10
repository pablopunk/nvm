package dictation

import "github.com/pablopunk/nvm/native/internal/ext/api"

const listingMicrophonesHint = "Listing the microphones…"

// The status row of a microphone list the host could not read.
const (
	microphonesNotListedRowID = "microphones-not-listed"
	microphonesNotListedTitle = "Microphones Cannot Be Listed"
	microphonesNotListedHint  = "Dictation still tries the microphones in their order."
)

// microphonesSubtitle says what the order of the microphones means.
const microphonesSubtitle = "Dictation records from the first one that works."

// microphoneList is the microphones the host listed last. Until the host has listed them once, they are not known, and
// no saved microphone counts as disconnected. A listing that failed keeps why in failure, and lists nothing.
type microphoneList struct {
	devices []api.DictationDevice
	known   bool
	failure error
}

func (s *session) lastListedMicrophones() microphoneList {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.microphones
}

// rememberMicrophones keeps what the host listed now, or why it could not list them.
func (s *session) rememberMicrophones(devices []api.DictationDevice, err error) microphoneList {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.microphones = microphoneList{failure: err}
	} else {
		s.microphones = microphoneList{devices: devices, known: true}
	}
	return s.microphones
}

// microphoneRows are the Microphones row, which opens the microphones by priority and names the one the next
// dictation records from, and a status row when the host could not list them. Before the first list the row says it
// is listing them.
func microphoneRows(listed microphoneList, saved []savedMicrophone) []api.SettingRow {
	open := api.Run(refOpenMicrophones, "Order Microphones", nil)
	row := api.SettingRow{ID: SettingMicrophones, Kind: api.SettingRowAction, Title: "Microphones", Icon: "mic",
		Subtitle: microphonesSubtitle, Action: &open}
	switch {
	case listed.failure != nil:
		return []api.SettingRow{row, microphonesNotListedRow(listed.failure)}
	case !listed.known:
		row.Accessory = listingMicrophonesHint
	default:
		row.Accessory = nextMicrophoneTitle(saved, listed.devices)
	}
	return []api.SettingRow{row}
}

// microphonesNotListedRow says why the host could not list the microphones. It is a status, never a choice.
func microphonesNotListedRow(failure error) api.SettingRow {
	return api.SettingRow{ID: microphonesNotListedRowID, Kind: api.SettingRowStatus, Title: microphonesNotListedTitle,
		Subtitle: failure.Error() + ". " + microphonesNotListedHint, Icon: "mic"}
}
