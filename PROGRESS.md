# VaultKey Companion progress

Updated: 2026-11-30 (v0.1.1)

## Current direction

The desktop client is a native GTK4 application written in Go. Qt/QML was
abandoned after the Qt application failed to load; the GTK application is the
current UI. The browser connector, browser extensions, and the legacy web
design reference have been removed from this repository at the user's request.
`ui/index.html` remains as the standalone UI sample.

## Companion application

- Entry point: `cmd/vaultkey-gui`; build target: `make app`; executable:
  `bin/vaultkey-companion`.
- GTK pages cover Overview, Entries/Vault, Add Credential, TOTP,
  Activity, USB diagnostics, and Settings. The sidebar is collapsible and can
  be resized while expanded.
- The client uses the shared Go session and protocol packages to communicate
  with the key over CDC serial. It supports device discovery, status/diagnostic
  views, credential add/list/replace/delete, TOTP import, clock sync, and
  locking.
- Credential details can be read while the key is physically unlocked and
  CDC provisioning is authorized. The UI masks secret fields by default and
  uses explicit reveal/copy actions. Details are cleared when leaving the
  selected entry or locking/disconnecting.
- A firmware-backed simulator is opt-in (`make app-sim`) and clearly marked;
  its temporary credentials are not hardware credentials.

## Firmware work and device boundary

The neighboring `../VaultKey_Firmware` checkout has uncommitted changes in
`src/core/Application.cpp`, `src/usb/USBProtocol.cpp`, `platformio.ini`,
`docs/USB_PROTOCOL.md`, and `docs/SECURITY.md`.

Those changes add a `GET_CREDENTIAL` response for full credential fields after
the existing physical unlock and CDC provisioning checks. The USB protocol
layer clears copied secret strings after encoding the response. The companion
uses this command for its Vault detail view. This is a real protocol change,
not a simulator-only feature. Firmware has not been built or flashed here,
and secret readback has not been checked on an ESP32-S3 board.

## Browser connector removal

Removed from this project in this change:

- GTK Browser Connect navigation/page, native IPC handling, and local socket.
- Native messaging host, Firefox/Chromium extension source, and installer.
- Browser-specific build targets, setup documentation, styles, and activity
  logging entry point.

This leaves the companion's direct Vault UI credential functionality intact.
The previously installed host binary, staged extension files, and generated
Firefox/Chromium native-host manifests were removed from this machine as part
of this cleanup. A temporary unpacked extension may still be listed in a
running Firefox session/profile; remove it through Firefox's extension UI if
it is still present.

## Verification and known gaps

- `make firmware-sim-test` passed after updating its readback assertion to send
  the real firmware `GET_CREDENTIAL` command. It verifies the updated username,
  password, URL, and notes, then locks the simulated device and confirms
  `GET_CREDENTIAL` returns `device_locked`.
- After removing the browser integration, `go test ./... -count=1` passed for
  all Go packages. gotk4 emitted compiler warnings about its generated C
  `free` wrappers, but they did not fail the build or tests.
- `scripts/verify.sh` (added in 0.1.1) runs the whole pipeline in one shot:
  gofmt, vet, CLI and GTK builds, unit tests, race tests, the Xvfb GTK smoke
  test, the PTY integration suite, and the firmware-backed simulator. Windows
  and DLL targets are excluded.
- The GTK smoke test now passes under `xvfb-run`, so the earlier "could not
  open GTK" gap is closed on this host.
- Session and controller coverage was added for physical `credentials.get`
  (`GET_CREDENTIAL`) reads, including the unauthenticated rejection path.
- Before removal, a framed native-messaging request returned
  `VaultKey Companion is not running` because this execution session had no
  live companion socket. A live Firefox popup delivery was never verified;
  browser integration is now removed and is no longer a supported feature.
- The current command environment could not open GTK on the provided display;
  no hidden or offscreen window was used.
- The simulator is a Linux PTY host build of real firmware sources, not an
  ESP32 CPU/peripheral emulator. No physical ESP32-S3 / VaultKey was attached
  for validation. PlatformIO and ESP32 emulator executables were not installed
  in this environment, so no ESP32-target image was built or run.
- The checked-in `docs/TEST_REPORT.md` predates the current UI and firmware
  work; its historic results do not validate the changes listed here.

## Next work

1. Build and run the GTK app in the user's desktop session.
2. Build the firmware with PlatformIO for the configured ESP32-S3 target.
3. Flash only after reviewing the target port and preserving the existing
   device-data/authorization safeguards; then verify unlock, CDC authorization,
   credential readback, and lock behavior on hardware.
4. Update the test report with results from the current source and actual
   hardware. The user has previously requested to execute compile/run commands
   personally.
