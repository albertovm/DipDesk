package main

// Reading macOS's ioreg listing, kept apart from platform_darwin.go so it's tested everywhere.

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	reIOObj  = regexp.MustCompile(`\+-o .*<class (IOUSBHostDevice|IOUSBDevice)\b`)
	reIOProp = regexp.MustCompile(`"(idVendor|idProduct|IOCalloutDevice)" = (?:"([^"]*)"|(\d+))`)
)

// usbIDs maps each USB serial port to its device's "vvvv:pppp", from ioreg's view
// of the USB devices: each serial port sits below the device it belongs to.
func parseIoreg(text string) map[string]string {
	m := map[string]string{}
	vid, pid := -1, -1
	for _, l := range strings.Split(text, "\n") {
		if reIOObj.MatchString(l) {
			vid, pid = -1, -1
			continue
		}
		p := reIOProp.FindStringSubmatch(l)
		if p == nil {
			continue
		}
		switch p[1] {
		case "idVendor":
			vid, _ = strconv.Atoi(p[3])
		case "idProduct":
			pid, _ = strconv.Atoi(p[3])
		case "IOCalloutDevice":
			if vid >= 0 && pid >= 0 {
				m[p[2]] = fmt.Sprintf("%04x:%04x", vid, pid)
			}
		}
	}
	return m
}
