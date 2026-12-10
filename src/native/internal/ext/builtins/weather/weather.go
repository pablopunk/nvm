// Package weather is the built-in weather card of the root's widget strip: the temperature and the sky now, the place,
// and today's high and low, from Open-Meteo. The place is the Location setting, or the network's location without one.
//
// Layer: ext. The package imports api and the standard library.
package weather

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// ID is the built-in's identity.
const ID = "nevermind.weather"

// Settings of the built-in.
const (
	LocationSettingID = "location"
	UnitsSettingID    = "units"
	unitsCelsius      = "celsius"
	unitsFahrenheit   = "fahrenheit"
)

// forecastFresh is how long a forecast is shown before it is fetched again; a failed fetch waits retryAfter.
const (
	forecastFresh = 15 * time.Minute
	retryAfter    = 2 * time.Minute
	fetchTimeout  = 1500
)

const widgetID = "weather"

// Extension is the weather built-in. It keeps the last forecast in memory, keyed by the settings it was fetched for,
// so each render after the first is instant.
type Extension struct {
	mu   sync.Mutex
	last *forecast
	// tried is when the last fetch began, so a failing network is not asked on every render.
	tried time.Time
	// where is the place last found, for the location it was found for, so a forecast needs one request.
	where    *place
	whereFor string
}

// New returns the weather built-in.
func New() *Extension {
	return &Extension{}
}

// Manifest declares the network the forecast comes from and the two settings.
func (*Extension) Manifest() api.Manifest {
	return api.Manifest{
		APIVersion:   "1.0",
		Identity:     api.Identity{ID: ID, Title: "Weather"},
		Subtitle:     "The weather now, in the root's widgets",
		Capabilities: []api.Capability{api.CapabilityNetwork},
		Settings: []api.SettingDefinition{
			{
				ID: LocationSettingID, Title: "Location", Type: api.SettingString, Value: json.RawMessage(`""`),
				Description: "A city, such as Barcelona. Empty uses the network's location.",
			},
			{
				ID: UnitsSettingID, Title: "Temperature Units", Type: api.SettingString, Value: json.RawMessage(`"` + unitsCelsius + `"`),
				Choices: []api.SettingChoice{{Value: unitsCelsius, Title: "Celsius"}, {Value: unitsFahrenheit, Title: "Fahrenheit"}},
			},
		},
	}
}

// Widgets shows the forecast for the current settings, fetching it first when it is missing or old.
func (e *Extension) Widgets(ctx api.Context) ([]api.Widget, error) {
	query := queryOf(ctx)
	now := ctx.Clock().Now()
	e.mu.Lock()
	last, tried := e.last, e.tried
	e.mu.Unlock()
	fresh := last != nil && last.query == query && now.Sub(last.fetched) < forecastFresh
	if !fresh && now.Sub(tried) >= retryAfter {
		e.mu.Lock()
		e.tried = now
		e.mu.Unlock()
		if next, err := e.fetch(ctx, query); err == nil {
			next.fetched = now
			e.mu.Lock()
			e.last = next
			e.mu.Unlock()
			last = next
		}
	}
	if last == nil || last.query != query {
		return nil, nil
	}
	return []api.Widget{last.widget()}, nil
}

// fetch finds the place, unless it was found for this location before, then fetches its weather.
func (e *Extension) fetch(ctx api.Context, query settingsQuery) (*forecast, error) {
	e.mu.Lock()
	where, whereFor := e.where, e.whereFor
	e.mu.Unlock()
	if where == nil || whereFor != query.location {
		found, err := locate(ctx, query.location)
		if err != nil {
			return nil, err
		}
		where = &found
		e.mu.Lock()
		e.where, e.whereFor = where, query.location
		e.mu.Unlock()
	}
	return fetchForecast(ctx, query, *where)
}

// settingsQuery is what a forecast is fetched for.
type settingsQuery struct {
	location string
	units    string
}

func queryOf(ctx api.Context) settingsQuery {
	q := settingsQuery{units: unitsCelsius}
	_ = ctx.Settings().Get(LocationSettingID, &q.location)
	_ = ctx.Settings().Get(UnitsSettingID, &q.units)
	q.location = strings.TrimSpace(q.location)
	if q.units != unitsFahrenheit {
		q.units = unitsCelsius
	}
	return q
}

// widget is the card: "15°" over the place, the sky with its icon over today's high and low. A click opens the
// forecast of the place on the web.
func (f *forecast) widget() api.Widget {
	sky := skyOf(f.code, f.day)
	open := api.OpenURL("Open Forecast", "https://www.google.com/search?q="+url.QueryEscape("weather "+f.place))
	return api.Widget{
		ID: widgetID, Title: fmt.Sprintf("%.0f°", f.temperature), Subtitle: f.place,
		Detail: sky.title, DetailSubtitle: fmt.Sprintf("H:%.0f° L:%.0f°", f.high, f.low),
		Icon: sky.icon, Accent: sky.tone, Action: &open,
	}
}
