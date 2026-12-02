---
title: Weather
description: Show the current outdoor conditions on the frame with an OpenWeatherMap key and your location.
---

The frame can show the current weather for your location beside the clock: the outdoor
temperature and an icon for the sky. It reads from [OpenWeatherMap](https://openweathermap.org),
which needs a free API key, or from [Open-Meteo](https://open-meteo.com), which needs no key at
all. Without either configured, weather stays off and the frame leaves it out.
Set it up under **Settings → Weather**. These are current conditions, not a forecast.

![The Weather settings: an OpenWeatherMap API key, latitude and longitude, poll and retry intervals, and units](../../../assets/screenshots/weather.png)

## What it shows

On the frame, weather is the **outside** reading: the current temperature and an icon for the
sky, such as clear, cloudy, or rain. [The kiosk display](/manual/kiosk/) shows where it sits.

If you also have an outside temperature [sensor](/manual/sensors/), its reading takes priority,
and weather fills in only when no sensor reading is current. The sky icon always comes from
weather.

## Setting it up

- **Provider.** `Auto` keeps the OpenWeatherMap path and is the default. Choose `Open-Meteo` to
  drop the API key entirely; it only needs latitude and longitude.
- **OpenWeatherMap API key.** Create a free account at
  [openweathermap.org](https://openweathermap.org), generate a key, and paste it here. Leaving
  it empty turns weather off.
- **Latitude** and **Longitude.** Your location as decimal coordinates, for example `51.5074`
  and `-0.1278`. To find yours, look them up on [latlong.net](https://www.latlong.net) or
  right-click your spot in a maps app.
- **Units.** `metric` for degrees Celsius, `imperial` for Fahrenheit, or `standard` for Kelvin.
  This sets how the temperature reads on the frame.

:::note[Restart required]
The provider, API key, location, and units take effect after the frame restarts.
:::

## Open-Meteo

Open-Meteo serves current conditions without an account or a key. Pick it under **Provider**
and set **Latitude** and **Longitude**; the coordinates are required because the service has
no default location. Units and the poll and retry intervals work exactly as above.

Open-Meteo data is licensed [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/), so the
frame credits the source in the settings card and on this page: *Weather data by
[Open-Meteo.com](https://open-meteo.com/)*.

## How often it updates

- **Poll interval.** How often the frame fetches fresh conditions. The default is ten minutes,
  which sits well within the free tier's limits.
- **Retry interval.** The first delay after a failed fetch. It backs off up to the poll
  interval, so a brief outage does not hammer the service.

Both apply the moment you save.

Every setting on this page maps to a key in the [configuration reference](/reference/configuration/).
