// Package agenda is the built-in card of the root's widget strip that shows the rest of today's events, with their
// calendar's color and start time.
//
// Layer: ext. The package imports api and the standard library.
package agenda

import (
	"fmt"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// ID is the built-in's identity.
const ID = "nevermind.agenda"

const (
	widgetID      = "today"
	refAllow      = "allow"
	capabilityKey = "calendar.events"
	maxRows       = 2
	// calendarApp opens the system's Calendar app, the only one the capability reads from.
	calendarApp = "ical://"
	// calendarsPane is the Calendars privacy pane of macOS System Settings.
	calendarsPane = "x-apple.systempreferences:com.apple.preference.security?Privacy_Calendars"
)

// Extension is the agenda built-in. It keeps no state: the calendar store is read on each render.
type Extension struct{}

// New returns the agenda built-in.
func New() Extension {
	return Extension{}
}

// Manifest declares the calendar service the card reads.
func (Extension) Manifest() api.Manifest {
	return api.Manifest{
		APIVersion:   "1.0",
		Identity:     api.Identity{ID: ID, Title: "Calendar"},
		Subtitle:     "Today's next events, in the root's widgets",
		Capabilities: []api.Capability{api.CapabilityCalendar},
	}
}

// Widgets shows today's next events, or asks for Calendars access while the app has none.
func (Extension) Widgets(ctx api.Context) ([]api.Widget, error) {
	if !ctx.System().HasCapability(capabilityKey) {
		return nil, nil
	}
	now := ctx.Clock().Now()
	header := "Today " + now.Format("2 Jan")
	calendar := ctx.Desktop().Calendar()
	switch state, err := calendar.Access(); {
	case err != nil:
		return nil, nil
	case state == api.PermissionNotDetermined:
		allow := api.Run(refAllow, "Allow Calendar Access", nil)
		return []api.Widget{{ID: widgetID, Header: header, Rows: []api.WidgetRow{{Title: "Show your events", Accessory: "Allow"}}, Action: &allow}}, nil
	case state != api.PermissionAllowed:
		settings := api.OpenURL("Open Privacy Settings", calendarsPane)
		return []api.Widget{{ID: widgetID, Header: header, Rows: []api.WidgetRow{{Title: "Calendar access is off"}}, Action: &settings}}, nil
	}
	endOfDay := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
	events, err := calendar.Events(now, endOfDay)
	if err != nil {
		return nil, nil
	}
	open := api.OpenURL("Open Calendar", calendarApp)
	return []api.Widget{{ID: widgetID, Header: header, Rows: rowsOf(events, now), Action: &open}}, nil
}

// rowsOf are the next timed events that have not ended, each with its start or "Now". All-day events come last, and
// a day with nothing left says so.
func rowsOf(events []api.CalendarEvent, now time.Time) []api.WidgetRow {
	var timed, allDay []api.WidgetRow
	for _, event := range events {
		start, end := time.UnixMilli(event.StartMs), time.UnixMilli(event.EndMs)
		if !end.After(now) {
			continue
		}
		row := api.WidgetRow{Title: titleOf(event), Color: toneOf(event.Color)}
		if event.AllDay {
			row.Accessory = "All day"
			allDay = append(allDay, row)
			continue
		}
		row.Accessory = start.In(now.Location()).Format("15:04")
		if !start.After(now) {
			row.Accessory = "Now"
		}
		timed = append(timed, row)
	}
	rows := append(timed, allDay...)
	if len(rows) == 0 {
		return []api.WidgetRow{{Title: "No more events today"}}
	}
	return rows[:min(len(rows), maxRows)]
}

func titleOf(event api.CalendarEvent) string {
	if title := strings.TrimSpace(event.Title); title != "" {
		return title
	}
	return "Untitled event"
}

// toneOf is the palette tone nearest a calendar's #rrggbb color, by hue; gray and unreadable colors take none.
func toneOf(hex string) api.Color {
	var r, g, b int
	if _, err := fmt.Sscanf(strings.TrimPrefix(hex, "#"), "%02x%02x%02x", &r, &g, &b); err != nil {
		return api.ColorNone
	}
	hue, saturated := hueOf(float64(r)/255, float64(g)/255, float64(b)/255)
	if !saturated {
		return api.ColorNone
	}
	switch {
	case hue < 15 || hue >= 345:
		return api.ColorRed
	case hue < 40:
		return api.ColorOrange
	case hue < 70:
		return api.ColorYellow
	case hue < 160:
		return api.ColorGreen
	case hue < 200:
		return api.ColorTeal
	case hue < 255:
		return api.ColorBlue
	case hue < 300:
		return api.ColorPurple
	}
	return api.ColorPink
}

// hueOf is the hue of a color in degrees, and whether it has enough color to have one.
func hueOf(r, g, b float64) (float64, bool) {
	high, low := max(r, g, b), min(r, g, b)
	chroma := high - low
	if chroma < 0.12 {
		return 0, false
	}
	var hue float64
	switch high {
	case r:
		hue = (g - b) / chroma
		if hue < 0 {
			hue += 6
		}
	case g:
		hue = (b-r)/chroma + 2
	default:
		hue = (r-g)/chroma + 4
	}
	return hue * 60, true
}

// RunAction asks for Calendars access; the card shows the events once the user allows it.
func (Extension) RunAction(ctx api.Context, in api.Invocation) (api.Result, error) {
	if in.Ref.ID != refAllow {
		return api.Result{}, fmt.Errorf("the calendar built-in has no action %q: %w", in.Ref.ID, api.ErrInvalidInput)
	}
	return api.Result{}, ctx.Desktop().Calendar().RequestAccess()
}
