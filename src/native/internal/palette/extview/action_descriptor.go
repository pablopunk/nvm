package extview

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// actionDescriptor names everything a mapped action acts on: the wire action, with its text, URL, ref and arguments,
// and the row key its handle is issued under. The palette compares it to tell a refreshed action that does the same
// thing from one that does not, which the Run closure cannot show. Empty means the action could not be described.
func (s *Session) actionDescriptor(action api.Action, key string) string {
	raw, err := json.Marshal(struct {
		Extension, Key string
		Action         api.Action
	}{s.extID, key, action})
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// commandDescriptor is the descriptor of a command's action. A launch with arguments acts on more than the wire action
// says, so it stays undescribed.
func (s *Session) commandDescriptor(action api.Action, launch commandLaunch) string {
	if len(launch.context.Arguments) != 0 {
		return ""
	}
	return s.actionDescriptor(action, "")
}

// filterStepDescriptor describes a step through the view's filter: it acts on the session's filter, not on any row, so
// the extension, the filter's handler and the direction say all it does.
func (s *Session) filterStepDescriptor(direction int) string {
	return "filter-step:" + s.extID + ":" + s.view.Filter.OnChange.ID + ":" + strconv.Itoa(direction)
}
