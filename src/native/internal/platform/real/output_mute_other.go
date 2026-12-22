//go:build !darwin && !linux

package real

import "github.com/pablopunk/nvm/native/internal/platform"

// unsupportedOutputMute reports that this OS cannot mute its output through the platform port.
type unsupportedOutputMute struct{}

func newOutputMute(platform.Helper) platform.OutputMuter {
	return unsupportedOutputMute{}
}

// MuteState reports ErrUnsupported.
func (unsupportedOutputMute) MuteState() (platform.OutputMuteState, error) {
	return platform.OutputMuteState{}, platform.ErrUnsupported
}

// SetMuted reports ErrUnsupported.
func (unsupportedOutputMute) SetMuted(string, bool) error {
	return platform.ErrUnsupported
}
