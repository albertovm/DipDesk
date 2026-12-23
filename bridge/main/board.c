// What differs between the boards: LEDs, the button, and power for the NanoVNA.
#include <string.h>
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"
#include "driver/gpio.h"
#include "esp_log.h"
#include "bridge.h"

#if CONFIG_BRIDGE_BOARD_OTG
static const char *TAG = "board";
// ---------------------------------------------------------------- Espressif ESP32-S3-USB-OTG (see its esp-bsp package)
#include "esp_adc/adc_oneshot.h"
#include "esp_adc/adc_cali.h"
#include "esp_adc/adc_cali_scheme.h"

#define PIN_USB_SEL    18  // high: the USB-A socket is a host port
#define PIN_LIMIT_EN   17  // high: the socket's 500 mA switch is on
#define PIN_DEV_VBUS   12  // high: the socket is powered from the board's USB-A plug
#define PIN_BOOST      13  // high: the socket is powered from the battery
#define PIN_LED_GREEN  15  // the NanoVNA is connected
#define PIN_LED_YELLOW 16  // a program is using it
#define PIN_MENU       14  // held for 3 s: forget the home Wi-Fi

static adc_oneshot_unit_handle_t adc;
static adc_cali_handle_t cali;
static enum { P_OFF, P_PLUG, P_BATT, P_NONE } source = P_NONE + 1;

static float volts(adc_channel_t ch, float div)
{
    int raw = 0, mv = 0, sum = 0;
    for (int i = 0; i < 8; i++) {
        adc_oneshot_read(adc, ch, &raw);
        if (cali && adc_cali_raw_to_voltage(cali, raw, &mv) == ESP_OK) sum += mv;
        else sum += raw * 3100 / 4095;
    }
    return sum / 8 / 1000.0f * div;
}
#define HOST_VOLTS() volts(ADC_CHANNEL_0, 3.7f)  // GPIO1: the socket's 5 V, divided by 3.7
#define BATT_VOLTS() volts(ADC_CHANNEL_1, 2.0f)  // GPIO2: the battery, divided by 2

bool board_can_power(void) { return true; }

void board_init(void)
{
    gpio_config_t out = {.pin_bit_mask = BIT64(PIN_USB_SEL) | BIT64(PIN_LIMIT_EN) | BIT64(PIN_DEV_VBUS) | BIT64(PIN_BOOST) |
                                         BIT64(PIN_LED_GREEN) | BIT64(PIN_LED_YELLOW),
                         .mode = GPIO_MODE_OUTPUT};
    gpio_config(&out);
    gpio_config_t in = {.pin_bit_mask = BIT64(PIN_MENU), .mode = GPIO_MODE_INPUT, .pull_up_en = GPIO_PULLUP_ENABLE};
    gpio_config(&in);
    gpio_set_level(PIN_USB_SEL, 1);
    gpio_set_level(PIN_LIMIT_EN, 0);
    gpio_set_level(PIN_DEV_VBUS, 0);
    gpio_set_level(PIN_BOOST, 0);

    adc_oneshot_unit_init_cfg_t u = {.unit_id = ADC_UNIT_1};
    adc_oneshot_new_unit(&u, &adc);
    adc_oneshot_chan_cfg_t c = {.atten = ADC_ATTEN_DB_12, .bitwidth = ADC_BITWIDTH_DEFAULT};
    adc_oneshot_config_channel(adc, ADC_CHANNEL_0, &c);
    adc_oneshot_config_channel(adc, ADC_CHANNEL_1, &c);
    adc_cali_curve_fitting_config_t cc = {.unit_id = ADC_UNIT_1, .atten = ADC_ATTEN_DB_12, .bitwidth = ADC_BITWIDTH_DEFAULT};
    if (adc_cali_create_scheme_curve_fitting(&cc, &cali) != ESP_OK) cali = NULL;
}

static void set_source(int s)
{
    gpio_set_level(PIN_DEV_VBUS, 0);
    gpio_set_level(PIN_BOOST, 0);
    gpio_set_level(PIN_LIMIT_EN, s == P_PLUG || s == P_BATT);
    if (s == P_PLUG) gpio_set_level(PIN_DEV_VBUS, 1);
    if (s == P_BATT) gpio_set_level(PIN_BOOST, 1);
    if (source != s) ESP_LOGI(TAG, "NanoVNA power: %d", s);
    source = s;
}

// Off unless the setup page asks for it: most NanoVNAs run on their own battery.
// When asked: from the board's USB-A plug (a charger or power bank), else from
// a battery on the board. The Micro-USB port powers only the board itself.
void board_power(void)
{
    if (!B.power_want) {
        if (source != P_OFF) set_source(P_OFF);
        strlcpy(B.power, "off", sizeof B.power);
        B.power_ok = true;
    } else {
        if (source != P_PLUG || HOST_VOLTS() < 4.2f) { // first time, or the charger was unplugged
            set_source(P_PLUG);
            vTaskDelay(pdMS_TO_TICKS(150));
            if (HOST_VOLTS() < 4.2f) set_source(BATT_VOLTS() > 3.3f ? P_BATT : P_NONE);
        }
        if (source == P_PLUG) snprintf(B.power, sizeof B.power, "plug, %.1f V", HOST_VOLTS());
        else if (source == P_BATT) snprintf(B.power, sizeof B.power, "battery, %.2f V", BATT_VOLTS());
        else strlcpy(B.power, "none available", sizeof B.power);
        B.power_ok = source != P_NONE;
    }
    status_changed();
}

void board_leds(void)
{
    gpio_set_level(PIN_LED_GREEN, B.nano);
    gpio_set_level(PIN_LED_YELLOW, B.link != LINK_NONE);
}

bool board_button_held(void) { return gpio_get_level(PIN_MENU) == 0; }

#else
// ---------------------------------------------------------------- ESP32-S3-DevKitC-1
// No screen; the RGB LED shows the state: red, no NanoVNA; green, NanoVNA connected;
// blue, a program is using it. The LED is on GPIO48 (board v1.0) or GPIO38 (v1.1), so both are driven.
#include "driver/rmt_tx.h"

#define PIN_BOOT 0  // the BOOT button, held for 3 s: forget the home Wi-Fi
static const int led_pins[] = {48, 38};
static rmt_channel_handle_t led_ch[2];
static rmt_encoder_handle_t led_enc;

bool board_can_power(void) { return false; }

void board_init(void)
{
    gpio_config_t in = {.pin_bit_mask = BIT64(PIN_BOOT), .mode = GPIO_MODE_INPUT, .pull_up_en = GPIO_PULLUP_ENABLE};
    gpio_config(&in);
    for (int i = 0; i < 2; i++) {
        rmt_tx_channel_config_t c = {.gpio_num = led_pins[i], .clk_src = RMT_CLK_SRC_DEFAULT, .resolution_hz = 10000000,
                                     .mem_block_symbols = 48, .trans_queue_depth = 2};
        if (rmt_new_tx_channel(&c, &led_ch[i]) == ESP_OK) rmt_enable(led_ch[i]);
        else led_ch[i] = NULL;
    }
    rmt_bytes_encoder_config_t e = {  // WS2812: 0 is 0.3 µs high, 0.9 low; 1 is 0.9 high, 0.3 low
        .bit0 = {.level0 = 1, .duration0 = 3, .level1 = 0, .duration1 = 9},
        .bit1 = {.level0 = 1, .duration0 = 9, .level1 = 0, .duration1 = 3},
        .flags.msb_first = 1};
    rmt_new_bytes_encoder(&e, &led_enc);
    board_leds();
}

void board_power(void)
{
    // The DevKitC-1 can't switch it. Its USB port powers the NanoVNA only if the board's
    // USB-OTG jumper is bridged and the board is powered from its other (UART) port.
    strlcpy(B.power, "not switchable", sizeof B.power);
    B.power_ok = true;
}

void board_leds(void)
{
    uint8_t grb[3] = {0, 24, 0};                          // red: no NanoVNA
    if (B.link != LINK_NONE) grb[0] = 0, grb[1] = 0, grb[2] = 40; // blue: in use
    else if (B.nano) grb[0] = 30, grb[1] = 0, grb[2] = 0;  // green: ready
    rmt_transmit_config_t t = {.loop_count = 0};
    for (int i = 0; i < 2; i++)
        if (led_ch[i] && led_enc) {
            rmt_transmit(led_ch[i], led_enc, grb, sizeof grb, &t);
            rmt_tx_wait_all_done(led_ch[i], 50);
        }
}

bool board_button_held(void) { return gpio_get_level(PIN_BOOT) == 0; }

void status_changed(void) {}
void display_start(void) {}
#endif
