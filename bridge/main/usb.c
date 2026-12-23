// USB: the bridge is the NanoVNA's host, as a PC would be.
#include <string.h>
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"
#include "freertos/semphr.h"
#include "esp_log.h"
#include "usb/usb_host.h"
#include "usb/cdc_acm_host.h"
#include "bridge.h"

static const char *TAG = "usb";
static cdc_acm_dev_hdl_t dev;
static SemaphoreHandle_t gone, tx_lock;  // tx_lock: no writes while the handle is closed

static bool on_data(const uint8_t *d, size_t n, void *arg)
{
    to_client(d, n);
    return true;
}

static void on_event(const cdc_acm_host_dev_event_data_t *e, void *arg)
{
    if (e->type == CDC_ACM_HOST_DEVICE_DISCONNECTED) {
        ESP_LOGI(TAG, "NanoVNA unplugged");
        B.nano = false;
        xSemaphoreTake(tx_lock, portMAX_DELAY);
        dev = NULL;
        cdc_acm_host_close(e->data.cdc_hdl);
        xSemaphoreGive(tx_lock);
        nano_led(false);
        nano_gone();
        xSemaphoreGive(gone);
    } else if (e->type == CDC_ACM_HOST_ERROR) {
        ESP_LOGW(TAG, "USB error %d", e->data.error);
    }
}

void usb_send(const uint8_t *d, size_t n)
{
    xSemaphoreTake(tx_lock, portMAX_DELAY);
    if (dev && cdc_acm_host_data_tx_blocking(dev, d, n, 1500) != ESP_OK) ESP_LOGW(TAG, "write failed");
    xSemaphoreGive(tx_lock);
}

static void lib_task(void *arg)
{
    for (;;) {
        uint32_t ev;
        usb_host_lib_handle_events(portMAX_DELAY, &ev);
        if (ev & USB_HOST_LIB_EVENT_FLAGS_NO_CLIENTS) usb_host_device_free_all();
    }
}

// Opens whatever USB serial device is plugged in: any NanoVNA model, as DipDesk takes them all.
static void open_task(void *arg)
{
    const cdc_acm_host_device_config_t cfg = {
        .connection_timeout_ms = 1000,
        .out_buffer_size = 512,
        .in_buffer_size = 512,
        .event_cb = on_event,
        .data_cb = on_data,
    };
    for (;;) {
        cdc_acm_dev_hdl_t h = NULL;
        if (cdc_acm_host_open(CDC_HOST_ANY_VID, CDC_HOST_ANY_PID, 0, &cfg, &h) != ESP_OK) continue;
        cdc_acm_line_coding_t lc = {.dwDTERate = 115200, .bCharFormat = 0, .bParityType = 0, .bDataBits = 8};
        cdc_acm_host_line_coding_set(h, &lc);           // some serial devices need these; the NanoVNA ignores them
        cdc_acm_host_set_control_line_state(h, true, true);
        dev = h;
        B.nano = true;
        nano_led(true);
        ESP_LOGI(TAG, "NanoVNA connected");
        status_changed();
        ble_advertise();
        xSemaphoreTake(gone, portMAX_DELAY);
    }
}

void usb_start(void)
{
    gone = xSemaphoreCreateBinary();
    tx_lock = xSemaphoreCreateMutex();
    const usb_host_config_t hc = {.skip_phy_setup = false, .intr_flags = ESP_INTR_FLAG_LEVEL1};
    ESP_ERROR_CHECK(usb_host_install(&hc));
    xTaskCreate(lib_task, "usb_lib", 4096, NULL, 20, NULL);
    ESP_ERROR_CHECK(cdc_acm_host_install(NULL));
    xTaskCreate(open_task, "usb_open", 4096, NULL, 10, NULL);
}
