package extview

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// actionDescriptor names what a mapped action acts on beyond its title: the wire action, with its text, URL, ref and
// arguments. An open action menu outlives a refresh only while its actions keep their descriptors, since each action
// runs the route it was issued with. Empty means the action could not be described.
func (s *Session) actionDescriptor(action api.Action) string {
	raw, err := json.Marshal(struct {
		Extension string
		Action    api.Action
	}{s.extID, action})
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
	return s.actionDescriptor(action)
}
