# DipDesk 0.6.0

A Windows, Linux and macOS app for the NanoVNA, in the style of the DipStick firmware from DudeTested. It works with the stock NanoVNA-D firmware, and should work with the NanoVNA V2 family (S-A-A-2, SAA-2N, V2 Plus) and the LiteVNA as they come, so there is nothing to flash.

**Status: early version.** DipDesk has been tested on a real NanoVNA-H4 running stock NanoVNA-D firmware. The V2 protocol has also been tested on a NanoVNA V2 hardware revision 2 with firmware 1.3, including on macOS; other V2 revisions and the SAA-2N and LiteVNA have not been tested on real hardware. If a reading matters, check it against the NanoVNA's own screen. The Linux version has been tested on an AMD64 laptop running Linux Mint. It has not yet been confirmed on a Raspberry Pi. macOS is currently a preview; see [macOS implementation and validation](docs/macos.md).

![Antenna Check, with the SSB part of 20 m shaded (demo data)](docs/antenna-check.png)

![Multi-band Scan as a single sweep (demo data)](docs/single-sweep.png)

**New here? Read the [DipDesk User Guide](docs/DipDesk-User-Guide.pdf) (PDF, 32 pages).** It covers every screen, with pictures, plus trimming an antenna, troubleshooting and plain definitions.

## Run it on Windows

1. Run `DipDesk-x.y.z-Setup.exe`. It installs for your account only, needs no administrator password, and adds Start menu and desktop shortcuts. Or, to run it without installing, unzip `DipDesk-x.y.z-Windows.zip` and double-click `DipDesk.exe`.
2. The program is not signed, so Windows may say "Windows protected your PC". Choose *More info*, then *Run anyway*, if you are happy to.
3. Close NanoVNA Saver, switch on the NanoVNA and plug it in. DipDesk finds it and connects.
4. Choose **Calibrate**, then **HF all bands**, and follow the steps. Tick *Include PORT 2* if you want to measure filters.

No NanoVNA to hand? Press **TRY THE DEMO**. Demo calibrations and results are kept apart from real ones, and demo files are marked as simulated.

Needs 64-bit Windows 10 or 11. The window uses Microsoft Edge WebView2, which Windows 11 includes and most Windows 10 PCs already have. Without it, DipDesk opens in your web browser.

## Run it on Debian, Ubuntu or Raspberry Pi OS

1. Download the package for your computer. If you're not sure which, type `dpkg --print-architecture` in a terminal.

   | It says | Package | Typical computer |
   |---|---|---|
   | `amd64` | `dipdesk_x.y.z_amd64.deb` | An ordinary PC or laptop |
   | `arm64` | `dipdesk_x.y.z_arm64.deb` | Raspberry Pi with the 64-bit system |
   | `armhf` | `dipdesk_x.y.z_armhf.deb` | Raspberry Pi with the 32-bit system |

2. In a terminal, go to the folder it's in and install it: `sudo apt install ./dipdesk_x.y.z_arm64.deb`
3. Unplug the NanoVNA if it was plugged in, then plug it back in. Start DipDesk from the menu, or type `dipdesk`.

DipDesk opens in its own window if Chromium, Chrome, Edge or Brave is installed, and in your web browser if not. The package lets whoever is sitting at the computer use the NanoVNA. If you're told the account is not allowed to, such as over a remote connection, type `sudo usermod -aG dialout $USER` and restart.

On a small screen, such as a 1280 x 720 handheld, DipDesk uses a tighter layout. If the text is too small, hold Ctrl and press + to enlarge it, or Ctrl and 0 to put it back.

To remove it: `sudo apt remove dipdesk`. Your calibrations stay in `~/.config/DipDesk`.

## Run it on Fedora, openSUSE, RHEL and other RPM systems

The RPM packages hold the same program as the Debian ones. They have not yet been tested on an RPM system.

1. Download the package for your computer. If you're not sure which, type `uname -m` in a terminal.

   | It says | Package |
   |---|---|
   | `x86_64` | `dipdesk-x.y.z-1.x86_64.rpm` |
   | `aarch64` | `dipdesk-x.y.z-1.aarch64.rpm` |
   | `armv7l` | `dipdesk-x.y.z-1.armv7hl.rpm` |

2. In a terminal, go to the folder it's in and install it. Fedora and RHEL: `sudo dnf install ./dipdesk-x.y.z-1.x86_64.rpm`. openSUSE: `sudo zypper install ./dipdesk-x.y.z-1.x86_64.rpm`
3. Unplug the NanoVNA if it was plugged in, then plug it back in. Start DipDesk from the menu, or type `dipdesk`.

The package isn't signed, so zypper asks whether to install it anyway. To remove it: `sudo dnf remove dipdesk` or `sudo zypper remove dipdesk`.

## NanoVNA V2, SAA-2N and LiteVNA

New in 0.5.0, and **not yet tested on a real SAA-2N or LiteVNA**. They speak a different USB protocol from the H4, which DipDesk now handles too.

- DipDesk finds them by their USB ID (04b4:0008) and lists them as NANOVNA. On Windows 10 and 11 no driver is needed; on Windows 7 or 8, install the driver from the seller.
- While DipDesk uses a V2, its screen shows USB MODE. Its own screen comes back when you choose DISCONNECT.
- DipDesk measures up to 1500 MHz on them, as on the H4, though they go higher.
- DipDesk uses its own calibration. The calibration done on the V2's screen isn't used.

**LiteVNA limitations.** The LiteVNA uses the V2's protocol with additions, so DipDesk should find it and read from it, but:

- **It may measure the wrong frequencies.** The LiteVNA forgets its sweep settings when it goes idle, and DipDesk sends them only when they change. If a LiteVNA went idle while DipDesk was connected, it could sweep its own range with no error shown. Readings that look wrong, or don't change when the band does, are the sign: disconnect and connect again.
- It's named "NanoVNA V2_2" in the side panel rather than LiteVNA.
- DipDesk stops at 1500 MHz, though the LiteVNA goes to 6.3 GHz.

## Wireless: the DipDesk Bridge

New in 0.5.0, and **not yet tested on real hardware**. An ESP32-S3 board with the firmware in [bridge](bridge/README.md) passes the NanoVNA's USB connection through over Wi-Fi or Bluetooth LE. DipDesk's connect screen lists bridges it finds, under *Wireless, through the DipDesk Bridge*. See [bridge/README.md](bridge/README.md) for the boards, flashing and setup.

## Run it on macOS (preview)

DipDesk runs in a native Cocoa window, with the existing interface rendered by
WebKit. The universal app supports Apple Silicon and Intel Macs running macOS
13 or later. This is a preview build; it was tested with a NanoVNA V2 (hardware
revision 2, firmware 1.3), including real S11 and S21 sweeps with 101, 401 and
801 points.

1. Unzip `DipDesk-x.y.z-macOS.zip` and drag **DipDesk.app** to **Applications**
   (or `~/Applications` to install it for your account only).
2. Open DipDesk. Development builds are ad-hoc signed and not Apple-notarized,
   so macOS may ask you to confirm the first launch in **Privacy & Security**.
3. Connect the NanoVNA over USB. Select its `/dev/cu.*` port if automatic
   connection is not enabled. Press **TRY THE DEMO** to explore the interface
   without a device.
4. Calibrate in DipDesk before using readings. The V2 USB protocol does not
   provide the calibration stored on the instrument screen.

The V2 may appear as `/dev/cu.usbmodem*` and identify as `CDC_ACM Demo` in
macOS. That is the USB device descriptor; it does not mean readings are
simulated. Battery percentage is unavailable over the V2 protocol. Calibrated
RF accuracy still needs acceptance testing. See the [macOS implementation and
validation notes](docs/macos.md).

Settings and calibrations are in `~/Library/Application Support/DipDesk`;
exports are in `~/Documents/DipDesk`. Cmd+C/V/A work in text fields; use the
View menu to zoom, Cmd+W to close and Cmd+Q to quit.

Public Gatekeeper distribution requires Developer ID signing and Apple
notarization. Other V2 revisions, SAA-2N and LiteVNA have not been validated on
macOS; see the [macOS implementation and validation notes](docs/macos.md).

## Screens

| Screen | What it does |
|---|---|
| Antenna Check | SWR at your target, best SWR, most resonant frequency, 2:1 width, trim hint, live chart |
| Multi-band Scan | Best SWR in every band of a group, as a list or as a single sweep on one chart |
| Tune Mode | One frequency, live, with a meter and history |
| Charts | SWR, Smith, R + jX, return loss, over a band or any range |
| Cable Check | Length, loss on every band, distance to a short |
| Coax Test | A cable's impedance and velocity factor |
| Filter / S21 | Filter type, -3 dB points, insertion loss |
| Loss / Gain | What gets from PORT 1 to PORT 2 on the band in use, or wide, in dB |
| Choke Check | How much a common-mode choke blocks on 160m to 10m, 6m and 2m, rated good, okay or not effective |
| Saved Results | Keep a result and compare it with a live sweep |

Exports: Touchstone (.s1p, .s2p), CSV and a one-page picture, into `Documents\DipDesk`.

**Opening Touchstone files:** a .s1p or .s2p file, from DipDesk or another program, can be opened and shown on Antenna Check, Charts, Filter / S21 and Loss / Gain, as the file has it. Press OPEN TOUCHSTONE FILE on the connect screen or in Saved Results.

## Good to know

- **New to this?** Rest the mouse on a reading with a dotted underline for a plain definition. *Tool tips* in Settings turns these on or off.
- **Mode shading:** when you choose a MODE in Antenna Check, the graph shades that part of the band, from the ARRL band plan (Region 2) or the IARU plans (Regions 1 and 3). It is a guide, not a statement of what your license allows.
- **Reading a graph:** move the mouse over it to see the frequency and value at that point. *Graph readout* in Settings turns this on or off.
- **To update on Windows,** close DipDesk and run the newer installer. **To remove it,** use *Installed apps* in Windows Settings; it asks before deleting your calibrations.
- **Calibrations live on the computer**, in `%APPDATA%\DipDesk` on Windows or `~/.config/DipDesk` on Linux. The NanoVNA's own calibrations are never changed. Until you calibrate here, DipDesk uses the NanoVNA's own and marks it *NanoVNA CAL*.
- **Points** above the NanoVNA's own limit are measured as several sweeps joined together.
- **.s2p files** hold S11 and S21. The NanoVNA cannot measure S12 and S22, so they are written as zero.
- **Amplifiers:** never connect an amplifier's output to the NanoVNA without a suitable attenuator.
- Not included, because they belong to the device itself: firmware update, SD card, touch, brightness and jog settings.

## Build it

Install Go 1.22 or later, then run in this folder:

    go test .
    go build -ldflags "-s -w -H=windowsgui" -o DipDesk.exe .

To make the installer, put `DipDesk.exe` in `dist` and, with [NSIS](https://nsis.sourceforge.io) 3 that includes the 64-bit target, run:

    makensis -DVERSION=0.6.0 installer/dipdesk.nsi

To build the macOS universal bundle, on macOS with Xcode Command Line Tools
and Go 1.25 or later, run:

    sh installer/macos/build-app.sh

This produces `dist/DipDesk.app` and `dist/DipDesk-0.6.0-macOS.zip`.
Set `ARCHS=arm64` or `ARCHS=amd64` to build one architecture. Developer ID
signing and notarization use local keychain credentials:

    CODESIGN_IDENTITY="Developer ID Application: Your Name (TEAMID)" \
      NOTARY_PROFILE="your-keychain-profile" sh installer/macos/build-app.sh

Leave both variables unset for an ad-hoc signed local build. See the
[macOS implementation and validation notes](docs/macos.md).

To make the Debian packages, on Linux, run:

    sh installer/linux/build-deb.sh

and for the RPM packages (needs `rpmbuild`):

    sh installer/linux/build-rpm.sh

The user guide is built from `docs/guide` with `python3 docs/guide/build.py`.

Everything the app itself needs is in the folder, including the Bluetooth libraries in `third_party`. `DipDesk.exe -serve` starts it without a window; `-simulate` makes it act as a NanoVNA on standard input and output.

## Credits and license

The measurement methods, band plans, wording and look come from [DipStick](https://github.com/HamRadioDude/NanoVNA-DipStick) by Dude Tested and Friends, built on [NanoVNA-D](https://github.com/DiSlord/NanoVNA-D) by DiSlord and the original NanoVNA by edy555. The USB approach was checked against [NanoVNA-Saver](https://github.com/NanoVNA-Saver/nanovna-saver), and the V2's against the [NanoVNA V2 firmware](https://github.com/nanovna/NanoVNA-V2-firmware). DipDesk is an independent project, not made or endorsed by any of them.

GNU GPL v3 or later, with no warranty: see `LICENSE`. If you share the program, share its source too. Parts with their own licenses: go-webview2 and go-winloader (MIT and ISC style, in `third_party`), golang.org/x/sys (BSD), Atkinson Hyperlegible Next (SIL OFL, in `ui/fonts`).
