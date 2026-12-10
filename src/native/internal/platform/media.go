package platform

import (
	"context"
	"time"
)

// Track is what a media app plays or has paused. Position and Duration are zero when the app does not report them;
// Artwork is an https or data: URL of the cover, or empty.
type Track struct {
	Title    string
	Artist   string
	Album    string
	App      string
	Playing  bool
	Position time.Duration
	Duration time.Duration
	Artwork  string
}

// NowPlaying reads and controls the track of the media app the user listens to. macOS asks Spotify and Music, which
// needs the Automation permission for each; Linux asks the MPRIS players through playerctl. It is nil elsewhere.
type NowPlaying interface {
	// Current is the track playing, or else the track paused; found is false when no app has one.
	Current(ctx context.Context) (track Track, found bool, err error)
	// TogglePlayPause plays or pauses the app of the current track.
	TogglePlayPause(ctx context.Context) error
}

// CalendarEvent is one event of the user's calendars. Color is the calendar's color as #rrggbb, or empty.
type CalendarEvent struct {
	ID       string
	Title    string
	Calendar string
	Color    string
	Start    time.Time
	End      time.Time
	AllDay   bool
}

// Calendars reads the events of the calendars the OS keeps for the user. macOS reads them with EventKit and asks for
// the Calendars permission on first use. It is nil elsewhere.
type Calendars interface {
	// Access is the Calendars permission. Events fails with ErrDenied unless it is allowed.
	Access(ctx context.Context) (PermissionState, error)
	// RequestAccess asks the user when they have not decided and returns at once; the answer arrives later.
	RequestAccess() error
	// Events lists the events that overlap from..to, by start.
	Events(ctx context.Context, from, to time.Time) ([]CalendarEvent, error)
}
