package weather

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// forecast is the weather now at a place, and today's range.
type forecast struct {
	query       settingsQuery
	fetched     time.Time
	place       string
	temperature float64
	high, low   float64
	code        int
	day         bool
}

// place is where a forecast is for.
type place struct {
	name                string
	latitude, longitude float64
}

var errNoPlace = errors.New("no place matches the location")

// fetchForecast fetches the weather at a place.
func fetchForecast(ctx api.Context, query settingsQuery, where place) (*forecast, error) {
	values := url.Values{
		"latitude":      {strconv.FormatFloat(where.latitude, 'f', 4, 64)},
		"longitude":     {strconv.FormatFloat(where.longitude, 'f', 4, 64)},
		"current":       {"temperature_2m,weather_code,is_day"},
		"daily":         {"temperature_2m_max,temperature_2m_min"},
		"timezone":      {"auto"},
		"forecast_days": {"1"},
	}
	if query.units == unitsFahrenheit {
		values.Set("temperature_unit", "fahrenheit")
	}
	var answer struct {
		Current struct {
			Temperature float64 `json:"temperature_2m"`
			Code        int     `json:"weather_code"`
			IsDay       int     `json:"is_day"`
		} `json:"current"`
		Daily struct {
			High []float64 `json:"temperature_2m_max"`
			Low  []float64 `json:"temperature_2m_min"`
		} `json:"daily"`
	}
	if err := getJSON(ctx, "https://api.open-meteo.com/v1/forecast?"+values.Encode(), &answer); err != nil {
		return nil, err
	}
	if len(answer.Daily.High) == 0 || len(answer.Daily.Low) == 0 {
		return nil, errors.New("the forecast has no daily range")
	}
	return &forecast{
		query: query, place: where.name, temperature: answer.Current.Temperature, code: answer.Current.Code,
		day: answer.Current.IsDay == 1, high: answer.Daily.High[0], low: answer.Daily.Low[0],
	}, nil
}

// locate finds a named place with Open-Meteo's geocoder, or the network's place without a name.
func locate(ctx api.Context, name string) (place, error) {
	if name == "" {
		return locateNetwork(ctx)
	}
	var answer struct {
		Results []struct {
			Name      string  `json:"name"`
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		} `json:"results"`
	}
	values := url.Values{"name": {name}, "count": {"1"}, "format": {"json"}}
	if err := getJSON(ctx, "https://geocoding-api.open-meteo.com/v1/search?"+values.Encode(), &answer); err != nil {
		return place{}, err
	}
	if len(answer.Results) == 0 {
		return place{}, errNoPlace
	}
	first := answer.Results[0]
	return place{name: first.Name, latitude: first.Latitude, longitude: first.Longitude}, nil
}

// locateNetwork is the city of the network's public address.
func locateNetwork(ctx api.Context) (place, error) {
	var answer struct {
		Success   *bool   `json:"success"`
		City      string  `json:"city"`
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	}
	if err := getJSON(ctx, "https://ipwho.is/?fields=success,city,latitude,longitude", &answer); err != nil {
		return place{}, err
	}
	if (answer.Success != nil && !*answer.Success) || answer.City == "" {
		return place{}, errNoPlace
	}
	return place{name: answer.City, latitude: answer.Latitude, longitude: answer.Longitude}, nil
}

// getJSON fetches a URL and decodes its JSON body into into.
func getJSON(ctx api.Context, address string, into any) error {
	response, err := ctx.Network().Fetch(api.FetchRequest{URL: address, TimeoutMs: fetchTimeout, Headers: map[string]string{"Accept": "application/json"}})
	if err != nil {
		return err
	}
	if response.Status != 200 {
		return fmt.Errorf("%s answered %d", address, response.Status)
	}
	return json.Unmarshal([]byte(response.Body), into)
}
