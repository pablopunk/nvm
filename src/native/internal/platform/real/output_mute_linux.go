package real

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/pablopunk/nvm/native/internal/platform"
)

type pulseOutputMute struct {
	helper platform.Helper
}

func newOutputMute(helper platform.Helper) platform.OutputMuter {
	return pulseOutputMute{helper: helper}
}

func (m pulseOutputMute) MuteState() (platform.OutputMuteState, error) {
	ctx, cancel := context.WithTimeout(context.Background(), outputMuteTimeout)
	defer cancel()

	output, err := m.run(ctx, "get-default-sink")
	if err != nil {
		return platform.OutputMuteState{}, err
	}
	sink := strings.TrimSpace(string(output))
	if sink == "" {
		return platform.OutputMuteState{}, errors.New("pactl did not report a default audio output")
	}

	output, err = m.run(ctx, "-f", "json", "get-sink-mute", sink)
	if err != nil {
		return platform.OutputMuteState{}, err
	}
	var answer struct {
		Mute *bool `json:"mute"`
	}
	if err := json.Unmarshal(output, &answer); err != nil {
		return platform.OutputMuteState{}, fmt.Errorf("pactl returned invalid output mute state: %w", err)
	}
	if answer.Mute == nil {
		return platform.OutputMuteState{}, errors.New("pactl did not report the output mute state")
	}
	return platform.OutputMuteState{Target: sink, WasMuted: *answer.Mute}, nil
}

func (m pulseOutputMute) SetMuted(target string, muted bool) error {
	if target == "" {
		return errors.New("missing PulseAudio output to restore")
	}
	ctx, cancel := context.WithTimeout(context.Background(), outputMuteTimeout)
	defer cancel()
	value := "0"
	if muted {
		value = "1"
	}
	_, err := m.run(ctx, "set-sink-mute", target, value)
	return err
}

func (m pulseOutputMute) run(ctx context.Context, args ...string) ([]byte, error) {
	result, err := m.helper.Run(ctx, "pactl", args, nil)
	if errors.Is(err, exec.ErrNotFound) {
		return nil, platform.ErrUnsupported
	}
	if err != nil {
		return nil, fmt.Errorf("pactl did not run: %w", err)
	}
	if result.ExitCode != 0 {
		return nil, fmt.Errorf("pactl failed: %s", strings.TrimSpace(string(result.Stderr)))
	}
	return result.Stdout, nil
}
