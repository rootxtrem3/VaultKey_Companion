# Test report

> **Historical record.** This report was captured for the `0.1.0` build and
> predates the current `0.1.1` GTK/firmware work. Treat it as a past snapshot,
> not as the current verification state. See `PROGRESS.md` for the current
> status and rerun `go test ./...` plus `test/integration/run.sh` before relying
> on any figure below.

Date: 2026-11-21

## Verdict

| Area | Result |
|---|---|
| `gofmt` | clean |
| `go vet ./...` | pass |
| Unit tests (`go test ./...`, GTK smoke skipped without a display) | pass |
| Race detector (`go test -race ./...`) | pass |
| PTY CLI integration checks | 55 / 55 pass |
| PTY hidden-prompt checks | 18 / 18 pass |
| PTY session checks | 35 / 35 pass |
| Desktop build (`make app`) | pass |
| Desktop UI tests (`make app-test`) | pass |
| GTK shell smoke test (`make app-smoke`) | pass |
| Firmware-backed PTY checks (`make firmware-sim-test`) | pass |
| Cross-builds, 6 targets | pass, checksums verified |
| Release checksums | `SHA256SUMS` verifies |
| Physical rev-D hardware | **not tested (no board available)** |

The binary under test was built with:

```text
vaultkey 0.1.0 (commit unknown, built 2026-11-14T20:34:01Z)
go1.27.4 linux/amd64, CGO_ENABLED=0, -trimpath, stripped
```

The original CLI record was captured before the repository gained history; the
desktop build now records `b5530f2` as its commit.

## Environment

```text
OS:      Linux 7.2.15-arch1-1 x86_64
Go:      go1.27.4 linux/amd64
Serial:  no /dev/ttyACM* or /dev/ttyUSB* present
Device:  no physical VaultKey rev-D available
```

The firmware source and `docs/USB_PROTOCOL.md` were used as the protocol
reference. No firmware, PCB, or enclosure files were modified.

## Unit tests

### `internal/vaultkey` (21 functions)

Protocol:

- `HELLO` request shape (`v`, `id`, `cmd`) and identity decoding.
- Device error mapping (`ok:false`, error code, `detail`).
- Fragmented responses and blank-line tolerance.
- Mismatched request IDs, malformed JSON, and missing `ok` become
  `ProtocolError`.
- Oversized requests and reserved field names are rejected locally.
- Mutating timeout and mutating write failure produce `*AmbiguousError`.
- Non-mutating timeout and write failure are not ambiguous.
- Read timeout is reported as `context.DeadlineExceeded`.
- Close reports `ErrClosed` on later calls.
- Add-credential field transfer and `entry_id` validation.
- List page decoding.

Validation:

- Credential byte limits for service, username, password, URL, notes.
- Required fields and invalid UTF-8.
- TOTP URI prefix, label presence, and length limit.
- DS1307 UTC range 2000-2099.
- HID-typeable ASCII set (printable, tab, newline, backspace).

### `internal/cli` (7 functions)

- Global option parsing before/after the command, `--opt=value`, environment
  fallbacks, and the `--` terminator.
- Timeout bounds and malformed durations.
- One-line stdin reading, CRLF handling, and empty input. Exact-limit content
  is accepted with or without a trailing LF/CRLF; content one byte over the
  limit is rejected.
- Device error code to exit-code mapping.
- `--all` pagination: 30 entries over two pages, no duplicate IDs, totals
  preserved.

### `internal/prompt` (2 functions)

- `readLimitedLine` applies the same maximum-content semantics as stdin:
  exactly the limit in bytes is accepted with LF, CRLF, or no terminator, and
  one extra byte is rejected.
- Empty input reports `io.EOF` rather than an empty secret.

### Commands

```sh
make check
```

Result: exit 0. `go test -race` also reports no data races.

## Integration checks

Because no hardware was available, the CLI was run against
`test/integration/sim.py`, a test-only simulator that creates a real PTY pair
and implements protocol v1. It is not linked into the binary and has no
production code path. Unit and integration tests use the same request
framing, correlation, pagination, and error handling as a real device
connection.

Simulator fidelity:

- Random non-zero 32-bit entry IDs, as allocated by the firmware.
- `device_locked` and `provisioning_not_authorized` gating; entry counts are
  hidden while unauthorized.
- Status keys match `Application::handleUSBCommand`: `locked`, `rtc`,
  `storage`, `startup`, `display`, `button_event_drops`, `usb_driver`,
  `usb_mounted`, `cdc`, `hid`, `provisioning`, and conditional
  `credentials`/`totp`.
- `DELETE_ENTRY` returns `delete_failed` for unknown IDs.
- A configurable dropped response exercises the ambiguous-write path without
  blocking unrelated commands.
- Firmware request limits, page size, offset, query folding, and local
  validation are mirrored.

What the simulator does **not** model: USB enumeration, HID output, RTC
hardware, AES-GCM storage, power loss, or the device UI.

### CLI checks (`check_cli.sh`, 55 assertions)

| Group | Checks |
|---|---|
| Identity/discovery | text and JSON `info`, port/product/protocol assertions, device probing |
| Status/doctor | locked/unlocked/authorized states, entry counts hidden when unauthorized, doctor warnings |
| Clock | `time get`, `time set --unix`, `time set --rfc3339`, device echo and verification, out-of-range rejection |
| Listing | text/JSON pages, query filter, `--all` pagination, updated label visible |
| Credentials | stdin password, random `entry_id`, non-ASCII HID warning, full replacement |
| TOTP | valid import, invalid scheme rejected locally, delete by returned ID |
| Delete | credential and TOTP success, unknown ID exits 8, invalid type exits 2 |
| Lock/auth | lock JSON, status after lock, list exits 4, unauthorized management exits 5, lock allowed while unauthorized |
| Ambiguous write | dropped `LOCK_DEVICE` exits 7 with the "may have been applied" warning |
| Errors | unknown command, missing command, missing port, oversized service, empty stdin, bad type, bad time |
| Watch | JSON Lines emitted, SIGINT exits 130 |

Result:

```text
RESULT: 55 passed, 0 failed
```

### Hidden-prompt checks (`check_prompts.py`, 18 assertions)

Each case runs the real binary on a PTY with a controlling terminal.

- Add-credential with two prompts exits 0 and prints an entry ID.
- Terminal `ECHO` is off while the prompt is active and restored afterwards.
- The typed password is absent from the whole transcript, including `--debug`
  output.
- Mismatched confirmation exits 2 before connecting; both secrets stay
  unprinted; echo is restored.
- Invalid non-secret metadata (missing service) exits 2 before the password
  prompt, so no password is consumed.
- Ctrl-C at the password prompt exits 130 and restores echo.
- TOTP URI prompt hides the Base32 secret, adds the entry, and restores echo.

Result:

```text
RESULT: 18 passed, 0 failed
```

Reproduce with:

```sh
make integration
```

## Cross-builds

`make release` produced:

| Target | Format | Size |
|---|---|---:|
| linux/amd64 | ELF 64-bit x86-64, statically linked, stripped | 2.9 MB |
| linux/arm64 | ELF 64-bit ARM aarch64, statically linked, stripped | 2.8 MB |
| darwin/amd64 | Mach-O 64-bit x86_64, PIE | 2.9 MB |
| darwin/arm64 | Mach-O 64-bit arm64, PIE | 2.8 MB |
| windows/amd64 | PE32+ console, x86-64 | 3.0 MB |
| windows/arm64 | PE32+ console, ARM64 | 2.8 MB |

All six binaries are `CGO_ENABLED=0`, built with `-trimpath` and
`-ldflags '-s -w'`. `sha256sum -c SHA256SUMS` passes for all six. Only the
Linux amd64 binary was executed; the others were format-verified, not run.

## Security checks

- The CLI path remains cgo-free; the native desktop module adds the gotk4
  bindings and their Go support dependency.
- No `--password` or `--uri` flag exists; secrets enter via hidden prompt or
  stdin/file. `grep` over the flag definitions confirms only
  `--password-stdin`, `--uri-stdin`, and `--uri-file`.
- Debug logging records command names, byte counts, and success only. The
  prompt transcript test confirms no secret appears in `--debug` output.
- Mutating write failures and timeouts are classified as ambiguous; tests
  cover both. The CLI prints a warning and never retries.
- Terminal echo is restored on success, mismatch, and SIGINT; verified with
  `tcgetattr` on the PTY slave.
- The request limit is enforced locally before writing; the device also
  enforces 2048 bytes.
- Response IDs must match the request; mismatches and malformed responses fail
  closed with exit 6.
- Error messages contain field names and limits, not field values. Device
  `detail` text is only used for TOTP parse hints.
- Production launches never enable a simulator implicitly. Simulator discovery
  requires the explicit `VAULTKEY_SIMULATOR_PORT` development environment
  variable, and the UI keeps a persistent simulated-device warning visible.
- Simulation-only secret responses are never logged, remain unavailable on
  physical devices, are masked initially, and reach the clipboard only through
  an explicit Copy action.

## Desktop application

Verified on 2026-11-21 with GTK 4 through the gotk4 Go bindings. The shell runs
as a native `GtkApplication` window; no browser, WebKit, JavaScript, or Electron
runtime is involved.

- `make app` builds `bin/vaultkey-companion` with cgo and links against the
  system GTK4 libraries.
- `make app-test` passes for `internal/ui`, `internal/uistate`,
  `internal/config`, and `internal/usbdev`.
- `make app-smoke` launches the real GTK shell under Xvfb, activates all
  construction paths, and closes it cleanly.
- All five pages were rendered at 900x600 and 1120x720. Overview, USB, and
  Settings scroll to reveal lower content at the minimum size; Vault and
  Authenticator keep their detail actions visible in a compact grid and remain
  scrollable.
- The Settings update-check dialog was opened and verified as a native GTK
  dialog.

Hardware-dependent paths remain unverified. Connect, status polling,
credential/TOTP mutations, RTC reads/writes, and lock were exercised against
the firmware-backed host simulator, not a rev-D board.

## Firmware-backed simulator

`make firmware-sim-test` compiles the real firmware `Application`,
`USBProtocol`, authentication, credential/TOTP managers, URI parser, record
codec, crypto, and time sources against Linux host adapters. The resulting
binary communicates with the unchanged Go client through a PTY.

Verified operations:

- HELLO, status, time, and seeded paginated label listing;
- repeated credential additions without an unintended lock;
- TOTP URI import through the firmware parser;
- simulation-only credential detail readback, masked Show/Copy UI controls, and
  complete-replacement editing;
- simulation-only TOTP secret readback and a code generated by the firmware
  TOTP manager;
- credential and TOTP deletion;
- host-clock synchronization; and
- lock, authorization revocation, and locked status.

The GTK application was also rendered while connected. The persistent
simulator banner, firmware/hardware suffixes, authorized state, three seeded
credential labels, and two seeded authenticator labels were verified.

The run exposed two firmware issues that require host-only compatibility shims:
ArduinoJson's `variant | nullptr` overload resolves string fields to null, and
the idle check can unsigned-underflow when CDC activity advances
`lastActivityMs_` after `now` was captured. Details are in
`docs/FIRMWARE_SIMULATOR.md`. Neither firmware source nor the built device image
was changed.

## Not tested

These remain open until a physical rev-D unit is available:

1. USB composite enumeration (CDC + HID) on Linux, macOS, and Windows.
2. Real CDC open/close, line discipline, and unplug/replug behavior.
3. The on-device PIN unlock and **USB Functions -> Authorize CDC 5 min**
   workflow, including the five-minute expiry.
4. Firmware AES-GCM storage, PIN envelope, RTC, LittleFS, and fault paths.
5. Actual HID typing of stored ASCII credentials and the non-ASCII warning.
6. Full 128-credential + 128-TOTP pagination against firmware storage.
7. Windows runtime behavior: DCB configuration, SERIALCOMM enumeration,
   `CONIN$` prompts, and Ctrl-C handling.
8. macOS runtime behavior: termios and `/dev/cu.usbmodem*` discovery.
9. Permission failures (`uucp`/`dialout`), udev rules, and driver binding.
10. Long-run `watch` stability and device disconnect during a mutating
    command.
11. Fuzzing of the response parser and TOTP URI parser beyond the unit cases.

The simulator cannot substitute for these. Treat hardware validation as the
next milestone before distributing binaries.
