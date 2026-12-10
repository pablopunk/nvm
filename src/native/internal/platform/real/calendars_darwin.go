//go:build darwin

package real

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// eventKitCalendars reads events with the helper's EventKit subcommand.
type eventKitCalendars struct{ macHelper }

func newCalendars(helper platform.Helper) platform.Calendars {
	return eventKitCalendars{macHelper: newMacHelper(helper)}
}

// helperEvent is one event as the helper prints it, with Unix times.
type helperEvent struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Calendar string  `json:"calendar"`
	Color    string  `json:"color"`
	Start    float64 `json:"start"`
	End      float64 `json:"end"`
	AllDay   bool    `json:"allDay"`
}

// calendarAnswerWait is how long a request for Calendars access waits for the user's answer.
const calendarAnswerWait = 2 * time.Minute

func (c eventKitCalendars) Access(ctx context.Context) (platform.PermissionState, error) {
	callCtx, cancel := context.WithTimeout(ctx, macosCallTimeout)
	defer cancel()
	result, err := c.helper.Run(callCtx, c.binary, []string{"calendar", "access"}, nil)
	if err != nil {
		return platform.PermissionUnknown, err
	}
	if result.ExitCode != 0 {
		return platform.PermissionUnknown, errors.New("the calendar helper failed")
	}
	switch state := platform.PermissionState(strings.TrimSpace(string(result.Stdout))); state {
	case platform.PermissionAllowed, platform.PermissionDenied, platform.PermissionNotDetermined:
		return state, nil
	}
	return platform.PermissionUnknown, nil
}

// RequestAccess runs the helper's request on its own, so the prompt stays up while the user reads it.
func (c eventKitCalendars) RequestAccess() error {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), calendarAnswerWait)
		defer cancel()
		_, _ = c.helper.Run(ctx, c.binary, []string{"calendar", "request-access"}, nil)
	}()
	return nil
}

func (c eventKitCalendars) Events(ctx context.Context, from, to time.Time) ([]platform.CalendarEvent, error) {
	callCtx, cancel := context.WithTimeout(ctx, macosCallTimeout)
	defer cancel()
	args := []string{"calendar", "events", strconv.FormatInt(from.Unix(), 10), strconv.FormatInt(to.Unix(), 10)}
	result, err := c.helper.Run(callCtx, c.binary, args, nil)
	if err != nil {
		return nil, err
	}
	if result.ExitCode == 2 || result.ExitCode == 3 {
		return nil, fmt.Errorf("Calendars access is not allowed: %w", platform.ErrDenied)
	}
	if result.ExitCode != 0 || result.Truncated {
		return nil, errors.New("the calendar helper failed")
	}
	var events []helperEvent
	if err := json.Unmarshal(result.Stdout, &events); err != nil {
		return nil, err
	}
	out := make([]platform.CalendarEvent, 0, len(events))
	for _, e := range events {
		out = append(out, platform.CalendarEvent{
			ID: e.ID, Title: e.Title, Calendar: e.Calendar, Color: e.Color, AllDay: e.AllDay,
			Start: unixTime(e.Start), End: unixTime(e.End),
		})
	}
	return out, nil
}

func unixTime(seconds float64) time.Time {
	return time.Unix(0, int64(seconds*float64(time.Second)))
}
