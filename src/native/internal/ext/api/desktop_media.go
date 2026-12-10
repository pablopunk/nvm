package api

import "time"

// NowPlaying is the track a media app plays or has paused, such as Spotify's. PositionMs and DurationMs are zero when
// the app does not report them. Artwork is an https or data: URL of the cover, or empty.
type NowPlaying struct {
	Title      string `json:"title"`
	Artist     string `json:"artist,omitempty"`
	Album      string `json:"album,omitempty"`
	App        string `json:"app,omitempty"`
	Playing    bool   `json:"playing"`
	PositionMs int64  `json:"positionMs,omitempty"`
	DurationMs int64  `json:"durationMs,omitempty"`
	Artwork    string `json:"artwork,omitempty"`
}

// Media reads and controls what the user listens to. Declare desktop.media; the host enforces that declaration. Probe
// System().HasCapability("media.now-playing"). On macOS it asks Spotify and Music, which needs the Automation
// permission for each and never starts a player; on Linux it asks the MPRIS players through playerctl.
type Media interface {
	// NowPlaying is the track playing, else the track paused, or nil when no app has one.
	NowPlaying() (*NowPlaying, error)
	// TogglePlayPause plays or pauses the app of the track NowPlaying last reported.
	TogglePlayPause() error
}

// CalendarEvent is one event of the user's calendars. StartMs and EndMs are epoch milliseconds; Color is its calendar's
// color as #rrggbb, or empty.
type CalendarEvent struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Calendar string `json:"calendar,omitempty"`
	Color    string `json:"color,omitempty"`
	StartMs  int64  `json:"startMs"`
	EndMs    int64  `json:"endMs"`
	AllDay   bool   `json:"allDay,omitempty"`
}

// Calendar reads the events of the calendars the OS keeps for the user. Declare calendar; the host enforces that
// declaration. Probe System().HasCapability("calendar.events"): macOS reads them with EventKit and asks for the
// Calendars permission on first use; other systems do not support it.
type Calendar interface {
	// Access is the Calendars permission: PermissionAllowed, PermissionDenied or PermissionNotDetermined. Events fails
	// with ErrPermission unless it is allowed.
	Access() (string, error)
	// RequestAccess asks the user for Calendars access when they have not decided, and returns at once: the OS prompt
	// answers later, so check Access again on the next render.
	RequestAccess() error
	// Events lists the events that overlap from..to, by start, at most 50. The range spans at most 31 days.
	Events(from, to time.Time) ([]CalendarEvent, error)
}
