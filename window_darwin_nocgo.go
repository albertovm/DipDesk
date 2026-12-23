//go:build darwin && !cgo

package main

// Built without Apple's tools: a Chromium browser's app window, or the default browser.

func runWindow(url, data string) (opened, closed bool) { return browserWindow(url, data) }
