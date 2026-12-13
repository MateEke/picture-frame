---
title: Plugins
description: Activate and configure the bundled extensions for the frame.
---

The admin interface at **Plugins** manages the extensions bundled with the frame. Use each plugin's
switch to activate or deactivate it. Settings remain available while a plugin is off, and its state
and configuration are saved with the frame.

Plugins are reviewed parts of the firmware, not downloaded packages. Activating one only enables
its built-in feature; it does not download or execute third-party code.

Use **Search plugins** to match a name, category, or description. The category and status filters can
be combined with the search, and **Clear filters** restores the full list.

## Display layout

The **Display layout** plugin includes presets for placing the clock and readings at the bottom, at
the top, or in a vertical column on the left. Select **Custom** to position the clock, readings, and
temperature chart independently: drag each item in the preview or adjust its X/Y percentage. The
daily quote has its own position controls in its plugin settings. Changes apply to the kiosk as soon
as they are saved.

## Daily quote

The **Daily quote** plugin fetches text from an HTTP(S) endpoint and displays it on the kiosk. Configure
the server URL, refresh interval (1–24 hours), and, for JSON responses, a dotted property path such as
`data.quote.text`. Array indexes are supported, for example `items.0.description`. If the path is
empty, the endpoint should return plain text or a JSON object with a `quote` property.

Choose a sans-serif, serif, or monospace typeface, text color, size, and X/Y screen position. Position
coordinates are percentages measured from the top-left corner of the frame. HTML in a JSON quote
field is rendered as readable text.

The frame makes the request to the configured server. Use an endpoint you trust and expect the frame
to be able to reach it. Responses are limited to 32 KiB and the displayed quote to 1,000 characters.
An unavailable endpoint is reported on the kiosk and does not prevent the slideshow from running.

For example, a JSON endpoint may return:

```json
{
  "data": {
    "quote": {
      "text": "A little progress each day adds up to big results."
    }
  }
}
```

Set the JSON path to `data.quote.text`.

For the BibleGateway verse-of-the-day feed through RSS2JSON, use:

```text
https://api.rss2json.com/v1/api.json?rss_url=https://www.biblegateway.com/votd/get/?format=atom%26version=NVI
```

Set the JSON path to `items.0.description`.

## Temperature history

The **Temperature history** plugin stores readings locally while active. It records enabled weather
temperatures from the internet and configured temperature sensors (including BLE and MQTT sensors),
and converts weather values to Celsius so the sources can be compared consistently. The admin page
plots the selected sources for 24 hours, 3 days, 7 days, or 30 days. Choose which sensor sources to
show in the chart and retain between 1 and 30 days of readings. The store is bounded to 100,000
recent samples to keep disk usage predictable.

Enable **Show a 24-hour temperature chart on the frame** to add a compact, live-updating graph to the
kiosk. The chart compares the configured sources and is refreshed every five minutes. The history is
kept in `temperature-history.jsonl` beside the application by default. It is separate from the
regular settings file and remains on disk when collection is deactivated. When the plugin is active
again, new readings continue to be recorded.

## Adding a bundled plugin

Plugin metadata and lifecycle accessors are registered in `internal/plugins/catalog.go`. Add the
plugin's configuration and defaults in `internal/config`, then add its settings serializer and
updater to the `pluginAPIs` registry in `internal/httpapi/plugins.go`. Registry tests ensure every
catalog entry has both handlers. Add plugin-specific UI in the Plugins page and only add dedicated
API routes or kiosk payload fields when the feature needs them. Keep plugin-specific validation and
runtime behavior with that plugin rather than adding new cases to shared lifecycle and settings
dispatch.
