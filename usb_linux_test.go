package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// ptySim puts the simulated NanoVNA behind a real Linux terminal device.
func ptySim(t *testing.T) (string, *os.File) {
	t.Helper()
	m, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skip("no pseudo terminals here")
	}
	var unlock, n int32
	for _, c := range []struct {
		req uintptr
		v   *int32
	}{{syscall.TIOCSPTLCK, &unlock}, {syscall.TIOCGPTN, &n}} {
		if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, m.Fd(), c.req, uintptr(unsafe.Pointer(c.v))); e != 0 {
			t.Fatal(e)
		}
	}
	s := newSim(false)
	go func() {
		b := make([]byte, 16384)
		for {
			n, err := s.Read(b)
			if err != nil {
				return
			}
			if _, err := m.Write(b[:n]); err != nil {
				return
			}
		}
	}()
	go func() {
		b := make([]byte, 256)
		for {
			n, err := m.Read(b)
			if err != nil && !errors.Is(err, syscall.EIO) { // EIO: nobody has the other end open yet
				return
			}
			if err != nil {
				time.Sleep(time.Millisecond)
				continue
			}
			s.Write(b[:n])
		}
	}()
	t.Cleanup(func() { s.Close(); m.Close() })
	return fmt.Sprintf("/dev/pts/%d", n), m
}

func TestLinuxSerial(t *testing.T) {
	name, m := ptySim(t)
	p, err := openSerial(name)
	if err != nil {
		t.Fatal(err)
	}
	d, err := openDevice(p, name)
	if err != nil {
		t.Fatal(err)
	}
	if d.Version == "" || d.MaxPoints != 401 {
		t.Errorf("version %q, %d points", d.Version, d.MaxPoints)
	}
	for i := 0; i < 20; i++ { // binary replies hold every byte value, so this catches any translation
		s11, _, err := d.Scan(context.Background(), 1e6, 30e6, 401, 1, false, false, nil)
		if err != nil || len(s11) != 401 {
			t.Fatalf("sweep %d: %d points, %v", i, len(s11), err)
		}
	}
	m.Close() // unplugged
	if _, _, err := d.Scan(context.Background(), 1e6, 30e6, 401, 1, false, false, nil); err == nil {
		t.Error("an unplugged NanoVNA went unnoticed")
	}
	if _, err := openSerial("/etc/passwd"); err == nil {
		t.Error("opened something that is not a serial port")
	}
	if _, err := openSerial("/dev/ttyACM99"); err == nil || !strings.Contains(err.Error(), "gone") {
		t.Errorf("missing port: %v", err)
	}
}

func TestLinuxPorts(t *testing.T) {
	root := t.TempDir()
	defer func(s string) { sysTTY = s }(sysTTY)
	sysTTY = filepath.Join(root, "class")
	add := func(tty, dev, vid, pid string) {
		usb := filepath.Join(root, "devices", dev)
		iface := filepath.Join(usb, dev+":1.0")
		os.MkdirAll(iface, 0o755)
		os.MkdirAll(filepath.Join(sysTTY, tty), 0o755)
		os.WriteFile(filepath.Join(usb, "idVendor"), []byte(vid+"\n"), 0o644)
		os.WriteFile(filepath.Join(usb, "idProduct"), []byte(pid+"\n"), 0o644)
		os.Symlink(iface, filepath.Join(sysTTY, tty, "device"))
	}
	add("ttyUSB0", "1-1", "0403", "6001")
	add("ttyACM0", "1-2", "2341", "0043")
	add("ttyACM10", "1-3", "0483", "5740")
	add("ttyACM2", "1-4", "0483", "5740")
	add("ttyACM3", "1-6", "04b4", "0008") // a NanoVNA V2
	add("ttyS0", "1-5", "0000", "0000")   // a built-in port: not offered
	got := fmt.Sprint(listPorts())
	if want := "[{/dev/ttyACM2 true} {/dev/ttyACM3 true} {/dev/ttyACM10 true} {/dev/ttyACM0 false} {/dev/ttyUSB0 false}]"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestStartAddress(t *testing.T) {
	dir := t.TempDir()
	a := newApp(dir, dir)
	srv := httptest.NewServer(a.handler())
	defer srv.Close()
	a.addr = strings.TrimPrefix(srv.URL, "http://")
	u := ticketFrom(srv.URL, a.token)
	if u == "" || strings.Contains(u, a.token) {
		t.Fatalf("start address %q", u)
	}
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for i, want := range []int{303, 403} {
		r, err := c.Get(u)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != want {
			t.Errorf("use %d: status %d, want %d", i+1, r.StatusCode, want)
		}
	}
	if ticketFrom(srv.URL, "wrong") != "" {
		t.Error("a wrong token got a start address")
	}
	if _, ok := claim(dir, a); !ok {
		t.Error("the first copy was refused")
	}
	if again, ok := claim(dir, a); ok || again == "" {
		t.Errorf("a second copy: %q %v", again, ok)
	}
	held.Close()
}
