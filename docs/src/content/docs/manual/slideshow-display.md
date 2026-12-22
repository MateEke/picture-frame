---
title: Slideshow & display
description: Set how photos advance, when the screen sleeps, the language on the frame, and which screen-power backend it uses.
---

The slideshow and the screen's behavior are set on the **Settings** page, in two groups.
**Essentials** holds the photo rotation and pairing, the idle screen-off, the screen schedule, the
language, and the reading labels. These apply the moment you save. **Display** holds the screen
output and which screen-power backend the frame uses. See [Configuration basics](/getting-started/configuration/)
for how saving and restarts work.

![The Settings page, with the Essentials group showing the slideshow and display controls](../../../assets/screenshots/settings.png)

## The photo rotation

**Advance photo every** sets how long each photo stays on screen before the next one. The
default is two minutes (`slideshow.interval`). The slider runs from 30 seconds to an hour.
For anything in between or beyond, click the value and enter your own. The shortest is
5 seconds.

**Shuffle photos** controls the order. With it off, photos cycle in the order you set on the
[Photos page](/manual/photos/#arranging-the-order). With it on, the order is reshuffled each full
pass (`slideshow.randomize`, off by default). Toggling it starts a fresh cycle at once, rather than
waiting for the current pass to finish.

## Split-screen pairing

A portrait photo on a landscape screen, or a landscape photo on a portrait screen, cannot fill
the frame without cropping away most of it. **Split-screen pairing** avoids that. When a photo's
shape is too far from the screen's to fit cleanly, the frame shows it beside another photo of the
same orientation, side by side with a thin gap, instead of cropping it. Photos that already fit
the screen show one at a time, full-frame.

![Two portrait photos shown side by side on a landscape frame, instead of one cropped photo](../../../assets/screenshots/split-screen.png)

The toggle is on by default (`slideshow.split_screen`). Turn it off to crop every photo to fill
the screen. A lone photo of its orientation, with no partner in the current pass, shows on its
own, cropped.

Pairing follows the screen, not a fixed setting: the frame reports its own dimensions, so turning
a frame to portrait pairs landscape photos instead. How far a photo's shape must differ before it
pairs is `slideshow.pair_threshold` in the [configuration reference](/reference/configuration/),
and the default suits most screens.

## Turning the screen off when idle

**Turn screen off when idle** blanks the panel after a stretch with no motion, and motion
wakes it again (`display.blank_after`, twenty minutes by default). This is a true power-off of
the panel, not a black photo.

It needs a motion sensor. Without one the control reads **Never** and is disabled, since
nothing would be left to wake the screen. To turn the screen on and off by hand instead, use
the toggle on the [Dashboard](/manual/dashboard/) or the switch exposed to
[Home Assistant](/manual/home-assistant/).

:::note[Some TVs stay lit]
A monitor or a laptop panel cuts its backlight when the screen blanks. Some TVs ignore the
signal and stay lit on a black screen. Powering a TV down fully takes HDMI-CEC, which is
outside what the frame controls.
:::

## Turning the screen off on a schedule

**Screen schedule** turns the screen off and on at the same times every day
(`display.schedule`). Set **Turn off at** to blank it each night and **Turn on at** to light it
each morning. It works with or without a motion sensor. A saved change acts from the next
scheduled time; the screen doesn't switch the moment you save.

Each time works on its own, and a cleared time does nothing:

- **Both times** give a quiet window, such as off from 11:00 PM to 7:00 AM.
- **Only an off time** blanks the screen each night and leaves turning it back on to you, from
  the dashboard, Home Assistant, or a tap on a touchscreen.
- **Only an on time** lights the screen each morning, handy if you switch it off by hand at
  night.

The schedule acts like the dashboard toggle. At the off time the screen goes dark and motion
won't wake it. At the on time it comes back and motion sensing resumes, so with a motion sensor
it may blank again after the idle timeout. In between, you can still override it: turn the
screen on from the dashboard or tap a touchscreen, and the next scheduled time takes over again.

The times follow the frame's **Time zone** setting, or the device's own zone when that is
empty, and daylight saving time is handled. If the frame was unplugged across a scheduled time,
a full off-and-on window catches up when it starts again. A lone off or on time that was missed
is skipped instead, so plugging the frame in at noon never blanks it.

:::caution[The frame needs the correct time]
A Raspberry Pi has no battery-backed clock and sets its time from the network. While it runs
its own Wi-Fi hotspot with no internet, its clock can be wrong and so can the schedule.
:::

## Language and labels

**Language** sets the locale the frame formats with, both the date wording and the 12- or
24-hour clock (`display.locale`, American English by default). It changes the frame, not the
admin interface.

**Time zone** sets the zone the clock and date follow (`display.timezone`). Left as **Browser
default** it uses the frame device's own zone, which is right for most setups. Pick an IANA zone,
such as `Europe/Budapest`, to pin the frame to a different place.

**Hide clock and date** removes the time and date from the frame (`display.hide_clock_date`, off
by default). With the clock hidden and no readings configured, the whole bottom overlay
disappears and you get just the photos. [The kiosk display](/manual/kiosk/) shows what hides.

**Reading labels** are the captions under the sensor readings on the frame, in your own words:
the outside reading, the inside reading, and humidity. Leave one blank to hide that caption.
[The kiosk display](/manual/kiosk/) shows where they appear.

## Screen-power backend

:::note[Advanced]
The default backend is the right choice for almost every setup. Change it only if you have a
specific reason to.
:::

The **backend** is how the frame powers the panel. Two options exist: **wlopm** (default,
recommended) and **vcgencmd** (a legacy fallback). wlopm is the more reliable path. vcgencmd
trims a little memory but can be less stable, so use it only if wlopm gives you trouble.

Each backend installs its own system services and boot configuration, so the **Backend**
dropdown in Settings does not switch between them on its own. To change the backend, re-run the
installer with its `--display-backend` flag (see [Install](/getting-started/install/)). It
reconfigures the system, and you reboot to apply. [The story & the hard parts](/development/story/)
covers why the two differ.

## Screen output

**Wayland output** is the display connector the wlopm backend targets, such as `HDMI-A-1` or
`DSI-1`. **Auto** picks an attached screen, HDMI first, and shows which one it chose. Pick a
display from the list or type the name. The frame switches every other output off, so the
slideshow can't end up on a screen you aren't looking at.

:::note[Restart required]
A change to the screen output takes effect after the frame restarts.
:::

## Screen rotation

**Rotation** turns the whole picture to match how the frame hangs: landscape, portrait
(rotated right or left), or upside down. It applies the moment you save, with no restart
(`display.rotation`, degrees counter-clockwise, default `0`).

Rotation changes what fits the screen, and the slideshow follows. On a portrait frame,
portrait photos fill the screen on their own, and [split-screen pairing](#split-screen-pairing)
pairs the landscape photos instead, stacked one above the other.

Rotation is available on the default `wlopm` backend only.

:::note[Installed before version 1.2.0?]
Rotation needs the `wlr-randr` tool and an updated browser launch script, which software
updates alone do not deliver. If the Rotation dropdown is greyed out, rerun the install
script from [Install](/getting-started/install/); it keeps your settings and photos.
:::

## Screen margins

If a picture-frame mat or a bezel covers part of the screen, **Screen margins** moves everything the
frame shows into the part you can see. Enter how many pixels to leave empty on each side
(`[display.margins]`, whole numbers, default `0`). It applies the moment you save. The space outside
stays black, and [split-screen pairing](#split-screen-pairing) follows the shape of the opening.

To turn a measurement into pixels, multiply it by the screen's horizontal resolution and divide by the
screen's width. On a 1920x1080 screen that is 29.4 cm wide, a mat covering 4.7 cm needs
`4.7 x 1920 / 29.4`, about 307 pixels.

- The sides are those of the picture as you look at it. If you change the rotation, enter uneven margins
  again.
- Margins that would leave less than 100 pixels of width or height are ignored.
- Only the frame itself uses the margins. The slideshow opened from another device fills its window.

Every setting on this page maps to a key in the [configuration reference](/reference/configuration/).
