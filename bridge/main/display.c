// The board's 240×240 screen: what the bridge is doing, and how to reach it.
#include <string.h>
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"
#include "driver/gpio.h"
#include "driver/ledc.h"
#include "driver/spi_master.h"
#include "esp_lcd_panel_io.h"
#include "esp_lcd_panel_ops.h"
#include "esp_lcd_panel_vendor.h"
#include "esp_log.h"
#include "bridge.h"
#include "font.h"
#if CONFIG_BRIDGE_BOARD_OTG

#define W 240
#define ROW 22
#define PIN_MOSI 7
#define PIN_CLK 6
#define PIN_CS 5
#define PIN_DC 4
#define PIN_RST 8
#define PIN_BL 9

// DipDesk's DT theme, RGB565
#define RGB(r, g, b) ((uint16_t)((((r) & 0xf8) << 8) | (((g) & 0xfc) << 3) | ((b) >> 3)))
#define BLACK RGB(0, 0, 0)
#define WHITE RGB(238, 238, 238)
#define GREY RGB(150, 150, 150)
#define YELLOW RGB(255, 208, 0)
#define GREEN RGB(46, 224, 127)
#define RED RGB(255, 82, 70)

static const char *TAG = "display";
static esp_lcd_panel_handle_t panel;
static TaskHandle_t task;
static uint16_t strip[W * 30];

void status_changed(void)
{
    if (task) xTaskNotifyGive(task);
}

static int text_width(const font_t *f, const char *s)
{
    int w = 0;
    for (; *s; s++)
        if (*s >= 32 && *s <= 126) w += f->g[*s - 32].adv;
    return w;
}

// One line of text, drawn into a strip and sent to the screen at y.
static void line(int y, int h, uint16_t bg, const font_t *f, uint16_t fg, const char *label, uint16_t fg2, const char *s, bool center)
{
    uint16_t sbg = __builtin_bswap16(bg);
    for (int i = 0; i < W * h; i++) strip[i] = sbg;
    char both[96];
    snprintf(both, sizeof both, "%s%s", label ? label : "", s ? s : "");
    int x = center ? (W - text_width(f, both)) / 2 : 8, top = (h - f->h) / 2;
    if (x < 0) x = 0;
    int nlabel = label ? strlen(label) : 0;
    for (int k = 0; both[k] && x < W; k++) {
        char c = both[k];
        if (c < 32 || c > 126) c = '?';
        const glyph_t *g = &f->g[c - 32];
        uint16_t col = __builtin_bswap16(k < nlabel ? fg : fg2);
        int bpr = (g->w + 7) / 8;
        for (int r = 0; r < f->h; r++) {
            const uint8_t *bits = f->bits + g->at + r * bpr;
            for (int cx = 0; cx < g->w; cx++)
                if (bits[cx / 8] & (0x80 >> (cx % 8)) && x + cx < W && top + r < h && top + r >= 0) strip[(top + r) * W + x + cx] = col;
        }
        x += g->adv;
    }
    esp_lcd_panel_draw_bitmap(panel, 0, y, W, y + h, strip);
}

static void draw(void)
{
    char a[64], b[64];
    int y = 0;
    line(y, 30, YELLOW, &font_big, BLACK, NULL, BLACK, "DipDesk Bridge", true);
    y += 34;
    line(y, ROW, BLACK, &font_small, GREY, "NanoVNA ", B.nano ? GREEN : RED, B.nano ? "connected" : "not connected", false);
    y += ROW;
    line(y, ROW, BLACK, &font_small, GREY, "In use ", B.link ? YELLOW : WHITE, B.link ? B.peer : "no", false);
    y += ROW;
    line(y, ROW, BLACK, &font_small, GREY, "USB power ", B.power_ok ? WHITE : RED, B.power, false);
    y += ROW + 4;
    line(y, ROW, BLACK, &font_small, YELLOW, "Bridge's own Wi-Fi", WHITE, NULL, false);
    y += ROW;
    line(y, ROW, BLACK, &font_small, GREY, "Name ", WHITE, B.name, false);
    y += ROW;
    line(y, ROW, BLACK, &font_small, GREY, "Password ", WHITE, B.ap_pass, false);
    y += ROW + 4;
    line(y, ROW, BLACK, &font_small, YELLOW, "Home Wi-Fi", WHITE, NULL, false);
    y += ROW;
    if (!B.sta_ssid[0]) {
        strlcpy(a, "Set up at 192.168.4.1", sizeof a);
        b[0] = 0;
    } else {
        strlcpy(a, B.sta_ssid, sizeof a);
        strlcpy(b, B.sta_ip[0] ? B.sta_ip : "joining...", sizeof b);
    }
    line(y, ROW, BLACK, &font_small, WHITE, NULL, B.sta_ssid[0] ? WHITE : GREY, a, false);
    y += ROW;
    line(y, W - y, BLACK, &font_small, WHITE, NULL, B.sta_ip[0] ? GREEN : GREY, b, false);
}

static void display_task(void *arg)
{
    for (;;) {
        draw();
        ulTaskNotifyTake(pdTRUE, pdMS_TO_TICKS(10000));
        vTaskDelay(pdMS_TO_TICKS(50)); // several changes at once: one redraw
        ulTaskNotifyTake(pdTRUE, 0);
    }
}

void display_start(void)
{
    spi_bus_config_t bus = {.mosi_io_num = PIN_MOSI, .miso_io_num = -1, .sclk_io_num = PIN_CLK, .quadwp_io_num = -1, .quadhd_io_num = -1,
                            .max_transfer_sz = sizeof strip};
    if (spi_bus_initialize(SPI3_HOST, &bus, SPI_DMA_CH_AUTO) != ESP_OK) goto fail;
    esp_lcd_panel_io_handle_t io;
    esp_lcd_panel_io_spi_config_t ioc = {.dc_gpio_num = PIN_DC, .cs_gpio_num = PIN_CS, .pclk_hz = 40 * 1000 * 1000,
                                         .lcd_cmd_bits = 8, .lcd_param_bits = 8, .spi_mode = 0, .trans_queue_depth = 4};
    if (esp_lcd_new_panel_io_spi((esp_lcd_spi_bus_handle_t)SPI3_HOST, &ioc, &io) != ESP_OK) goto fail;
    esp_lcd_panel_dev_config_t pc = {.reset_gpio_num = PIN_RST, .rgb_ele_order = LCD_RGB_ELEMENT_ORDER_RGB, .bits_per_pixel = 16};
    if (esp_lcd_new_panel_st7789(io, &pc, &panel) != ESP_OK) goto fail;
    esp_lcd_panel_reset(panel);
    esp_lcd_panel_init(panel);
    esp_lcd_panel_invert_color(panel, true);
    esp_lcd_panel_disp_on_off(panel, true);

    ledc_timer_config_t t = {.speed_mode = LEDC_LOW_SPEED_MODE, .duty_resolution = LEDC_TIMER_10_BIT, .timer_num = LEDC_TIMER_0,
                             .freq_hz = 5000, .clk_cfg = LEDC_AUTO_CLK};
    ledc_timer_config(&t);
    ledc_channel_config_t ch = {.gpio_num = PIN_BL, .speed_mode = LEDC_LOW_SPEED_MODE, .channel = LEDC_CHANNEL_0,
                                .timer_sel = LEDC_TIMER_0, .duty = 900};
    ledc_channel_config(&ch);
    xTaskCreate(display_task, "display", 4096, NULL, 4, &task);
    return;
fail:
    ESP_LOGE(TAG, "no screen");
}
#endif
