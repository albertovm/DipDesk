# DipDesk Bridge: passes a NanoVNA's USB connection through over Wi-Fi or Bluetooth LE.
# For the Espressif ESP32-S3-USB-OTG board. Build with ESP-IDF 5.4: idf.py build
cmake_minimum_required(VERSION 3.16)
set(EXTRA_COMPONENT_DIRS components)
include($ENV{IDF_PATH}/tools/cmake/project.cmake)
project(dipdesk-bridge)
