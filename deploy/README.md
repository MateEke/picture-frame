# Deployment internals (Raspberry Pi)

End-user installation, requirements, options, and first setup live in the documentation:
<https://pictureframe.ekemate.hu/getting-started/install/>. The installer (`install.sh`) handles all
of it, and `install.sh --help` lists every flag.

This file covers the system-level details behind that install: how the kiosk stack is wired, and the
gotchas worth knowing when maintaining or debugging a deployment.

## Display backends

- **`wlopm` (default, recommended).** Full KMS (`dtoverlay=vc4-kms-v3d`) via the labwc compositor,
  with screen power through `wlr-output-power-management-v1` (real DPMS that keeps the output
  configured). The installer also pins an HDMI connector in `cmdline.txt` so a DPMS-off panel does
  not drop the output. DSI and DPI panels have no hotplug detect, so they are not pinned. At runtime
  the backend switches every output except `display.output` off with `wlr-randr`, so a phantom or
  second screen can't take the kiosk. Units: `labwc.service`, `kiosk-browser.service` (cog as a
  labwc client), and `kiosk-backend.service`. labwc and the browser are separate services
  (not `cage -- cog`), so a cog crash restarts only cog while labwc holds the panel power state, and
  a manually-off screen does not flash back on.
- **`vcgencmd` (legacy fallback, `--display-backend vcgencmd`).** cog on DRM/GBM with no compositor
  (`dtoverlay=vc4-fkms-v3d` plus `gpu_mem=128`), screen power via `vcgencmd`. Lighter on RAM and CPU,
  but it showed occasional full-Pi instability in testing that the wlopm path does not, so prefer
  wlopm. Units: `kiosk-browser-drm.service` and `kiosk-backend.service`.

Do **not** use `wlr-randr --off` for screen power: it disables the output, tearing it out of the
layout (a modeset flash plus view-placement errors).

## Notes and gotchas

- **Kiosk viewport / panel inset.** By default cog fills the panel's native mode. To render into a
  centered sub-region of the output (for example to stay inside a TV's overscan without changing
  the output mode), uncomment `KIOSK_VIEW_WIDTH` and `KIOSK_VIEW_HEIGHT` in
  `kiosk-browser.service` and restart it. Values are logical pixels after `display.rotation`, so
  swap width and height at 90/270. The kiosk reports the real viewport aspect, so split-screen
  pairing follows the sub-region. The window is borderless and centered by labwc; the rest of the
  panel is the compositor background.
- **Shared socket.** Both the browser and backend point at `XDG_RUNTIME_DIR=/run/picture-frame` and
  `WAYLAND_DISPLAY=wayland-0`, the socket labwc creates. If `ls /run/picture-frame` shows a different
  name, update `WAYLAND_DISPLAY` in `kiosk-browser.service` and `kiosk-backend.service`.
- **0700.** `RuntimeDirectoryMode=0700` is required. libwayland rejects a 0755 `XDG_RUNTIME_DIR`
  ("Unable to open Wayland socket: Invalid argument").
- **Seat.** labwc and cog run as `User=` system services with no login session, so libseat needs
  **seatd** (installed and enabled by install.sh, ordered before the compositor). Without it both the
  logind and builtin backends fail ("Could not get primary session" / "Could not open tty0"). No
  group change is needed on Debian.
- **Bluetooth / BLE sensors.** Fresh Pi OS soft-blocks Bluetooth via rfkill, so a configured BLE
  sensor fails with "adaptor is not powered". install.sh runs `rfkill unblock bluetooth` (persisted
  by systemd-rfkill), and BlueZ then auto-powers the adapter. The adapter is selected by
  `bluetooth_adapter` (`hciN`) in config, and a USB dongle's index depends on enumeration order.
- **Automatic OS security updates.** On by default (a prompt, or `--no-unattended-upgrades` to skip).
  install.sh installs `unattended-upgrades` and turns on the periodic run via debconf, and it adds no
  origins of its own, so Debian's security-only default stands. There is **no** auto-reboot policy:
  userspace fixes apply live, while kernel fixes wait for the next power cycle rather than forcing a
  Zero through a multi-minute, screen-flashing reboot. This is separate from the app's own
  self-updater (`[updater]` in `config.toml`).
- **Host power (polkit).** Reboot and shutdown go through systemd-logind over D-Bus, so the backend
  needs no capability of its own: PID 1 does the work. But systemd's shipped login1 policy grants
  those actions unconditionally only to an *active local session*, and a `User=` system service has
  no logind session at all, so polkit falls through to `auth_admin_keep` and denies it with no auth
  agent to ask. `polkit/50-pictureframe-power.rules` grants the four `login1` actions to the service
  user (`-ignore-inhibit` deliberately excluded). Without the file, `CanReboot`/`CanPowerOff` answer
  `challenge`, the backend reports the actions unsupported, and neither the HA buttons nor the admin
  UI buttons appear. **An in-place self-update does not install this file** — upgrading frames must
  re-run install.sh to get the buttons.
- **Persisted intent.** The backend stores the manual on/off state in
  `@@INSTALL_DIR@@/screen-state` (flag `-screen-state`) so a manually-off screen stays off across a
  backend restart. The screen schedule records its progress in `@@INSTALL_DIR@@/schedule-state`
  (flag `-schedule-state`), so a restart applies a missed off or on time without replaying one it
  already applied.
- **Uploads / PrivateTmp.** `ProtectSystem=strict` makes the host `/tmp` read-only,
  so upload multipart spills fail ("read-only file system"). `PrivateTmp=true` gives
  the backend its own writable `/tmp` (a private tmpfs, wiped on restart).
