idf_component_register(SRCS "main.c" "usb.c" "net.c" "ble.c" "display.c" "board.c"
                       INCLUDE_DIRS "."
                       REQUIRES usb usb_host_cdc_acm esp_wifi esp_netif esp_event nvs_flash bt esp_http_server
                                esp_lcd esp_driver_gpio esp_driver_ledc esp_driver_spi esp_driver_rmt esp_adc esp_timer)
