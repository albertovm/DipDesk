//go:build !linux && !windows && !(darwin && cgo)

package main

import "errors"

func (f *bridgeFinder) bleLoop() { f.mu.Lock(); f.bleState = "off"; f.mu.Unlock() }
func bleAvailable() bool         { return false }
func openBLE(string) (Port, error) {
	return nil, errors.New("Bluetooth isn't supported here")
}
