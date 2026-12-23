// DipDesk Bridge: passes a NanoVNA's USB connection through over Wi-Fi (TCP) or
// Bluetooth LE (Nordic UART Service), so DipDesk can use it without a cable.
// It changes nothing it passes on: DipDesk talks to the NanoVNA as over USB.
//
// For the Espressif ESP32-S3-USB-OTG board or an ESP32-S3-DevKitC-1.
// GPL v3 or later, like DipDesk.
#include <string.h>
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"
#include "freertos/semphr.h"
#include "freertos/stream_buffer.h"
#include "esp_log.h"
#include "esp_mac.h"
#include "esp_random.h"
#include "esp_system.h"
#include "nvs_flash.h"
#include "nvs.h"
#include "bridge.h"

static const char *TAG = "bridge";
bridge_state_t B;
static SemaphoreHandle_t lock;
static StreamBufferHandle_t nano_out;  // from the program, on its way to the NanoVNA

bool link_claim(link_t k, const char *peer)
{
    bool ok = false;
    xSemaphoreTake(lock, portMAX_DELAY);
    if (B.link == LINK_NONE && B.nano) {
        B.link = k;
        strlcpy(B.peer, peer, sizeof B.peer);
        xStreamBufferReset(nano_out);
        ok = true;
    }
    xSemaphoreGive(lock);
    if (ok) {
        ESP_LOGI(TAG, "%s has the NanoVNA", peer);
        board_leds();
        status_changed();
        ble_advertise();
    }
    return ok;
}

void link_release(link_t k)
{
    bool was = false;
    xSemaphoreTake(lock, portMAX_DELAY);
    if (B.link == k) {
        B.link = LINK_NONE;
        B.peer[0] = 0;
        was = true;
    }
    xSemaphoreGive(lock);
    if (was) {
        ESP_LOGI(TAG, "released");
        board_leds();
        status_changed();
        ble_advertise();
    }
}

void to_client(const uint8_t *d, size_t n)
{
    switch (B.link) {
    case LINK_TCP: tcp_send(d, n); break;
    case LINK_BLE: ble_send(d, n); break;
    default: break;  // nobody is listening
    }
}

void to_nano(const uint8_t *d, size_t n)
{
    xStreamBufferSend(nano_out, d, n, pdMS_TO_TICKS(2000));
}

void nano_led(bool on) { board_leds(); }

// Unplugged: whoever had it is told by losing the connection, as with a USB cable.
void nano_gone(void)
{
    board_leds();
    if (B.link == LINK_TCP) tcp_drop();
    if (B.link == LINK_BLE) ble_drop();
    status_changed();
    ble_advertise();
}

static void nano_writer(void *arg)
{
    uint8_t buf[512];
    for (;;) {
        size_t n = xStreamBufferReceive(nano_out, buf, sizeof buf, portMAX_DELAY);
        if (n && B.nano && B.link != LINK_NONE) usb_send(buf, n);
    }
}

void save_setting(const char *key, const char *value)
{
    nvs_handle_t h;
    if (nvs_open("bridge", NVS_READWRITE, &h) != ESP_OK) return;
    if (value) nvs_set_str(h, key, value);
    else nvs_erase_key(h, key);
    nvs_commit(h);
    nvs_close(h);
}

// Board upkeep: power readings, and the button that forgets the home Wi-Fi.
static void upkeep(void *arg)
{
    int held = 0;
    for (;;) {
        vTaskDelay(pdMS_TO_TICKS(1000));
        board_power();
        if (!board_button_held()) {
            held = 0;
        } else if (++held == 3) {
            save_setting("sta_ssid", NULL);
            save_setting("sta_pass", NULL);
            ESP_LOGI(TAG, "home Wi-Fi forgotten, restarting");
            vTaskDelay(pdMS_TO_TICKS(300));
            esp_restart();
        }
    }
}

// The name, and the bridge's own Wi-Fi password: made once, then kept.
static void identity(void)
{
    uint8_t mac[6];
    esp_read_mac(mac, ESP_MAC_WIFI_STA);
    snprintf(B.name, sizeof B.name, "DipDesk-%02X%02X", mac[4], mac[5]);
    nvs_handle_t h;
    ESP_ERROR_CHECK(nvs_open("bridge", NVS_READWRITE, &h));
    size_t n = sizeof B.ap_pass;
    if (nvs_get_str(h, "ap_pass", B.ap_pass, &n) != ESP_OK || strlen(B.ap_pass) < 8) {
#if CONFIG_BRIDGE_BOARD_OTG
        // shown on the screen
        snprintf(B.ap_pass, sizeof B.ap_pass, "%08lu", (unsigned long)(esp_random() % 100000000UL));
#else
        // no screen to show a random one: "dipdesk" and the name's last four, changeable on the setup page
        snprintf(B.ap_pass, sizeof B.ap_pass, "dipdesk%02x%02x", mac[4], mac[5]);
#endif
        nvs_set_str(h, "ap_pass", B.ap_pass);
    }
    char v[4];
    n = sizeof v;
    B.power_want = nvs_get_str(h, "power", v, &n) == ESP_OK && v[0] == '1';
    nvs_commit(h);
    nvs_close(h);
}

void app_main(void)
{
    esp_err_t err = nvs_flash_init();
    if (err == ESP_ERR_NVS_NO_FREE_PAGES || err == ESP_ERR_NVS_NEW_VERSION_FOUND) {
        ESP_ERROR_CHECK(nvs_flash_erase());
        ESP_ERROR_CHECK(nvs_flash_init());
    }
    lock = xSemaphoreCreateMutex();
    nano_out = xStreamBufferCreate(4096, 1);
    identity();
    board_init();
    display_start();
    board_power();
    xTaskCreate(nano_writer, "to_nano", 4096, NULL, 12, NULL);
    xTaskCreate(upkeep, "upkeep", 3072, NULL, 3, NULL);
    usb_start();
    net_start();
    ble_start();
    ESP_LOGI(TAG, "DipDesk Bridge %s ready as %s", BRIDGE_VERSION, B.name);
}
