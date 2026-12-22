package platform

// OutputMuteState identifies the output and the mute state to restore after recording.
type OutputMuteState struct {
	Target   string `json:"target,omitempty"`
	WasMuted bool   `json:"wasMuted"`
}

// OutputMuter is the intent "mute the speakers and give back the state they were in". Where the OS cannot mute the
// output, MuteState and SetMuted return ErrUnsupported and the caller goes on without muting.
type OutputMuter interface {
	// MuteState snapshots the current output before any change.
	MuteState() (OutputMuteState, error)
	// SetMuted changes the output identified by MuteState.
	SetMuted(target string, muted bool) error
}
