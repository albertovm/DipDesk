// DipDesk Bridge: what the parts share.
#pragma once
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#define BRIDGE_VERSION "1.0"
#define TCP_PORT 5025  // the raw connection to the NanoVNA, as for networked instruments
#define UDP_PORT 5026  // DipDesk asks "DIPDESK?" here to find bridges

// One program at a time has the NanoVNA: over Wi-Fi or over Bluetooth.
typedef enum { LINK_NONE, LINK_TCP, LINK_BLE } link_t;

typedef struct {
    volatile bool nano;      // a NanoVNA is plugged in and open
    volatile link_t link;    // who has it
    char peer[48];           // that program's address, for the screen
    char name[24];           // "DipDesk-1A2B", the Wi-Fi and Bluetooth name
    char ap_pass[12];        // the bridge's own Wi-Fi password
    char sta_ssid[33];       // the home Wi-Fi it joins, "" for none
    char sta_ip[16];         // its address there, "" until joined
    char power[40];          // power for the NanoVNA's USB, for the screen and setup page
    bool power_ok;           // false: it was asked for and isn't there
    bool power_want;         // the setup page's "Power the NanoVNA" (most run on their own battery)
} bridge_state_t;
extern bridge_state_t B;

void status_changed(void);       // redraw the screen soon
bool link_claim(link_t k, const char *peer);
void link_release(link_t k);
void to_client(const uint8_t *d, size_t n);  // from the NanoVNA
void to_nano(const uint8_t *d, size_t n);    // from the program using it
void nano_gone(void);
void nano_led(bool on);
void save_setting(const char *key, const char *value);  // NULL value: erase

// board.c: what differs between the boards
void board_init(void);
void board_power(void);          // apply B.power_want
void board_leds(void);           // show B.nano and B.link
bool board_button_held(void);    // the "forget home Wi-Fi" button is down
bool board_can_power(void);

void usb_start(void);
void usb_send(const uint8_t *d, size_t n);
void net_start(void);
void tcp_send(const uint8_t *d, size_t n);
void tcp_drop(void);
void ble_start(void);
void ble_send(const uint8_t *d, size_t n);
void ble_drop(void);
void ble_advertise(void);        // again, with the NanoVNA's state
void display_start(void);
