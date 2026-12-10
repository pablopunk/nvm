package child

import (
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

type remoteMedia struct{ link *hostLink }

func (m remoteMedia) NowPlaying() (*api.NowPlaying, error) {
	var track *api.NowPlaying
	err := m.link.Call(protocol.ServiceDesktopMedia, protocol.OpNowPlaying, nil, &track)
	return track, err
}

func (m remoteMedia) TogglePlayPause() error {
	return m.link.Call(protocol.ServiceDesktopMedia, protocol.OpTogglePlayPause, nil, nil)
}

type remoteCalendar struct{ link *hostLink }

func (c remoteCalendar) Access() (string, error) {
	var state string
	err := c.link.Call(protocol.ServiceCalendar, protocol.OpState, nil, &state)
	return state, err
}

func (c remoteCalendar) RequestAccess() error {
	return c.link.Call(protocol.ServiceCalendar, protocol.OpRequestPermission, nil, nil)
}

func (c remoteCalendar) Events(from, to time.Time) ([]api.CalendarEvent, error) {
	var events []api.CalendarEvent
	err := c.link.Call(protocol.ServiceCalendar, protocol.OpEvents, protocol.EventsArgs{FromMs: from.UnixMilli(), ToMs: to.UnixMilli()}, &events)
	return events, err
}
