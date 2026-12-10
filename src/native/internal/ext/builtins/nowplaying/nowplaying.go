// Package nowplaying is the built-in card of the root's widget strip that shows the track a media app plays, with its
// cover and how far it has played. Clicking the card plays or pauses it.
//
// Layer: ext. The package imports api and the standard library.
package nowplaying

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// ID is the built-in's identity.
const ID = "nevermind.now-playing"

const (
	widgetID      = "track"
	refToggle     = "toggle"
	capabilityKey = "media.now-playing"
)

// Extension is the now playing built-in. It keeps no state: the player is asked on each render.
type Extension struct{}

// New returns the now playing built-in.
func New() Extension {
	return Extension{}
}

// Manifest declares the media service the card reads.
func (Extension) Manifest() api.Manifest {
	return api.Manifest{
		APIVersion:   "1.0",
		Identity:     api.Identity{ID: ID, Title: "Now Playing"},
		Subtitle:     "The track that plays, in the root's widgets",
		Capabilities: []api.Capability{api.CapabilityDesktopMedia},
	}
}

// Widgets shows the track that plays, or the one paused, and nothing without one.
func (Extension) Widgets(ctx api.Context) ([]api.Widget, error) {
	if !ctx.System().HasCapability(capabilityKey) {
		return nil, nil
	}
	track, err := ctx.Desktop().Media().NowPlaying()
	if err != nil || track == nil {
		return nil, nil
	}
	return []api.Widget{trackWidget(*track)}, nil
}

// trackWidget is the card: the cover, the title over the artist, the time played, and a play or pause glyph that says
// what a click does.
func trackWidget(track api.NowPlaying) api.Widget {
	title := "Play"
	icon := "play"
	if track.Playing {
		title, icon = "Pause", "pause"
	}
	toggle := api.Run(refToggle, title, nil)
	widget := api.Widget{
		ID: widgetID, Title: track.Title, Subtitle: subtitleOf(track), Icon: icon, Accent: api.ColorGreen, Action: &toggle,
	}
	if artworkAllowed(track.Artwork) {
		widget.Image = &api.Image{Src: track.Artwork, Shape: api.ShapeRounded}
	}
	if track.DurationMs > 0 {
		widget.Progress = api.Fraction(float64(track.PositionMs) / float64(track.DurationMs))
	}
	return widget
}

// subtitleOf is the artist, or the app without one.
func subtitleOf(track api.NowPlaying) string {
	switch {
	case track.Artist != "":
		return track.Artist
	case track.App != "":
		return fmt.Sprintf("Playing in %s", track.App)
	}
	return ""
}

// artworkAllowed keeps covers the strip can draw: https and data: images.
func artworkAllowed(ref string) bool {
	if strings.HasPrefix(ref, "data:image/") {
		return true
	}
	parsed, err := url.Parse(ref)
	return err == nil && parsed.Scheme == "https" && parsed.Host != ""
}

// RunAction plays or pauses the track.
func (Extension) RunAction(ctx api.Context, in api.Invocation) (api.Result, error) {
	if in.Ref.ID != refToggle {
		return api.Result{}, fmt.Errorf("the now playing built-in has no action %q: %w", in.Ref.ID, api.ErrInvalidInput)
	}
	return api.Result{}, ctx.Desktop().Media().TogglePlayPause()
}
