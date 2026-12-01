package dictation

import (
	"encoding/json"
	"fmt"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// The copy of a saved microphone that is not connected now.
const (
	missingMicrophoneTitle = "Not Connected"
	missingMicrophoneHint  = "The chosen microphone is not connected. Switch to System Default to record from the system microphone."
)

// isMissingMicrophone reports whether the saved microphone is one the host does not list now. The system microphone is
// never missing.
func isMissingMicrophone(devices []api.DictationDevice, savedID string) bool {
	return !isDefaultDevice(savedID) && deviceTitle(devices, savedID) == ""
}

// MicrophoneChoiceCheck refuses a Preferences change of the microphone to an id the host does not list. When the host
// cannot list microphones, the id is accepted, since it cannot be checked; "default" is always accepted.
func MicrophoneChoiceCheck(listDevices func() ([]api.DictationDevice, error)) func(json.RawMessage) error {
	return func(value json.RawMessage) error {
		var id string
		if err := json.Unmarshal(value, &id); err != nil {
			return err
		}
		devices, err := listDevices()
		if err != nil || !isMissingMicrophone(devices, id) {
			return nil
		}
		return fmt.Errorf("no connected microphone has the id %q; use %q or an id Dictation().Devices() lists", id, defaultDeviceID)
	}
}
