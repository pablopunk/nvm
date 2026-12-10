//go:build darwin

package real

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// mediaApp is a macOS player the reader asks: its bundle id, its name, and the units of its position and duration.
type mediaApp struct {
	bundleID     string
	name         string
	positionUnit time.Duration
	durationUnit time.Duration
	artwork      string
}

// mediaApps are asked in this order. Spotify reports the duration in milliseconds and an artwork URL; Music reports
// seconds and no URL.
var mediaApps = []mediaApp{
	{bundleID: "com.spotify.client", name: "Spotify", positionUnit: time.Second, durationUnit: time.Millisecond, artwork: "artwork url of current track"},
	{bundleID: "com.apple.Music", name: "Music", positionUnit: time.Second, durationUnit: time.Second, artwork: `""`},
}

// appleScriptNowPlaying asks the running players with AppleScript. A player that is not running is never asked, so
// the reader never starts one, and an app that is not installed is never named in a script.
type appleScriptNowPlaying struct {
	helper platform.Helper
	mu     sync.Mutex
	last   string // bundle id of the app of the last current track
}

func newNowPlaying(helper platform.Helper) platform.NowPlaying {
	return &appleScriptNowPlaying{helper: helper}
}

func (n *appleScriptNowPlaying) Current(ctx context.Context) (platform.Track, bool, error) {
	running, err := n.runningApps(ctx)
	if err != nil {
		return platform.Track{}, false, err
	}
	var tracks []platform.Track
	owners := map[string]string{}
	for _, app := range running {
		out, err := n.osascript(ctx, trackScript(app))
		if err != nil {
			continue
		}
		if track, ok := parseTrackLine(out, app.positionUnit, app.durationUnit); ok {
			tracks = append(tracks, track)
			owners[track.App] = app.bundleID
		}
	}
	track, found := pickTrack(tracks)
	if found {
		n.mu.Lock()
		n.last = owners[track.App]
		n.mu.Unlock()
	}
	return track, found, nil
}

func (n *appleScriptNowPlaying) TogglePlayPause(ctx context.Context) error {
	n.mu.Lock()
	bundleID := n.last
	n.mu.Unlock()
	if bundleID == "" {
		return platform.ErrUnsupported
	}
	_, err := n.osascript(ctx, `tell application id "`+bundleID+`" to playpause`)
	return err
}

// runningApps is the players that run now, in mediaApps order.
func (n *appleScriptNowPlaying) runningApps(ctx context.Context) ([]mediaApp, error) {
	checks := make([]string, len(mediaApps))
	for i, app := range mediaApps {
		checks[i] = `(application id "` + app.bundleID + `" is running as text)`
	}
	out, err := n.osascript(ctx, "return "+strings.Join(checks, ` & "," & `))
	if err != nil {
		return nil, err
	}
	answers := strings.Split(strings.TrimSpace(out), ",")
	var running []mediaApp
	for i, app := range mediaApps {
		if i < len(answers) && strings.TrimSpace(answers[i]) == "true" {
			running = append(running, app)
		}
	}
	return running, nil
}

// trackScript prints the player's track as one tab-separated line, or nothing while it is stopped.
func trackScript(app mediaApp) string {
	return `tell application id "` + app.bundleID + `"
	set s to player state as text
	if s is "stopped" then return ""
	set t to current track
	return "` + app.name + `" & tab & s & tab & (name of t) & tab & (artist of t) & tab & (album of t) & tab & (player position as text) & tab & ((duration of t) as text) & tab & (` + app.artwork + `)
end tell`
}

func (n *appleScriptNowPlaying) osascript(ctx context.Context, script string) (string, error) {
	result, err := runTool(ctx, n.helper, osascriptBinary, "-e", script)
	if err != nil {
		return "", err
	}
	if result.ExitCode != 0 {
		return "", fmt.Errorf("osascript failed: %s", strings.TrimSpace(string(result.Stderr)))
	}
	return string(result.Stdout), nil
}
