//go:build linux

package real

import (
	"context"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// playerctlBinary asks the MPRIS players of the session what they play.
const playerctlBinary = "playerctl"

// playerctlFormat prints a track as the tab-separated line parseTrackLine reads. MPRIS reports microseconds.
const playerctlFormat = "{{playerName}}\t{{lc(status)}}\t{{title}}\t{{artist}}\t{{album}}\t{{position}}\t{{mpris:length}}\t{{mpris:artUrl}}"

// playerctlNowPlaying reads the player playerctl picks: the one playing, else the last one that played.
type playerctlNowPlaying struct{ helper platform.Helper }

func newNowPlaying(helper platform.Helper) platform.NowPlaying {
	if !hasTool(playerctlBinary) {
		return nil
	}
	return playerctlNowPlaying{helper: helper}
}

func (n playerctlNowPlaying) Current(ctx context.Context) (platform.Track, bool, error) {
	result, err := runTool(ctx, n.helper, playerctlBinary, "metadata", "--format", playerctlFormat)
	if err != nil {
		return platform.Track{}, false, err
	}
	if result.ExitCode != 0 {
		return platform.Track{}, false, nil // no player
	}
	track, ok := parseTrackLine(string(result.Stdout), time.Microsecond, time.Microsecond)
	return track, ok, nil
}

func (n playerctlNowPlaying) TogglePlayPause(ctx context.Context) error {
	result, err := runTool(ctx, n.helper, playerctlBinary, "play-pause")
	if err != nil {
		return err
	}
	if result.ExitCode != 0 {
		return platform.ErrUnsupported
	}
	return nil
}
