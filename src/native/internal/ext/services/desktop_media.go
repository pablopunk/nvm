package services

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// maxCalendarRange is the longest range one events call reads, so a call never walks years of calendars.
const maxCalendarRange = 31 * 24 * time.Hour

// maxCalendarEvents is how many events one call returns.
const maxCalendarEvents = 50

func (h *Handler) serveDesktopMedia(ctx context.Context, call protocol.ServiceCall) (any, error) {
	if err := h.require(api.CapabilityDesktopMedia); err != nil {
		return nil, err
	}
	if h.deps.NowPlaying == nil {
		return nil, api.ErrUnsupported
	}
	switch call.Op {
	case protocol.OpNowPlaying:
		track, found, err := h.deps.NowPlaying.Current(ctx)
		if err != nil {
			return nil, platformFailure(err)
		}
		if !found {
			return nil, nil
		}
		return &api.NowPlaying{
			Title: track.Title, Artist: track.Artist, Album: track.Album, App: track.App, Playing: track.Playing,
			PositionMs: track.Position.Milliseconds(), DurationMs: track.Duration.Milliseconds(), Artwork: track.Artwork,
		}, nil
	case protocol.OpTogglePlayPause:
		return nil, platformFailure(h.deps.NowPlaying.TogglePlayPause(ctx))
	}
	return nil, invalid("desktop.media has no operation %q", call.Op)
}

func (h *Handler) serveCalendar(ctx context.Context, call protocol.ServiceCall) (any, error) {
	if err := h.require(api.CapabilityCalendar); err != nil {
		return nil, err
	}
	if h.deps.Calendars == nil {
		return nil, api.ErrUnsupported
	}
	switch call.Op {
	case protocol.OpState:
		state, err := h.deps.Calendars.Access(ctx)
		return string(state), platformFailure(err)
	case protocol.OpRequestPermission:
		return nil, platformFailure(h.deps.Calendars.RequestAccess())
	case protocol.OpEvents:
	default:
		return nil, invalid("calendar has no operation %q", call.Op)
	}
	var args protocol.EventsArgs
	if err := json.Unmarshal(call.Args, &args); err != nil {
		return nil, invalid("invalid calendar range")
	}
	from, to := time.UnixMilli(args.FromMs), time.UnixMilli(args.ToMs)
	if !from.Before(to) || to.Sub(from) > maxCalendarRange {
		return nil, invalid("a calendar range starts before it ends and spans at most 31 days")
	}
	events, err := h.deps.Calendars.Events(ctx, from, to)
	if err != nil {
		return nil, platformFailure(err)
	}
	out := make([]api.CalendarEvent, 0, min(len(events), maxCalendarEvents))
	for _, e := range events[:min(len(events), maxCalendarEvents)] {
		out = append(out, api.CalendarEvent{ID: e.ID, Title: e.Title, Calendar: e.Calendar, Color: e.Color, StartMs: e.Start.UnixMilli(), EndMs: e.End.UnixMilli(), AllDay: e.AllDay})
	}
	return out, nil
}

// platformFailure names a port's refusal in the api's terms, so an extension can tell a missing permission from a
// missing feature.
func platformFailure(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, platform.ErrDenied):
		return api.ErrPermission
	case errors.Is(err, platform.ErrUnsupported):
		return api.ErrUnsupported
	}
	return err
}
