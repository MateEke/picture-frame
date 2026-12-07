package weather

// OWM icon codes. The kiosk hard-codes a Meteocons SVG per code (see
// web/src/routes/kiosk/components/weather-icons.ts), so every provider is
// normalised onto this fixed set; nothing else may reach the frontend.
const (
	iconClear       = "01" // clear sky
	iconPartlyCloud = "02" // few clouds
	iconCloud       = "03" // scattered clouds
	iconOvercast    = "04" // broken/overcast
	iconDrizzle     = "09" // drizzle
	iconRain        = "10" // rain and showers
	iconThunder     = "11" // thunderstorm
	iconSnow        = "13" // snow and sleet
	iconMist        = "50" // fog, haze, sand, dust
)

// dayNight appends the OWM d/n suffix.
func dayNight(base string, isDay bool) string {
	if isDay {
		return base + "d"
	}
	return base + "n"
}

// FromWMO maps a WMO 4677 weather code (what Open-Meteo reports) to an OWM icon
// code. 0 is a clear sky; anything not listed is mapped to cloud rather than
// clear, so a code we have not seen yet can never masquerade as sunshine.
func FromWMO(code int, isDay bool) string {
	switch code {
	case 0:
		return dayNight(iconClear, isDay)
	case 1:
		return dayNight(iconPartlyCloud, isDay)
	case 2:
		return dayNight(iconCloud, isDay)
	case 3:
		return dayNight(iconOvercast, isDay)
	case 45, 48: // fog and depositing rime fog
		return dayNight(iconMist, isDay)
	case 51, 53, 55, 56, 57: // drizzle, freezing drizzle
		return dayNight(iconDrizzle, isDay)
	case 61, 63, 65, 66, 67: // rain, freezing rain
		return dayNight(iconRain, isDay)
	case 71, 73, 75, 77: // snow grains
		return dayNight(iconSnow, isDay)
	case 80, 81, 82: // rain showers
		return dayNight(iconRain, isDay)
	case 85, 86: // snow showers
		return dayNight(iconSnow, isDay)
	case 95, 96, 99: // thunderstorm, with hail
		return dayNight(iconThunder, isDay)
	default:
		return dayNight(iconCloud, isDay)
	}
}
