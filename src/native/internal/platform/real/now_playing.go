package real

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// nowPlayingTimeout bounds one question to a media app, so a hung app never holds the widget strip.
const nowPlayingTimeout = 2 * time.Second

// trackFields are the tab-separated fields both readers print for a track, in this order.
const trackFields = 8

// parseTrackLine reads "app, state, title, artist, album, position, duration, artwork", tab separated. scale turns the
// position and duration numbers into durations, as each player reports them in its own unit.
func parseTrackLine(line string, positionUnit, durationUnit time.Duration) (platform.Track, bool) {
	fields := strings.Split(strings.TrimRight(line, "\r\n"), "\t")
	if len(fields) != trackFields {
		return platform.Track{}, false
	}
	state := strings.ToLower(strings.TrimSpace(fields[1]))
	if state != "playing" && state != "paused" {
		return platform.Track{}, false
	}
	title := strings.TrimSpace(fields[2])
	if title == "" {
		return platform.Track{}, false
	}
	return platform.Track{
		App: strings.TrimSpace(fields[0]), Playing: state == "playing", Title: title,
		Artist: strings.TrimSpace(fields[3]), Album: strings.TrimSpace(fields[4]),
		Position: scaledDuration(fields[5], positionUnit), Duration: scaledDuration(fields[6], durationUnit),
		Artwork: strings.TrimSpace(fields[7]),
	}, true
}

// scaledDuration reads a decimal number of units, accepting a comma for the decimal point as a localized AppleScript
// prints it. A field that is not a number is zero.
func scaledDuration(field string, unit time.Duration) time.Duration {
	value, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(field), ",", "."), 64)
	if err != nil || value < 0 {
		return 0
	}
	return time.Duration(value * float64(unit))
}

// pickTrack prefers a playing track to a paused one, and otherwise keeps the order the players were asked in.
func pickTrack(tracks []platform.Track) (platform.Track, bool) {
	for _, track := range tracks {
		if track.Playing {
			return track, true
		}
	}
	if len(tracks) > 0 {
		return tracks[0], true
	}
	return platform.Track{}, false
}

// runTool runs a program and returns its output. A missing program is ErrUnsupported.
func runTool(ctx context.Context, helper platform.Helper, binary string, args ...string) (platform.HelperResult, error) {
	ctx, cancel := context.WithTimeout(ctx, nowPlayingTimeout)
	defer cancel()
	result, err := helper.Run(ctx, binary, args, nil)
	if errors.Is(err, exec.ErrNotFound) {
		return result, platform.ErrUnsupported
	}
	if err != nil {
		return result, fmt.Errorf("%s did not run: %w", binary, err)
	}
	return result, nil
}
