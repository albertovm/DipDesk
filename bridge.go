package main

// Wireless: the DipDesk Bridge (an ESP32-S3 board, firmware in bridge/) is the
// NanoVNA's USB host and passes its link through, unchanged, over Wi-Fi (one TCP
// connection) or Bluetooth LE (the Nordic UART Service). DipDesk then talks to the
// NanoVNA exactly as over a USB cable.

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	bridgeTCP   = 5025 // tests use other ports
	bridgeUDP   = 5026
	bridgeProbe = []string{"255.255.255.255", "192.168.4.1"} // everyone here, and the bridge's own network
)

// portEntry is one way to reach a NanoVNA, as the connect screen lists it.
type portEntry struct {
	Name   string `json:"name"`            // what apiConnect takes: COM3, /dev/ttyACM0, wifi:192.168.4.1, ble:AA:BB:..
	Label  string `json:"label,omitempty"` // for wireless: the bridge's name and how it's reached
	H4     bool   `json:"h4"`              // a NanoVNA is there and free
	Bridge bool   `json:"bridge,omitempty"`
	Busy   bool   `json:"busy,omitempty"` // the bridge is in use by another program
	Nano   bool   `json:"nano,omitempty"` // a NanoVNA is plugged into the bridge
}

type bridgeSeen struct {
	portEntry
	seen time.Time
}

type bridgeFinder struct {
	mu       sync.Mutex
	seen     map[string]*bridgeSeen
	started  bool
	asked    time.Time // the connect screen is open: keep looking
	bleState string    // "", "off" (no Bluetooth here), "on"
}

var finder = &bridgeFinder{seen: map[string]*bridgeSeen{}}

func (f *bridgeFinder) found(e portEntry) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen[e.Name] = &bridgeSeen{e, time.Now()}
}

// list returns the bridges heard from lately, and keeps looking while it's asked.
func (f *bridgeFinder) list() []portEntry {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = time.Now()
	if !f.started {
		f.started = true
		go f.udpLoop()
		go f.bleLoop()
	}
	out := []portEntry{}
	for k, b := range f.seen {
		if time.Since(b.seen) > 12*time.Second {
			delete(f.seen, k)
			continue
		}
		out = append(out, b.portEntry)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].H4 != out[j].H4 {
			return out[i].H4
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (f *bridgeFinder) looking() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return time.Since(f.asked) < 10*time.Second
}

func (f *bridgeFinder) entry(name string) (portEntry, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.seen[name]
	if !ok {
		return portEntry{}, false
	}
	return b.portEntry, true
}

// udpLoop asks "DIPDESK?" on the local networks every two seconds while the connect screen is open.
func (f *bridgeFinder) udpLoop() {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		return
	}
	defer c.Close()
	go func() {
		buf := make([]byte, 512)
		for {
			n, from, err := c.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if e, ok := parseBridgeReply(string(buf[:n]), from.IP.String()); ok {
				f.found(e)
			}
		}
	}()
	for {
		if f.looking() {
			for _, a := range bridgeProbe {
				c.WriteToUDP([]byte("DIPDESK?"), &net.UDPAddr{IP: net.ParseIP(a), Port: bridgeUDP})
			}
		}
		time.Sleep(2 * time.Second)
	}
}

// parseBridgeReply reads "DIPDESK name=DipDesk-1A2B nano=1 busy=0 tcp=5025 version=1.0".
func parseBridgeReply(s, ip string) (portEntry, bool) {
	f := strings.Fields(s)
	if len(f) < 2 || f[0] != "DIPDESK" {
		return portEntry{}, false
	}
	kv := map[string]string{}
	for _, w := range f[1:] {
		if k, v, ok := strings.Cut(w, "="); ok {
			kv[k] = v
		}
	}
	addr := ip
	if p, _ := strconv.Atoi(kv["tcp"]); p > 0 && p != 5025 {
		addr = net.JoinHostPort(ip, strconv.Itoa(p))
	}
	name := kv["name"]
	if name == "" {
		name = "DipDesk Bridge"
	}
	e := portEntry{Name: "wifi:" + addr, Bridge: true, Nano: kv["nano"] == "1", Busy: kv["busy"] == "1"}
	e.H4 = e.Nano && !e.Busy
	e.Label = name + " by Wi-Fi (" + ip + ")"
	return e, true
}

// ---------------------------------------------------------------------------
// Opening a wireless link

func isWireless(name string) bool {
	return strings.HasPrefix(name, "wifi:") || strings.HasPrefix(name, "ble:")
}

// wirelessLabel: how the status bar names it.
func wirelessLabel(name string) string {
	if e, ok := finder.entry(name); ok && e.Label != "" {
		return e.Label
	}
	if strings.HasPrefix(name, "wifi:") {
		return "Bridge by Wi-Fi (" + strings.TrimPrefix(name, "wifi:") + ")"
	}
	return "Bridge by Bluetooth"
}

// openWireless opens wifi:host[:port] or ble:address.
func openWireless(name string) (Port, error) {
	if e, ok := finder.entry(name); ok {
		if !e.Nano {
			return nil, errors.New("the bridge has no NanoVNA plugged in. Plug it into the bridge's USB socket and switch it on")
		}
		if e.Busy {
			return nil, errors.New("the bridge is in use by another program or computer. Close it there, then try again")
		}
	}
	if strings.HasPrefix(name, "ble:") {
		return openBLE(strings.TrimPrefix(name, "ble:"))
	}
	host := strings.TrimSpace(strings.TrimPrefix(name, "wifi:"))
	if host == "" {
		return nil, errors.New("type the bridge's address, as its screen shows it")
	}
	if _, _, err := net.SplitHostPort(host); err != nil {
		host = net.JoinHostPort(host, strconv.Itoa(bridgeTCP))
	}
	c, err := net.DialTimeout("tcp", host, 4*time.Second)
	if err != nil {
		return nil, fmt.Errorf("could not reach the bridge at %s. Check that this computer is on the bridge's Wi-Fi or the same home network", strings.TrimPrefix(name, "wifi:"))
	}
	if t, ok := c.(*net.TCPConn); ok {
		t.SetNoDelay(true)
		t.SetKeepAlive(true)
		t.SetKeepAlivePeriod(5 * time.Second)
	}
	return &tcpPort{c: c}, nil
}

// hungUp turns the first error on a fresh wireless link into something useful:
// the bridge hangs up straight away when it has no NanoVNA or is in use.
func hungUp(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, errBridgeGone) || strings.Contains(err.Error(), "connection reset") {
		return errors.New("the bridge hung up: no NanoVNA is plugged into it, or another program is using it")
	}
	return err
}

var errBridgeGone = errors.New("the bridge closed the connection")

type tcpPort struct{ c net.Conn }

func (p *tcpPort) Read(b []byte) (int, error) {
	p.c.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	n, err := p.c.Read(b)
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return n, nil
	}
	if err == io.EOF {
		err = errBridgeGone
	}
	return n, err
}

func (p *tcpPort) Write(b []byte) (int, error) {
	p.c.SetWriteDeadline(time.Now().Add(3 * time.Second))
	return p.c.Write(b)
}

func (p *tcpPort) Close() error { return p.c.Close() }

// allPorts: USB serial ports, then bridges found by Wi-Fi and Bluetooth.
func allPorts() map[string]any {
	out := []portEntry{}
	for _, p := range listPorts() {
		out = append(out, portEntry{Name: p.Name, H4: p.H4})
	}
	out = append(out, finder.list()...)
	finder.mu.Lock()
	ble := finder.bleState
	finder.mu.Unlock()
	return map[string]any{"ports": out, "ble": ble}
}

func init() {
	if v := os.Getenv("DIPDESK_BRIDGE_PROBE"); v != "" { // tests: where to look for bridges
		bridgeProbe = strings.Split(v, ",")
	}
}

// runFakeBridge acts as the bridge firmware does, with a simulated NanoVNA (or none), for testing.
func runFakeBridge(withNano, v2 bool) {
	var mu sync.Mutex
	busy := false
	u, err := net.ListenUDP("udp4", &net.UDPAddr{Port: bridgeUDP})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	go func() {
		buf := make([]byte, 64)
		for {
			n, from, err := u.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if strings.HasPrefix(string(buf[:n]), "DIPDESK?") {
				mu.Lock()
				r := fmt.Sprintf("DIPDESK name=DipDesk-FAKE nano=%d busy=%d tcp=%d version=1.0\n", b2i(withNano), b2i(busy), bridgeTCP)
				mu.Unlock()
				u.WriteToUDP([]byte(r), from)
			}
		}
	}()
	l, err := net.Listen("tcp4", fmt.Sprintf(":%d", bridgeTCP))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("fake bridge on", bridgeTCP, bridgeUDP)
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		mu.Lock()
		refuse := busy || !withNano
		if !refuse {
			busy = true
		}
		mu.Unlock()
		if refuse {
			c.Close()
			continue
		}
		go func() {
			sim := newSim(true)
			if v2 {
				sim = newSimV2(true)
			}
			done := make(chan struct{})
			go func() { // NanoVNA to the program
				b := make([]byte, 4096)
				for {
					select {
					case <-done:
						return
					default:
					}
					n, err := sim.Read(b)
					if err != nil {
						return
					}
					if n > 0 {
						if _, err := c.Write(b[:n]); err != nil {
							return
						}
					}
				}
			}()
			b := make([]byte, 512)
			for {
				n, err := c.Read(b)
				if err != nil {
					break
				}
				sim.Write(b[:n])
			}
			close(done)
			sim.Close()
			c.Close()
			mu.Lock()
			busy = false
			mu.Unlock()
		}()
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// isNanoID: the USB vendor:product of a NanoVNA. 0483:5740 is the NanoVNA-H, H4 and
// most others; 04b4:0008 is the NanoVNA V2 family (S-A-A-2, SAA-2N, V2 Plus).
func isNanoID(id string) bool { return id == "0483:5740" || id == "04b4:0008" }
