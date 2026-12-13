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

The **Display layout** plugin includes a live editor showing the current frame photo and previews of
the clock, readings, daily quote, and chart. Drag any item to place it; when no photo is currently
playing, the editor shows a sample backdrop. Alignment guides gently snap nearby items into line and
release them again when dragged farther away. Choose the **Classic**, **Top focus**, **Side gallery**,
**Cinematic**, **Gallery**, or **Minimal** preset, then drag to fine-tune it. Each element can have its
own text color, background tone, and shadow. Save the design to apply positions and styles together.

## Daily quote

The **Daily quote** plugin fetches text from an HTTP(S) endpoint and displays it on the kiosk. Configure
the server URL, refresh interval (1–24 hours), and, for JSON responses, a dotted property path such as
`data.quote.text`. Array indexes are supported, for example `items.0.description`. If the path is
empty, the endpoint should return plain text or a JSON object with a `quote` property.

Choose from frame sans, Google Sans, Schibsted Grotesk, rounded and condensed sans styles, Georgia,
Palatino, or monospace. Set the text color and size; drag the quote in the screen design preview to
choose its position, tone, and shadow. HTML in a JSON quote field is rendered as readable text.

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
temperature and humidity from the internet, plus configured temperature and humidity sensors
(including BLE and MQTT sensors). Weather temperatures are converted to Celsius. The admin page
offers 1, 3, 6, 12, and 24-hour ranges, as well as 3, 7, and 30 days. Choose a combined chart with
separate temperature and humidity axes, or show the two charts separately. You can compare one
temperature sensor with the internet reading over the same period and choose which series to show.
Retain between 1 and 30 days of readings. The store is bounded to 100,000 recent samples to keep
disk usage predictable.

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
