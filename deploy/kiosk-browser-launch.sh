#!/bin/sh
# Launch cog sized to the panel's native resolution, or to KIOSK_VIEW_WIDTH/
# KIOSK_VIEW_HEIGHT when both are set (a centered sub-region of the output).
#
# Setting COG_PLATFORM_WL_VIEW_WIDTH/HEIGHT at launch avoids depending on a
# windowRule to size the window: the connector reports its mode even while the
# panel is DPMS-off, and detection at launch means no stale value after a
# browser restart. Falls back to cog's default if detection fails and no
# override is set.
set -eu

# The output the backend drives comes first. Older backends write no output file.
runtime="${XDG_RUNTIME_DIR:-/run/picture-frame}"
output="$(cat "$runtime/output" 2>/dev/null || true)"
patterns="/sys/class/drm/card*-*/status"
[ -n "$output" ] && patterns="/sys/class/drm/card*-$output/status $patterns"

for conn in $patterns; do
    [ "$(cat "$conn" 2>/dev/null)" = "connected" ] || continue
    mode="$(head -n1 "$(dirname "$conn")/modes" 2>/dev/null || true)"
    case "$mode" in
    [0-9]*x[0-9]*)
        COG_PLATFORM_WL_VIEW_WIDTH="${mode%x*}"
        COG_PLATFORM_WL_VIEW_HEIGHT="${mode#*x}"
        export COG_PLATFORM_WL_VIEW_WIDTH COG_PLATFORM_WL_VIEW_HEIGHT
        break
        ;;
    esac
done

# A 90/270 transform makes the logical output portrait but the pinned mode above
# is the native landscape WxH; swap so cog matches. Missing file = no rotation.
rot="$(cat "$runtime/rotation" 2>/dev/null || true)"
if [ -n "${COG_PLATFORM_WL_VIEW_WIDTH:-}" ]; then
    case "$rot" in
    90 | 270)
        swap="$COG_PLATFORM_WL_VIEW_WIDTH"
        COG_PLATFORM_WL_VIEW_WIDTH="$COG_PLATFORM_WL_VIEW_HEIGHT"
        COG_PLATFORM_WL_VIEW_HEIGHT="$swap"
        ;;
    esac
fi

# Optional fixed kiosk viewport (logical size, after rotation).
# Takes precedence over the detected native mode.
if [ -n "${KIOSK_VIEW_WIDTH:-}" ] && [ -n "${KIOSK_VIEW_HEIGHT:-}" ]; then
    COG_PLATFORM_WL_VIEW_WIDTH="$KIOSK_VIEW_WIDTH"
    COG_PLATFORM_WL_VIEW_HEIGHT="$KIOSK_VIEW_HEIGHT"
    export COG_PLATFORM_WL_VIEW_WIDTH COG_PLATFORM_WL_VIEW_HEIGHT
fi

# --webprocess-failure=restart recovers a renderer crash in place (no remap/flash).
exec /usr/bin/cog -P wl --webprocess-failure=restart http://localhost:80/kiosk
