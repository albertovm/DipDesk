# macOS implementation and validation

## Design

The macOS port adds `platform_darwin.go` and a small Objective-C bridge in
`platform_darwin.m`. Measurement, calibration, saved results, exports, the local
HTTP API and all embedded HTML/CSS/JavaScript remain shared with Windows/Linux.
There is no Electron runtime, external browser, or custom USB driver.

- IOKit enumerates USB serial services using their callout (`/dev/cu.*`) paths.
  USB VID/PID 0483:5740 is prioritized, just as on Windows/Linux. Other USB serial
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

Until completed, macOS support remains a preview; the measured port and full calibration acceptance checklist are recorded above.

## Compatibility with DipDesk 0.6.0

This macOS port is rebased on upstream 0.6.0. It uses that release's shared
NanoVNA V2/LiteVNA protocol implementation, including its FIFO checksum handling,
older-firmware workaround, supported board revisions and LiteVNA battery query.
The earlier fork-specific V2 backend was dropped during the rebase. Hardware
validation in this fork remains the NanoVNA V2 hardware revision 2 / firmware
1.3 connected as `/dev/cu.usbmodemDEMO1`; it completed S11/S21 transfers at
101, 401 and 801 points and was reconnected after unplugging. LiteVNA and other
V2 hardware revisions have not been tested on macOS.

The upstream 0.6.0 bridge and calibration features remain in the shared
application. Their existing platform support is retained. The native macOS
bundle and local serial implementation do not replace or rework those features.

Validation against the rebased source on Apple Silicon / macOS 27.2.1:
`go test -race ./...` passed; `go vet ./...` passed; a Darwin/Intel Go binary
cross-build passed; and the universal Cocoa/WebKit bundle build completed. The
physical-device validation above covers V2 USB communication and sweep transfer;
it does not replace the full release checklist. GitHub Actions uses the
`macos-26` hosted runner to repeat the automated checks and upload a build
artifact.
