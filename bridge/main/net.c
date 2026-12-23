// Wi-Fi: the bridge's own network (always on), and the home network if one is set up.
// DipDesk finds it by UDP and uses the NanoVNA over one TCP connection.
#include <string.h>
#include <ctype.h>
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"
#include "esp_wifi.h"
#include "esp_netif.h"
#include "esp_event.h"
#include "esp_log.h"
#include "esp_http_server.h"
#include "nvs.h"
#include "lwip/sockets.h"
#include "bridge.h"

static const char *TAG = "net";
static volatile int client = -1;
static char sta_pass[65];

void tcp_send(const uint8_t *d, size_t n)
{
    int s = client;
    while (s >= 0 && n > 0) {
        int w = send(s, d, n, 0);
        if (w <= 0) { // too slow or gone: hang up, like an unplugged cable
            shutdown(s, SHUT_RDWR);
            return;
        }
        d += w;
        n -= w;
    }
}

void tcp_drop(void)
{
    int s = client;
    if (s >= 0) shutdown(s, SHUT_RDWR);
}

static void tcp_task(void *arg)
{
    int ls = socket(AF_INET, SOCK_STREAM, IPPROTO_TCP), on = 1;
    setsockopt(ls, SOL_SOCKET, SO_REUSEADDR, &on, sizeof on);
    struct sockaddr_in a = {.sin_family = AF_INET, .sin_port = htons(TCP_PORT), .sin_addr.s_addr = htonl(INADDR_ANY)};
    bind(ls, (struct sockaddr *)&a, sizeof a);
    listen(ls, 1);
    for (;;) {
        struct sockaddr_in from;
        socklen_t fl = sizeof from;
        int s = accept(ls, (struct sockaddr *)&from, &fl);
        if (s < 0) continue;
        char peer[48];
        snprintf(peer, sizeof peer, "Wi-Fi, %s", inet_ntoa(from.sin_addr));
        if (!link_claim(LINK_TCP, peer)) { // no NanoVNA, or in use over Bluetooth
            close(s);
            continue;
        }
        setsockopt(s, IPPROTO_TCP, TCP_NODELAY, &on, sizeof on);
        setsockopt(s, SOL_SOCKET, SO_KEEPALIVE, &on, sizeof on);
        int idle = 5, intvl = 2, cnt = 3;
        setsockopt(s, IPPROTO_TCP, TCP_KEEPIDLE, &idle, sizeof idle);
        setsockopt(s, IPPROTO_TCP, TCP_KEEPINTVL, &intvl, sizeof intvl);
        setsockopt(s, IPPROTO_TCP, TCP_KEEPCNT, &cnt, sizeof cnt);
        struct timeval tv = {.tv_sec = 3};
        setsockopt(s, SOL_SOCKET, SO_SNDTIMEO, &tv, sizeof tv);
        client = s;
        uint8_t buf[512];
        for (int n; (n = recv(s, buf, sizeof buf, 0)) > 0;) to_nano(buf, n);
        client = -1;
        close(s);
        link_release(LINK_TCP);
    }
}

// "DIPDESK?" gets "DIPDESK name=DipDesk-1A2B nano=1 busy=0 tcp=5025 version=1.0"
static void udp_task(void *arg)
{
    int s = socket(AF_INET, SOCK_DGRAM, IPPROTO_UDP);
    struct sockaddr_in a = {.sin_family = AF_INET, .sin_port = htons(UDP_PORT), .sin_addr.s_addr = htonl(INADDR_ANY)};
    bind(s, (struct sockaddr *)&a, sizeof a);
    for (;;) {
        char q[32];
        struct sockaddr_in from;
        socklen_t fl = sizeof from;
        int n = recvfrom(s, q, sizeof q - 1, 0, (struct sockaddr *)&from, &fl);
        if (n < 8 || memcmp(q, "DIPDESK?", 8) != 0) continue;
        char r[128];
        int m = snprintf(r, sizeof r, "DIPDESK name=%s nano=%d busy=%d tcp=%d version=%s\n", B.name, B.nano, B.link != LINK_NONE,
                         TCP_PORT, BRIDGE_VERSION);
        sendto(s, r, m, 0, (struct sockaddr *)&from, fl);
    }
}

// ---------------------------------------------------------------- the setup page, at http://192.168.4.1

static void html_escape(char *out, size_t size, const char *in)
{
    size_t o = 0;
    for (; *in && o + 7 < size; in++) {
        const char *e = *in == '<' ? "&lt;" : *in == '>' ? "&gt;" : *in == '&' ? "&amp;" : *in == '"' ? "&quot;" : NULL;
        if (e) o += strlcpy(out + o, e, size - o);
        else out[o++] = *in;
    }
    out[o] = 0;
}

static esp_err_t page(httpd_req_t *r)
{
    static const char head[] = "<!doctype html><meta charset=utf-8><meta name=viewport content='width=device-width'>"
        "<title>DipDesk Bridge</title><style>body{font:17px sans-serif;margin:0;background:#000;color:#eee}h1{background:#ffd000;color:#000;"
        "margin:0;padding:12px 18px;font-size:24px}h3{color:#ffd000;margin:22px 0 4px}main{padding:6px 18px 18px}label{display:block;margin:10px 0 4px}"
        "input{font:inherit;width:100%;max-width:320px;padding:8px;box-sizing:border-box}input[type=checkbox]{width:auto;margin-right:8px}"
        "button{font:inherit;font-weight:700;background:#ffd000;border:0;padding:10px 18px;margin-top:14px;cursor:pointer}"
        ".m{color:#aaa;font-size:15px}</style><h1>DipDesk Bridge</h1><main>";
    char ssid[200], body[1800];
    html_escape(ssid, sizeof ssid, B.sta_ssid);
    int n = snprintf(body, sizeof body,
             "<p>NanoVNA: <b>%s</b><br>In use by: %s<br>USB power for the NanoVNA: %s</p>"
             "<form method=post action=/save>"
             "<h3>Home Wi-Fi</h3><p class=m>%s</p>"
             "<label>Network name<input name=s maxlength=32 value=\"%s\"></label>"
             "<label>Password <span class=m>(leave empty to keep it)</span><input name=p type=password maxlength=64></label>"
             "<h3>The bridge's own Wi-Fi, %s</h3>"
             "<label>New password <span class=m>(8 to 11 characters; leave empty to keep it)</span><input name=a maxlength=11></label>",
             B.nano ? "connected" : "not connected", B.link == LINK_NONE ? "nobody" : B.peer, B.power,
             B.sta_ssid[0] ? (B.sta_ip[0] ? "Joined. DipDesk on your home network finds the bridge by itself." : "Not joined yet: check the name and password.")
                           : "Not set up. Set it up to use the bridge from a computer on your home network.",
             ssid, B.name);
    if (board_can_power())
        n += snprintf(body + n, sizeof body - n,
             "<h3>Power</h3><label><input type=checkbox name=w value=1%s>Power the NanoVNA from the bridge</label>"
             "<p class=m>Leave this off if your NanoVNA has a battery. Turn it on only if the NanoVNA doesn't show up without it.</p>",
             B.power_want ? " checked" : "");
    else
        n += snprintf(body + n, sizeof body - n,
             "<p class=m>This board can't switch power for the NanoVNA. It gives it power only if its USB-OTG jumper is bridged.</p>");
    snprintf(body + n, sizeof body - n,
             "<button>SAVE AND RESTART</button></form>"
             "<form method=post action=/forget><button>FORGET HOME WI-FI</button></form>"
             "<p class=m>Version %s.</p></main>", BRIDGE_VERSION);
    httpd_resp_set_type(r, "text/html");
    httpd_resp_sendstr_chunk(r, head);
    httpd_resp_sendstr_chunk(r, body);
    return httpd_resp_sendstr_chunk(r, NULL);
}

static void url_decode(char *s)
{
    char *o = s;
    for (; *s; s++) {
        if (*s == '+') *o++ = ' ';
        else if (*s == '%' && isxdigit((unsigned char)s[1]) && isxdigit((unsigned char)s[2])) {
            char h[3] = {s[1], s[2], 0};
            *o++ = (char)strtol(h, NULL, 16);
            s += 2;
        } else *o++ = *s;
    }
    *o = 0;
}

static void restart_soon(void *arg)
{
    vTaskDelay(pdMS_TO_TICKS(800));
    esp_restart();
}

static esp_err_t done(httpd_req_t *r, const char *msg)
{
    char b[500];
    snprintf(b, sizeof b, "<!doctype html><meta charset=utf-8><meta name=viewport content='width=device-width'>"
             "<body style='font:17px sans-serif;background:#000;color:#eee;padding:18px'><p>%s</p><p>The bridge is restarting.</p><p><a href=/ style=color:#ffd000>Back</a></p>", msg);
    httpd_resp_sendstr(r, b);
    xTaskCreate(restart_soon, "restart", 2048, NULL, 5, NULL);
    return ESP_OK;
}

static esp_err_t save(httpd_req_t *r)
{
    char q[512] = {0}, ssid[100] = {0}, pass[200] = {0}, ap[40] = {0}, w[4] = {0};
    int got = 0, n;
    while (got < (int)sizeof q - 1 && (n = httpd_req_recv(r, q + got, sizeof q - 1 - got)) > 0) got += n;
    if (got <= 0) return ESP_FAIL;
    httpd_query_key_value(q, "s", ssid, sizeof ssid);
    httpd_query_key_value(q, "p", pass, sizeof pass);
    httpd_query_key_value(q, "a", ap, sizeof ap);
    httpd_query_key_value(q, "w", w, sizeof w);
    url_decode(ssid);
    url_decode(pass);
    url_decode(ap);
    if (strlen(ssid) > 32 || strlen(pass) > 64 || (ap[0] && (strlen(ap) < 8 || strlen(ap) > 11)))
        return httpd_resp_send_err(r, HTTPD_400_BAD_REQUEST, "Check the names and passwords");
    if (ssid[0]) {
        if (strcmp(ssid, B.sta_ssid) != 0 || pass[0]) save_setting("sta_pass", pass);
        save_setting("sta_ssid", ssid);
    }
    if (ap[0]) save_setting("ap_pass", ap);
    if (board_can_power()) save_setting("power", w[0] == '1' ? "1" : "0");
    return done(r, ap[0] ? "Saved. Join the bridge's own Wi-Fi again with its new password." : "Saved.");
}

static esp_err_t forget(httpd_req_t *r)
{
    save_setting("sta_ssid", NULL);
    save_setting("sta_pass", NULL);
    return done(r, "Home Wi-Fi forgotten.");
}

static void http_start(void)
{
    httpd_config_t c = HTTPD_DEFAULT_CONFIG();
    c.max_open_sockets = 3;
    httpd_handle_t h;
    if (httpd_start(&h, &c) != ESP_OK) return;
    httpd_uri_t u1 = {.uri = "/", .method = HTTP_GET, .handler = page};
    httpd_uri_t u2 = {.uri = "/save", .method = HTTP_POST, .handler = save};
    httpd_uri_t u3 = {.uri = "/forget", .method = HTTP_POST, .handler = forget};
    httpd_register_uri_handler(h, &u1);
    httpd_register_uri_handler(h, &u2);
    httpd_register_uri_handler(h, &u3);
}

// ---------------------------------------------------------------- Wi-Fi

static void on_wifi(void *arg, esp_event_base_t base, int32_t id, void *data)
{
    if (base == WIFI_EVENT && id == WIFI_EVENT_STA_START && B.sta_ssid[0]) esp_wifi_connect();
    else if (base == WIFI_EVENT && id == WIFI_EVENT_STA_DISCONNECTED) {
        if (B.sta_ip[0]) {
            B.sta_ip[0] = 0;
            status_changed();
        }
        if (B.sta_ssid[0]) esp_wifi_connect(); // keeps trying; the bridge's own network works meanwhile
    } else if (base == IP_EVENT && id == IP_EVENT_STA_GOT_IP) {
        ip_event_got_ip_t *e = data;
        snprintf(B.sta_ip, sizeof B.sta_ip, IPSTR, IP2STR(&e->ip_info.ip));
        ESP_LOGI(TAG, "joined %s as %s", B.sta_ssid, B.sta_ip);
        status_changed();
    }
}

void net_start(void)
{
    nvs_handle_t h;
    if (nvs_open("bridge", NVS_READONLY, &h) == ESP_OK) {
        size_t n = sizeof B.sta_ssid;
        if (nvs_get_str(h, "sta_ssid", B.sta_ssid, &n) != ESP_OK) B.sta_ssid[0] = 0;
        n = sizeof sta_pass;
        if (nvs_get_str(h, "sta_pass", sta_pass, &n) != ESP_OK) sta_pass[0] = 0;
        nvs_close(h);
    }
    ESP_ERROR_CHECK(esp_netif_init());
    ESP_ERROR_CHECK(esp_event_loop_create_default());
    esp_netif_create_default_wifi_ap();
    esp_netif_t *sta = esp_netif_create_default_wifi_sta();
    esp_netif_set_hostname(sta, "dipdesk-bridge");
    wifi_init_config_t wc = WIFI_INIT_CONFIG_DEFAULT();
    ESP_ERROR_CHECK(esp_wifi_init(&wc));
    esp_event_handler_register(WIFI_EVENT, ESP_EVENT_ANY_ID, on_wifi, NULL);
    esp_event_handler_register(IP_EVENT, IP_EVENT_STA_GOT_IP, on_wifi, NULL);
    esp_wifi_set_storage(WIFI_STORAGE_RAM);
    ESP_ERROR_CHECK(esp_wifi_set_mode(WIFI_MODE_APSTA));
    wifi_config_t ap = {.ap = {.channel = 6, .max_connection = 3, .authmode = WIFI_AUTH_WPA2_PSK, .pmf_cfg = {.capable = true}}};
    strlcpy((char *)ap.ap.ssid, B.name, sizeof ap.ap.ssid);
    ap.ap.ssid_len = strlen(B.name);
    strlcpy((char *)ap.ap.password, B.ap_pass, sizeof ap.ap.password);
    ESP_ERROR_CHECK(esp_wifi_set_config(WIFI_IF_AP, &ap));
    if (B.sta_ssid[0]) {
        wifi_config_t st = {0};
        strlcpy((char *)st.sta.ssid, B.sta_ssid, sizeof st.sta.ssid);
        strlcpy((char *)st.sta.password, sta_pass, sizeof st.sta.password);
        st.sta.threshold.authmode = sta_pass[0] ? WIFI_AUTH_WPA_PSK : WIFI_AUTH_OPEN;
        esp_wifi_set_config(WIFI_IF_STA, &st);
    }
    ESP_ERROR_CHECK(esp_wifi_start());
    esp_wifi_set_ps(WIFI_PS_NONE); // quicker replies; the bridge isn't a battery saver
    xTaskCreate(tcp_task, "tcp", 4096, NULL, 11, NULL);
    xTaskCreate(udp_task, "udp", 3072, NULL, 5, NULL);
    http_start();
}
