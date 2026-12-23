//go:build linux || windows || (darwin && cgo)

package main

// Bluetooth LE to the DipDesk Bridge: Windows (WinRT) and Linux (BlueZ), no drivers to install.

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"tinygo.org/x/bluetooth"
)

var (
	nusService = bluetooth.NewUUID([16]byte{0x6e, 0x40, 0x00, 0x01, 0xb5, 0xa3, 0xf3, 0x93, 0xe0, 0xa9, 0xe5, 0x0e, 0x24, 0xdc, 0xca, 0x9e})
	nusRX      = bluetooth.NewUUID([16]byte{0x6e, 0x40, 0x00, 0x02, 0xb5, 0xa3, 0xf3, 0x93, 0xe0, 0xa9, 0xe5, 0x0e, 0x24, 0xdc, 0xca, 0x9e})
	nusTX      = bluetooth.NewUUID([16]byte{0x6e, 0x40, 0x00, 0x03, 0xb5, 0xa3, 0xf3, 0x93, 0xe0, 0xa9, 0xe5, 0x0e, 0x24, 0xdc, 0xca, 0x9e})
)

var ble struct {
	mu       sync.Mutex
	ok       bool
	scanning bool
	addrs    map[string]bluetooth.Address
	names    map[string]string
	port     *blePort // the open link, if any
}

func (f *bridgeFinder) setBLE(s string) { f.mu.Lock(); f.bleState = s; f.mu.Unlock() }

func (f *bridgeFinder) bleLoop() {
	a := bluetooth.DefaultAdapter
	if os.Getenv("DIPDESK_NO_BLE") != "" {
		f.setBLE("off")
		return
	}
	if err := a.Enable(); err != nil {
		f.setBLE("off")
		return
	}
	ble.mu.Lock()
	ble.ok, ble.addrs, ble.names = true, map[string]bluetooth.Address{}, map[string]string{}
	ble.mu.Unlock()
	f.setBLE("on")
	a.SetConnectHandler(func(d bluetooth.Device, connected bool) {
		if connected {
			return
		}
		ble.mu.Lock()
		p := ble.port
		ble.mu.Unlock()
		if p != nil {
			p.gone()
		}
	})
	for {
		ble.mu.Lock()
		busy := ble.port != nil
		ble.mu.Unlock()
		if f.looking() && !busy {
			bleScan(a, 4*time.Second)
			time.Sleep(3 * time.Second)
		} else {
			time.Sleep(time.Second)
		}
	}
}

// bleScan listens for bridges' advertisements for a while.
func bleScan(a *bluetooth.Adapter, d time.Duration) {
	ble.mu.Lock()
	ble.scanning = true
	ble.mu.Unlock()
	t := time.AfterFunc(d, func() { a.StopScan() })
	a.Scan(func(_ *bluetooth.Adapter, r bluetooth.ScanResult) {
		key := strings.ToUpper(r.Address.String())
		ble.mu.Lock()
		defer ble.mu.Unlock()
		if n := r.LocalName(); n != "" {
			ble.names[key] = n
		}
		status, ours := -1, r.HasServiceUUID(nusService)
		for _, m := range r.ManufacturerData() {
			if m.CompanyID == 0xffff && len(m.Data) >= 3 && m.Data[0] == 'D' && m.Data[1] == 'D' {
				status, ours = int(m.Data[2]), true
			}
		}
		if !ours {
			return
		}
		ble.addrs[key] = r.Address
		name := ble.names[key]
		if name == "" {
			name = "DipDesk Bridge"
		}
		e := portEntry{Name: "ble:" + key, Label: name + " by Bluetooth", Bridge: true, Nano: status&1 != 0, Busy: status&2 != 0}
		if status < 0 { // no state heard yet: let it be tried
			e.Nano = true
		}
		e.H4 = e.Nano && !e.Busy
		go finder.found(e)
	})
	t.Stop()
	ble.mu.Lock()
	ble.scanning = false
	ble.mu.Unlock()
}

func bleAvailable() bool { ble.mu.Lock(); defer ble.mu.Unlock(); return ble.ok }

func openBLE(addr string) (Port, error) {
	ble.mu.Lock()
	ok, a, known, scanning := ble.ok, bluetooth.DefaultAdapter, false, ble.scanning
	var address bluetooth.Address
	if ble.addrs != nil {
		address, known = ble.addrs[strings.ToUpper(addr)]
	}
	ble.mu.Unlock()
	if !ok {
		return nil, errors.New("Bluetooth isn't available on this computer, or it's switched off")
	}
	if !known {
		return nil, errors.New("that bridge hasn't been seen by Bluetooth lately. Check it's switched on and nearby")
	}
	if scanning {
		a.StopScan()
		time.Sleep(200 * time.Millisecond)
	}
	type res struct {
		d   bluetooth.Device
		err error
	}
	ch := make(chan res, 1)
	go func() {
		d, err := a.Connect(address, bluetooth.ConnectionParams{ConnectionTimeout: bluetooth.NewDuration(10 * time.Second)})
		ch <- res{d, err}
	}()
	var d bluetooth.Device
	select {
	case r := <-ch:
		if r.err != nil {
			return nil, fmt.Errorf("could not connect to the bridge by Bluetooth: %v", r.err)
		}
		d = r.d
	case <-time.After(15 * time.Second):
		return nil, errors.New("the bridge didn't answer by Bluetooth. Move closer, or check it's switched on")
	}
	fail := func(what string, err error) (Port, error) {
		d.Disconnect()
		return nil, fmt.Errorf("the bridge's Bluetooth link %s: %v", what, err)
	}
	svcs, err := d.DiscoverServices([]bluetooth.UUID{nusService})
	if err != nil || len(svcs) == 0 {
		return fail("has no serial service", err)
	}
	chars, err := svcs[0].DiscoverCharacteristics([]bluetooth.UUID{nusRX, nusTX})
	if err != nil {
		return fail("is missing parts", err)
	}
	p := &blePort{dev: d, in: make(chan []byte, 1024), closed: make(chan struct{}), chunk: 20}
	var tx *bluetooth.DeviceCharacteristic
	for i := range chars {
		switch chars[i].UUID() {
		case nusRX:
			p.rx = chars[i]
		case nusTX:
			tx = &chars[i]
		}
	}
	if tx == nil {
		return fail("is missing parts", errors.New("no TX"))
	}
	if err := tx.EnableNotifications(func(b []byte) {
		c := make([]byte, len(b))
		copy(c, b)
		select {
		case p.in <- c:
		case <-p.closed:
		}
	}); err != nil {
		return fail("wouldn't send", err)
	}
	if m, err := p.rx.GetMTU(); err == nil && m > 23 {
		p.chunk = min(int(m)-3, 244)
	}
	ble.mu.Lock()
	ble.port = p
	ble.mu.Unlock()
	return p, nil
}

type blePort struct {
	dev    bluetooth.Device
	rx     bluetooth.DeviceCharacteristic
	in     chan []byte
	pend   []byte
	chunk  int
	closed chan struct{}
	once   sync.Once
}

func (p *blePort) gone() { p.once.Do(func() { close(p.closed) }) }

func (p *blePort) Read(b []byte) (int, error) {
	if len(p.pend) == 0 {
		select {
		case p.pend = <-p.in:
		case <-p.closed:
			select { // what arrived before the end still counts
			case p.pend = <-p.in:
			default:
				return 0, errBridgeGone
			}
		case <-time.After(50 * time.Millisecond):
			return 0, nil
		}
	}
	n := copy(b, p.pend)
	p.pend = p.pend[n:]
	for n < len(b) { // take what else is waiting
		select {
		case more := <-p.in:
			k := copy(b[n:], more)
			n += k
			if k < len(more) {
				p.pend = more[k:]
				return n, nil
			}
		default:
			return n, nil
		}
	}
	return n, nil
}

func (p *blePort) Write(b []byte) (int, error) {
	done := 0
	for done < len(b) {
		select {
		case <-p.closed:
			return done, errBridgeGone
		default:
		}
		end := min(done+p.chunk, len(b))
		if _, err := p.rx.WriteWithoutResponse(b[done:end]); err != nil {
			return done, err
		}
		done = end
	}
	return done, nil
}

func (p *blePort) Close() error {
	p.gone()
	ble.mu.Lock()
	if ble.port == p {
		ble.port = nil
	}
	ble.mu.Unlock()
	return p.dev.Disconnect()
}
