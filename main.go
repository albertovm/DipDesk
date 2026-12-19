// DipDesk: a Windows app for the NanoVNA-H4 in the style of the DipStick firmware.
//
// This program is free software: you can redistribute it and/or modify it under
// the terms of the GNU General Public License as published by the Free Software
// Foundation, either version 3 of the License, or (at your option) any later
// version. It comes with no warranty. See LICENSE.
package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func main() {
	serve := flag.Bool("serve", false, "print the address and serve, without opening a window")
	data := flag.String("data", "", "folder for settings and calibrations")
	out := flag.String("out", "", "folder for exported files")
	simulate := flag.Bool("simulate", false, "act as an H4 on standard input and output (for testing)")
	flag.Parse()
	if *simulate {
		simulateIO()
		return
	}
	if *data == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			base = "."
		}
		*data = filepath.Join(base, appName)
	}
	if *out == "" {
		*out = filepath.Join(documentsDir(), appName)
	}
	app := newApp(*data, *out)
	l, err := app.listen()
	if err != nil {
		showError("DipDesk could not start: " + err.Error())
		os.Exit(1)
	}
	go http.Serve(l, app.handler())
	if *serve {
		fmt.Println(app.url())
		select {}
	}
	if !runWindow(app.url(), *data) {
		// No WebView2 on this PC: use the default browser, and stop when its tab has gone quiet
		if err := openURL(app.url()); err != nil {
			showError("DipDesk needs the Microsoft Edge WebView2 Runtime, or a web browser. Neither could be started.")
			os.Exit(1)
		}
		for {
			time.Sleep(10 * time.Second)
			app.mu.Lock()
			quiet := time.Since(app.lastSeen)
			app.mu.Unlock()
			if quiet > 3*time.Minute {
				break
			}
		}
	}
	app.disconnect()
}
