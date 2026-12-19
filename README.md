# DipDesk 0.2.6

A Windows app for the NanoVNA, in the style of the DipStick firmware. It works with the stock NanoVNA-D firmware, so there is nothing to flash.

**Status: early version, tested on a real NanoVNA** running stock NanoVNA-D firmware. Only one model has been tried so far, so others may not work. If a reading matters, check it against the NanoVNA's own screen.

![Antenna Check, with the SSB part of 20 m shaded (demo data)](docs/antenna-check.png)

![Multi-band Scan as a single sweep (demo data)](docs/single-sweep.png)

**New here? Read the [DipDesk User Guide](docs/DipDesk-User-Guide.pdf) (PDF, 24 pages).** It covers every screen, with pictures, plus trimming an antenna, troubleshooting and plain definitions.

## Run it

1. Run `DipDesk-x.y.z-Setup.exe`. It installs for your account only, needs no administrator password, and adds Start menu and desktop shortcuts. Or, to run it without installing, unzip `DipDesk-x.y.z-Windows.zip` and double-click `DipDesk.exe`.
2. The program is not signed, so Windows may say "Windows protected your PC". Choose *More info*, then *Run anyway*, if you are happy to.
3. Close NanoVNA Saver, switch on the NanoVNA and plug it in. DipDesk finds it and connects.
4. Choose **Calibrate**, then **HF all bands**, and follow the steps. Tick *Include PORT 2* if you want to measure filters.

No NanoVNA to hand? Press **TRY THE DEMO**. Demo calibrations and results are kept apart from real ones, and demo files are marked as simulated.

Needs 64-bit Windows 10 or 11. The window uses Microsoft Edge WebView2, which Windows 11 includes and most Windows 10 PCs already have. Without it, DipDesk opens in your web browser.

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
| Saved Results | Keep a result and compare it with a live sweep |

Exports: Touchstone (.s1p, .s2p), CSV and a one-page picture, into `Documents\DipDesk`.

## Good to know

- **New to this?** Rest the mouse on a reading with a dotted underline for a plain definition. *Tool tips* in Settings turns these on or off.
- **Mode shading:** when you choose a MODE in Antenna Check, the graph shades that part of the band, from the ARRL band plan (Region 2) or the IARU plans (Regions 1 and 3). It is a guide, not a statement of what your license allows.
- **Reading a graph:** move the mouse over it to see the frequency and value at that point. *Graph readout* in Settings turns this on or off.
- **To update,** close DipDesk and run the newer installer. **To remove it,** use *Installed apps* in Windows Settings; it asks before deleting your calibrations.
- **Calibrations live on the PC**, in `%APPDATA%\DipDesk`. The NanoVNA's own calibrations are never changed. Until you calibrate here, DipDesk uses the NanoVNA's own and marks it *NanoVNA CAL*.
- **Points** above the NanoVNA's own limit are measured as several sweeps joined together.
- **.s2p files** hold S11 and S21. The NanoVNA cannot measure S12 and S22, so they are written as zero.
- **Amplifiers:** never connect an amplifier's output to the NanoVNA without a suitable attenuator.
- Not included, because they belong to the device itself: firmware update, SD card, touch, brightness and jog settings.

## Build it

Install Go 1.22 or later, then run in this folder:

    go test .
    go build -ldflags "-s -w -H=windowsgui" -o DipDesk.exe .

To make the installer, put `DipDesk.exe` in `dist` and, with [NSIS](https://nsis.sourceforge.io) 3 that includes the 64-bit target, run:

    makensis -DVERSION=0.2.6 installer/dipdesk.nsi

The user guide is built from `docs/guide` with `python3 docs/guide/build.py`.

Everything the app itself needs is in the folder. `DipDesk.exe -serve` starts it without a window; `-simulate` makes it act as a NanoVNA on standard input and output.

## Credits and license

The measurement methods, band plans, wording and look come from [DipStick](https://github.com/HamRadioDude/NanoVNA-DipStick) by Dude Tested and Friends, built on [NanoVNA-D](https://github.com/DiSlord/NanoVNA-D) by DiSlord and the original NanoVNA by edy555. The USB approach was checked against [NanoVNA-Saver](https://github.com/NanoVNA-Saver/nanovna-saver). DipDesk is an independent project, not made or endorsed by any of them.

GNU GPL v3 or later, with no warranty: see `LICENSE`. If you share the program, share its source too. Parts with their own licenses: go-webview2 and go-winloader (MIT and ISC style, in `third_party`), golang.org/x/sys (BSD), Atkinson Hyperlegible Next (SIL OFL, in `ui/fonts`).
