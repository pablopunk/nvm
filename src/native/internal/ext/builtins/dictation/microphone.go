package dictation

import (
	"encoding/json"
	"fmt"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// The status row of a saved microphone that is not connected now.
const (
	missingMicrophoneRowID = "microphone-not-connected"
	missingMicrophoneTitle = "Chosen Microphone Not Connected"
	missingMicrophoneHint  = "Connect it again, or choose System Default on the Microphone row to record from the system microphone."
)

// The status row of a microphone list the host could not read.
const (
	microphonesNotListedRowID = "microphones-not-listed"
	microphonesNotListedTitle = "Microphones Cannot Be Listed"
	microphonesNotListedHint  = "Use System Default on the Microphone row to record from the system microphone."
)

// isMissingMicrophone reports whether the saved microphone is one the host does not list now. The system microphone is
// never missing.
func isMissingMicrophone(devices []api.DictationDevice, savedID string) bool {
	return !isDefaultDevice(savedID) && deviceTitle(devices, savedID) == ""
}

// MicrophoneChoiceCheck refuses a Preferences change of the microphone to an id the host does not list, or to any id
// but "default" when the host cannot list microphones, since that id cannot be checked. "default" is always accepted.
func MicrophoneChoiceCheck(listDevices func() ([]api.DictationDevice, error)) func(json.RawMessage) error {
	return func(value json.RawMessage) error {
		var id string
		if err := json.Unmarshal(value, &id); err != nil {
			return err
		}
		if isDefaultDevice(id) {
			return nil
		}
		devices, err := listDevices()
		if err != nil {
			return fmt.Errorf("the microphones cannot be listed now (%v), so only %q can be chosen", err, defaultDeviceID)
		}
		if isMissingMicrophone(devices, id) {
			return fmt.Errorf("no connected microphone has the id %q; use %q or a connected microphone", id, defaultDeviceID)
		}
		return nil
	}
}

// microphonesNotListedRow says why the host could not list the microphones. It is a status, never a choice.
func microphonesNotListedRow(failure error) api.SettingRow {
	return api.SettingRow{ID: microphonesNotListedRowID, Kind: api.SettingRowStatus, Title: microphonesNotListedTitle,
		Subtitle: failure.Error() + ". " + microphonesNotListedHint, Icon: "mic"}
}

// missingMicrophoneRow says that the saved microphone is not connected. It is a status, never a choice to step to.
func missingMicrophoneRow() api.SettingRow {
	return api.SettingRow{ID: missingMicrophoneRowID, Kind: api.SettingRowStatus, Title: missingMicrophoneTitle,
		Subtitle: missingMicrophoneHint, Icon: "mic"}
}
