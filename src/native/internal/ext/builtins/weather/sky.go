package weather

import "github.com/pablopunk/nvm/native/internal/ext/api"

// sky is how a weather code reads on the card: a short title, a Lucide icon and its tint.
type sky struct {
	title string
	icon  string
	tone  api.Color
}

// skyOf reads a WMO weather code, as Open-Meteo reports it. Clear and partly cloudy skies show the moon at night.
func skyOf(code int, day bool) sky {
	switch {
	case code == 0:
		if !day {
			return sky{"Clear", "moon", api.ColorBlue}
		}
		return sky{"Sunny", "sun", api.ColorYellow}
	case code == 1:
		if !day {
			return sky{"Mostly Clear", "cloud-moon", api.ColorBlue}
		}
		return sky{"Mostly Clear", "cloud-sun", api.ColorYellow}
	case code == 2:
		if !day {
			return sky{"Partly Cloudy", "cloud-moon", api.ColorBlue}
		}
		return sky{"Partly Cloudy", "cloud-sun", api.ColorYellow}
	case code == 3:
		return sky{"Cloudy", "cloud", api.ColorNone}
	case code == 45 || code == 48:
		return sky{"Fog", "cloud-fog", api.ColorNone}
	case code >= 51 && code <= 57:
		return sky{"Drizzle", "cloud-drizzle", api.ColorBlue}
	case code >= 61 && code <= 67, code >= 80 && code <= 82:
		return sky{"Rain", "cloud-rain", api.ColorBlue}
	case code >= 71 && code <= 77, code == 85 || code == 86:
		return sky{"Snow", "cloud-snow", api.ColorTeal}
	case code >= 95:
		return sky{"Thunderstorm", "cloud-lightning", api.ColorPurple}
	}
	return sky{"Cloudy", "cloud", api.ColorNone}
}
