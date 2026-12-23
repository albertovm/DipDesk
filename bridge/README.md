# DipDesk Bridge

The DipDesk Bridge lets DipDesk use a NanoVNA without a USB cable to the computer.
It is a small ESP32-S3 board running this firmware. The NanoVNA plugs into the
board's USB socket, and DipDesk reaches the board by **Wi-Fi** or **Bluetooth LE**.

The bridge passes the NanoVNA's USB connection through unchanged, so every DipDesk
screen works just as it does over a cable. One program can use the NanoVNA at a time.

> **Status:** this firmware has been built but not yet tested on real hardware.

## What you need

One of these boards:

| Board | Screen | Notes |
|---|---|---|
| **Espressif ESP32-S3-USB-OTG** (recommended) | 240 × 240 colour | Has a USB-A socket for the NanoVNA, buttons and a battery connector. It can also power the NanoVNA if needed. |
| **ESP32-S3-DevKitC-1** (any memory size, such as N8 or N16R8) | none | Cheaper. The RGB LED shows the bridge's state. You also need a USB-C OTG adapter for the NanoVNA's cable. |

You also need the NanoVNA's usual USB cable and a USB cable to power the board.

Most NanoVNAs run on their own battery, so the bridge doesn't power them. If yours
doesn't show up on the bridge, see [Power for the NanoVNA](#power-for-the-nanovna).

## Flash the firmware

The firmware is one file per board. Flash it at address **0x0**:

- `DipDesk-Bridge-1.0-ESP32-S3-USB-OTG.bin`
- `DipDesk-Bridge-1.0-ESP32-S3-DevKitC-1.bin`

The easiest way is a web page, in Chrome or Edge on a computer:

1. Plug the board into the computer:
   - **ESP32-S3-USB-OTG:** use its Micro-USB port.
   - **DevKitC-1:** use the USB-C port marked **UART** (or COM).
2. Open <https://espressif.github.io/esptool-js/>.
3. Leave the baud rate at 921600 and click **Connect**. Pick the board's port.
   If it isn't listed, Windows may need the CP210x or CH343 USB driver.
4. Under *Flash Address* type `0x0`, choose the `.bin` file for your board, then click **Program**.
5. When it finishes, press the board's **RST** (Reset) button.

If **Connect** fails, put the board in download mode: hold **BOOT**, press and
release **RST**, then let go of **BOOT**. Try again.

From a command line, with Python's esptool:

    python -m esptool --chip esp32s3 write_flash 0x0 DipDesk-Bridge-1.0-ESP32-S3-USB-OTG.bin

## Connect

1. Power the board. On the ESP32-S3-USB-OTG, the Micro-USB port powers the board, or
   switch on its battery.
2. Plug the NanoVNA into the bridge and switch the NanoVNA on.
   - **ESP32-S3-USB-OTG:** use the USB-A socket marked **USB_HOST**. The green LED lights.
   - **DevKitC-1:** use the USB-C port marked **USB** (or OTG), through an OTG adapter.
     The LED turns from red to green.
3. Join the computer to the bridge's own Wi-Fi. Its name is **DipDesk-** and four
   letters and digits, such as DipDesk-1A2B. Its password is:
   - **ESP32-S3-USB-OTG:** shown on the screen.
   - **DevKitC-1:** `dipdesk` followed by the last four characters of the name, in
     lower case. For DipDesk-1A2B that's `dipdesk1a2b`. You can change it on the setup page.
4. Start DipDesk. Under **Wireless, through the DipDesk Bridge**, click **CONNECT**.

For Bluetooth instead, leave the computer on its usual Wi-Fi, switch Bluetooth on, and
pick the bridge that ends in *by Bluetooth*. You don't need to pair it in Windows or Linux.

DipDesk reconnects by itself to the bridge you used last, if *Connect by itself* is on in Settings.

## Use it on your home network

The bridge can also join your home Wi-Fi, so the computer can stay on it:

1. Join the bridge's own Wi-Fi, as above.
2. Open <http://192.168.4.1> in a browser.
3. Under **Home Wi-Fi**, type your network's name and password, then click **SAVE AND RESTART**.
4. Join the computer to your home Wi-Fi again. DipDesk finds the bridge by itself.
   The OTG board's screen shows its address on your home network.

If DipDesk doesn't find it, type that address into **Address** on DipDesk's connect
screen and click **CONNECT BY WI-FI**. Some networks, such as guest networks, keep
devices apart; use the bridge's own Wi-Fi there.

To forget the home Wi-Fi, use **FORGET HOME WI-FI** on the setup page, or hold the
button for three seconds:

- **ESP32-S3-USB-OTG:** the **MENU** button.
- **DevKitC-1:** the **BOOT** button.

The bridge's own Wi-Fi stays on either way. The setup page can be opened from your
home network too, at the bridge's address there.

## Lights

| Board | Light | Meaning |
|---|---|---|
| ESP32-S3-USB-OTG | green | A NanoVNA is plugged in |
| | yellow | A program is using it |
| DevKitC-1 | red | No NanoVNA |
| | green | A NanoVNA is plugged in |
| | blue | A program is using it |

## Power for the NanoVNA

Most NanoVNAs show up without power from the USB port. A few wait for it.

- **ESP32-S3-USB-OTG:** on the setup page, tick **Power the NanoVNA from the bridge**.
  The power comes from the board's USB-A plug (**USB_DEV**), if it's plugged into a
  charger or power bank, or else from a battery on the board. The Micro-USB port powers
  only the board itself. The socket is limited to 500 mA.
- **DevKitC-1:** the board can't switch it. Bridge its **USB-OTG** solder jumper, and
  power the board from its UART port. The NanoVNA then always gets power.

## How it works

- Wi-Fi: DipDesk connects by TCP to port 5025. It finds bridges by sending
  `DIPDESK?` to UDP port 5026; each bridge answers with its name and state.
- Bluetooth LE: the Nordic UART Service (`6E400001-B5A3-F393-E0A9-E50E24DCCA9E`).
  DipDesk writes to RX (`…0002`) and gets the NanoVNA's replies as notifications on
  TX (`…0003`). The advertisement carries the bridge's name and its state, in
  manufacturer data `FF FF 44 44` and a status byte (bit 0: NanoVNA plugged in; bit 1: in use).
- The bridge hangs up at once when it has no NanoVNA or is in use, and drops the
  link when the NanoVNA is unplugged, just as a USB cable would.

## Build it yourself

Install ESP-IDF 5.4, then in this folder:

    idf.py -B build-otg -D SDKCONFIG=build-otg/sdkconfig build
    idf.py -B build-devkitc -D SDKCONFIG=build-devkitc/sdkconfig \
        -D SDKCONFIG_DEFAULTS="sdkconfig.defaults;sdkconfig.devkitc" build

Flash with `idf.py -B build-otg -p PORT flash monitor`.

`components/usb_host_cdc_acm` is Espressif's USB serial host driver, from
[esp-usb](https://github.com/espressif/esp-usb) (Apache 2.0). `main/font.h` is made
from the DejaVu fonts by `tools/mkfont.py`.

## License

GPL v3 or later, like DipDesk.
