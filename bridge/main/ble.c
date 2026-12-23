// Bluetooth LE: the Nordic UART Service, the usual way to carry a serial link over BLE.
// Writes to RX go to the NanoVNA; what it sends comes back as notifications on TX.
#include <string.h>
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"
#include "freertos/stream_buffer.h"
#include "esp_log.h"
#include "nimble/nimble_port.h"
#include "nimble/nimble_port_freertos.h"
#include "host/ble_hs.h"
#include "host/util/util.h"
#include "services/gap/ble_svc_gap.h"
#include "services/gatt/ble_svc_gatt.h"
#include "bridge.h"

static const char *TAG = "ble";
// 6E400001-B5A3-F393-E0A9-E50E24DCCA9E and its RX (..02) and TX (..03), least significant byte first
#define NUS(b) BLE_UUID128_INIT(0x9e, 0xca, 0xdc, 0x24, 0x0e, 0xe5, 0xa9, 0xe0, 0x93, 0xf3, 0xa3, 0xb5, b, 0x00, 0x40, 0x6e)
static const ble_uuid128_t svc = NUS(0x01), rx = NUS(0x02), tx = NUS(0x03);
static uint16_t tx_handle, conn = BLE_HS_CONN_HANDLE_NONE, mtu = 23;
static volatile bool subscribed;
static uint8_t own_addr;
static StreamBufferHandle_t out;  // from the NanoVNA, waiting to be notified
static bool synced;

static int access(uint16_t ch, uint16_t ah, struct ble_gatt_access_ctxt *ctxt, void *arg)
{
    if (ctxt->op == BLE_GATT_ACCESS_OP_WRITE_CHR && ah != tx_handle) {
        static uint8_t buf[520];
        uint16_t n = 0;
        if (ble_hs_mbuf_to_flat(ctxt->om, buf, sizeof buf, &n) == 0 && B.link == LINK_BLE && conn == ch) to_nano(buf, n);
        return 0;
    }
    return ctxt->op == BLE_GATT_ACCESS_OP_READ_CHR ? 0 : BLE_ATT_ERR_UNLIKELY;
}

static const struct ble_gatt_svc_def services[] = {
    {.type = BLE_GATT_SVC_TYPE_PRIMARY,
     .uuid = &svc.u,
     .characteristics = (struct ble_gatt_chr_def[]){
         {.uuid = &rx.u, .access_cb = access, .flags = BLE_GATT_CHR_F_WRITE | BLE_GATT_CHR_F_WRITE_NO_RSP},
         {.uuid = &tx.u, .access_cb = access, .flags = BLE_GATT_CHR_F_NOTIFY, .val_handle = &tx_handle},
         {0}}},
    {0}};

static int gap_event(struct ble_gap_event *e, void *arg);

// Advertised: the name, the service, and a byte of state for DipDesk's list:
// manufacturer data 0xFFFF (for testing and private use), "DD", then bit 0 NanoVNA plugged in, bit 1 in use.
void ble_advertise(void)
{
    if (!synced || conn != BLE_HS_CONN_HANDLE_NONE) return;
    ble_gap_adv_stop();
    uint8_t mfg[5] = {0xff, 0xff, 'D', 'D', (uint8_t)((B.nano ? 1 : 0) | (B.link != LINK_NONE ? 2 : 0))};
    // The name and state go in the advertisement itself, which every scanner hears
    // (Windows listens passively by default); the service goes in the scan response.
    struct ble_hs_adv_fields f = {0};
    f.flags = BLE_HS_ADV_F_DISC_GEN | BLE_HS_ADV_F_BREDR_UNSUP;
    f.mfg_data = mfg;
    f.mfg_data_len = sizeof mfg;
    f.name = (uint8_t *)B.name;
    f.name_len = strlen(B.name);
    f.name_is_complete = 1;
    ble_gap_adv_set_fields(&f);
    struct ble_hs_adv_fields sr = {0};
    sr.uuids128 = (ble_uuid128_t *)&svc;
    sr.num_uuids128 = 1;
    sr.uuids128_is_complete = 1;
    ble_gap_adv_rsp_set_fields(&sr);
    struct ble_gap_adv_params p = {.conn_mode = BLE_GAP_CONN_MODE_UND, .disc_mode = BLE_GAP_DISC_MODE_GEN,
                                   .itvl_min = BLE_GAP_ADV_ITVL_MS(100), .itvl_max = BLE_GAP_ADV_ITVL_MS(150)};
    int rc = ble_gap_adv_start(own_addr, NULL, BLE_HS_FOREVER, &p, gap_event, NULL);
    if (rc) ESP_LOGW(TAG, "advertising: %d", rc);
}

static int gap_event(struct ble_gap_event *e, void *arg)
{
    switch (e->type) {
    case BLE_GAP_EVENT_CONNECT:
        if (e->connect.status != 0) {
            ble_advertise();
            break;
        }
        conn = e->connect.conn_handle;
        mtu = 23;
        subscribed = false;
        if (!link_claim(LINK_BLE, "Bluetooth")) { // no NanoVNA, or in use over Wi-Fi
            ble_gap_terminate(conn, BLE_ERR_REM_USER_CONN_TERM);
            break;
        }
        xStreamBufferReset(out);
        struct ble_gap_upd_params up = {.itvl_min = 6, .itvl_max = 12, .latency = 0, .supervision_timeout = 400};
        ble_gap_update_params(conn, &up); // 7.5 to 15 ms: quicker sweeps
        ble_gap_set_data_len(conn, 251, 2120);
        break;
    case BLE_GAP_EVENT_DISCONNECT:
        conn = BLE_HS_CONN_HANDLE_NONE;
        subscribed = false;
        link_release(LINK_BLE);
        ble_advertise();
        break;
    case BLE_GAP_EVENT_ADV_COMPLETE:
        ble_advertise();
        break;
    case BLE_GAP_EVENT_SUBSCRIBE:
        if (e->subscribe.attr_handle == tx_handle) subscribed = e->subscribe.cur_notify;
        break;
    case BLE_GAP_EVENT_MTU:
        mtu = e->mtu.value;
        break;
    }
    return 0;
}

void ble_send(const uint8_t *d, size_t n)
{
    if (conn != BLE_HS_CONN_HANDLE_NONE) xStreamBufferSend(out, d, n, pdMS_TO_TICKS(3000));
}

void ble_drop(void)
{
    if (conn != BLE_HS_CONN_HANDLE_NONE) ble_gap_terminate(conn, BLE_ERR_REM_USER_CONN_TERM);
}

static void notifier(void *arg)
{
    static uint8_t buf[512];
    for (;;) {
        size_t room = mtu > 3 ? mtu - 3 : 20;
        if (room > sizeof buf) room = sizeof buf;
        size_t n = xStreamBufferReceive(out, buf, room, portMAX_DELAY);
        if (n < room) { // more is usually on its way: fill the packet rather than send a scrap
            vTaskDelay(pdMS_TO_TICKS(3));
            n += xStreamBufferReceive(out, buf + n, room - n, 0);
        }
        for (int tries = 0; n && conn != BLE_HS_CONN_HANDLE_NONE && subscribed && tries < 400; tries++) {
            struct os_mbuf *om = ble_hs_mbuf_from_flat(buf, n);
            if (om && ble_gatts_notify_custom(conn, tx_handle, om) == 0) break;
            vTaskDelay(pdMS_TO_TICKS(5)); // out of buffers: the link is busy, wait a little
        }
    }
}

static void on_sync(void)
{
    ble_hs_id_infer_auto(0, &own_addr);
    synced = true;
    ble_advertise();
}

static void host_task(void *arg)
{
    nimble_port_run();
    nimble_port_freertos_deinit();
}

void ble_start(void)
{
    out = xStreamBufferCreate(16384, 1);
    if (nimble_port_init() != ESP_OK) {
        ESP_LOGE(TAG, "Bluetooth failed to start");
        return;
    }
    ble_hs_cfg.sync_cb = on_sync;
    ble_svc_gap_init();
    ble_svc_gatt_init();
    ble_gatts_count_cfg(services);
    ble_gatts_add_svcs(services);
    ble_svc_gap_device_name_set(B.name);
    ble_att_set_preferred_mtu(517);
    xTaskCreate(notifier, "ble_tx", 4096, NULL, 11, NULL);
    nimble_port_freertos_init(host_task);
}
