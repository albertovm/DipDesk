# macOS implementation and validation

## Design

The macOS port adds `platform_darwin.go` and a small Objective-C bridge in
`platform_darwin.m`. Measurement, calibration, saved results, exports, the local
HTTP API and all embedded HTML/CSS/JavaScript remain shared with Windows/Linux.
There is no Electron runtime, external browser, or custom USB driver.

- IOKit enumerates USB serial services using their callout (`/dev/cu.*`) paths.
  USB VID/PID 0483:5740 (H/H4) and 04b4:0008 (V2) are prioritized. Other USB serial
  devices remain available for manual selection. Port enumeration is refreshed
  by the existing interface, so reconnecting does not require restarting.
- Darwin termios configures 115200 baud, 8N1, raw binary I/O, no flow control,
  exclusive access and DTR/RTS. Devices without modem-line ioctls (including
  pseudo-terminals) may return ENOTTY; raw I/O remains usable. Reads time out
  after 50 ms, writes after two seconds, using Go's pollable nonblocking files.
- Cocoa and WKWebView run on the initial OS thread. The native event loop
  returns to Go on window close or Cmd+Q so `disconnect()` can restore the
  NanoVNA state. Native menus handle editing and zoom. Other HTTP(S) origins
  open in the system browser instead of replacing the measurement interface.
- A per-settings-directory flock prevents duplicate measurement sessions.
  A second launch checks the existing instance through its local API, then
  activates it by PID. Finder also reactivates the app through Cocoa's reopen
  handler. If native activation is unavailable, the existing session can open
  in a browser.
- Settings use Go's standard macOS configuration directory under
  `~/Library/Application Support/DipDesk`. Exports go to `~/Documents/DipDesk`.
  The app is not App Sandbox enabled; no Linux dialout group or udev rule applies.

## Build and CI

Run `sh installer/macos/build-app.sh` on macOS with Go 1.25+, Xcode Command Line
Tools, and a working macOS SDK. The minimum deployment target is macOS 13.0.
The script builds arm64 and amd64 with CGO, combines them with `lipo`, includes
an icon generated from the existing DipDesk design, the GPL license and user
guide, signs the bundle and writes a ZIP with `ditto`.

The macOS workflow runs race-enabled tests, `go vet`, builds the universal app,
checks its architectures and uploads the ZIP as a workflow artifact. It does not
publish a release or merge the preview automatically. Linux/Windows packaging
is unchanged. No new third-party runtime dependency is added.

A local build is ad-hoc signed. A public release should use Developer ID signing
and Apple notarization. Set `CODESIGN_IDENTITY` and `NOTARY_PROFILE` as documented
in the README; signing credentials stay in the local keychain, not the source.
The build script enables hardened runtime for Developer ID signing, submits the
ZIP to Apple and staples the accepted notarization ticket before final packaging.
No signing account or notarization credentials are included in this repository.

## Automated checks

`go test -race ./...` runs the shared measurement tests and Darwin-specific tests.
The pseudo-terminal test requires Python 3 (available on GitHub's macOS runner):
it configures a real macOS PTY, checks an idle read timeout and verifies that
binary bytes including CR/LF, XON/XOFF, NUL and 0xff survive a round trip.
Non-callout paths are rejected before opening a port.

A PTY cannot establish that a NanoVNA's firmware or USB bridge behaves correctly.
A successful cross-build also does not establish Intel runtime compatibility.

## Acceptance checklist before a stable macOS release

Record Mac model/CPU, macOS version, NanoVNA model and firmware for each run.

- [ ] Launch from Finder on Apple Silicon and Intel; verify icon, native window,
      menus, zoom, keyboard shortcuts and every screen in demo mode.
- [ ] Confirm real USB detection and automatic/manual connection, with no driver
      installation on a supported NanoVNA-H/H4 running NanoVNA-D firmware.
- [ ] Verify exclusive access and readable errors while another program owns
      the device. Check permission-denied and unplugged-device errors.
- [ ] Run S11 and S21 calibration, restart and verify persisted calibration.
- [ ] Compare Antenna Check, Multi-band Scan (including joined sweeps), Tune Mode,
      charts, Cable Check, Coax Test and Filter/S21 with the device/reference app.
- [ ] Unplug during a sweep, reconnect and recover without restarting.
- [ ] Save/reload/compare results. Export CSV, Touchstone and PNG; verify contents
      and Finder opening, including macOS Documents-folder permission prompts.
- [ ] Close, Cmd+Q and relaunch while connected; verify device state restoration
      and absence of a background process. A second launch should focus the
      existing window. Test custom `-data`, `-out` and `-serve` modes as needed.
- [ ] Test the signed/notarized ZIP on a clean Mac with normal Gatekeeper enabled.

Until completed, this port is a preview; transport checks do not establish calibrated measurement accuracy.

## NanoVNA V2 protocol

`device_v2.go` adds a shared register/FIFO backend. Detection accepts the V2's
INDICATE response (`2`) instead of requiring the H/H4 text prompt. Register reads
verify device variant 2 and protocol 1 and reject bootloader mode. No firmware
update, persistent setting write or calibration-slot write is performed.

Sweeps set start frequency, integer-Hz step, point count and one value per
frequency, then clear stale FIFO data. FIFO packets are checked for integrity,
valid indices and a nonzero reference wave; S11 and S21 are obtained by complex
division by that reference. Collection starts at index zero and requires a
complete sweep, even if the FIFO initially starts in the middle. Up to 401 points
are acquired per segment; the existing backend joins larger sweeps and averages
passes. USB transactions are bounded; cancellation is checked between batches.
The uniform frequency step is rounded to the nearest integer Hz, so each segment
can differ from the requested ideal grid by up to half a Hz per step. The app
retains its existing 1500 MHz maximum; the V2 backend also enforces a 50 kHz floor.

V2 USB data never includes the screen's user calibration. The app marks readings
uncalibrated until the user completes calibration in DipDesk. It does not report
the screen calibration as active, and battery percentage is unavailable through
this protocol. On disconnect, register 0x26 is set to 2 to return to the device UI;
the saved calibration slots remain untouched.

References: [manufacturer protocol, Appendix II](https://www.nanorfe.com/nanovna-v2-user-manual.html)
and [firmware FIFO implementation](https://github.com/nanovna-v2/NanoVNA2-firmware).

### Validation performed

- macOS 27.2.1 / Apple Silicon: native Cocoa/WebKit launch and USB serial enumeration.
- All ten screens mounted in an isolated WebKit demo session without JavaScript
  errors. Nonempty antenna results, saved results, CSV, Touchstone and PNG report
  output were verified.
- `go test -race ./...` and `go vet ./...` passed. Darwin PTY tests cover binary
  round trips and read timeouts. V2 protocol tests cover fragmented replies,
  signed complex normalization, joined/averaged sweeps, invalid checksums and
  indices, missing reference, cancellation, bootloader rejection and USB-mode exit.
- Universal arm64/x86_64 build and staged bundle signature verification passed.
  Linux and Windows cross-builds passed. Intel execution and notarization have
  not been tested.
- A connected NanoVNA V2 (hardware 2, firmware 1.3), presented by macOS as
  `/dev/cu.usbmodemDEMO1`, passed identification and real S11/S21 transport tests at 101, 401 and 801 points,
  including a successful reconnect after unplugging.
  The USB product name "CDC_ACM Demo" does not mean simulated measurements.
  No calibration kit or known RF reference was used, so calibrated accuracy
  remains unverified.
