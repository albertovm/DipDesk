//go:build darwin && cgo

package main

/*
#cgo CFLAGS: -fobjc-arc -mmacosx-version-min=13.0
#cgo LDFLAGS: -mmacosx-version-min=13.0 -framework Cocoa -framework WebKit -framework IOKit
#include <stdlib.h>
#include "platform_darwin.h"
*/
import "C"

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Cocoa must run on the initial OS thread, including when launched by Finder.
func init() { runtime.LockOSThread() }

type PortInfo struct {
	Name string `json:"name"`
	H4   bool   `json:"h4"`
}

func listPorts() []PortInfo {
	out := []PortInfo{}
	p := C.dipdesk_ports()
	if p != nil {
		defer C.free(unsafe.Pointer(p))
		_ = json.Unmarshal([]byte(C.GoString(p)), &out)
	}
	return out
}

// Only accept callout devices; tty.* would duplicate the same hardware.
func validMacPort(name string) bool {
	return filepath.Dir(name) == "/dev" && strings.HasPrefix(filepath.Base(name), "cu.") && len(filepath.Base(name)) > 3
}

type macPort struct{ f *os.File }

func openSerial(name string) (Port, error) {
	if !validMacPort(name) {
		return nil, errors.New("pick a USB serial port")
	}
	f, err := os.OpenFile(name, os.O_RDWR|syscall.O_NOCTTY|syscall.O_NONBLOCK, 0)
	if err != nil {
		if errors.Is(err, syscall.EBUSY) {
			return nil, fmt.Errorf("%s is in use. Close NanoVNA Saver or any other program using the NanoVNA", name)
		}
		return nil, fmt.Errorf("could not open %s; check the USB cable and that the NanoVNA is switched on: %w", name, err)
	}
	if err = configureMacSerial(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("could not set up %s: %w", name, err)
	}
	return &macPort{f}, nil
}

func configureMacSerial(f *os.File) error {
	c, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var setupErr error
	err = c.Control(func(fd uintptr) {
		ioctl := func(req, arg uintptr) error {
			_, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, req, arg)
			if e != 0 {
				return e
			}
			return nil
		}
		// Darwin's termios layout, speed fields and ioctl numbers differ from Linux.
		var t syscall.Termios
		if setupErr = ioctl(syscall.TIOCGETA, uintptr(unsafe.Pointer(&t))); setupErr != nil {
			return
		}
		t.Iflag, t.Oflag, t.Lflag = 0, 0, 0
		t.Cflag = syscall.CS8 | syscall.CREAD | syscall.CLOCAL
		t.Ispeed, t.Ospeed = syscall.B115200, syscall.B115200
		t.Cc[syscall.VMIN], t.Cc[syscall.VTIME] = 1, 0
		if setupErr = ioctl(syscall.TIOCEXCL, 0); setupErr != nil {
			return
		}
		if setupErr = ioctl(syscall.TIOCSETA, uintptr(unsafe.Pointer(&t))); setupErr != nil {
			return
		}
		lines := int32(syscall.TIOCM_DTR | syscall.TIOCM_RTS)
		if setupErr = ioctl(syscall.TIOCMBIS, uintptr(unsafe.Pointer(&lines))); setupErr != nil && setupErr != syscall.ENOTTY {
			return
		}
		which := int32(syscall.TCIOFLUSH)
		setupErr = ioctl(syscall.TIOCFLUSH, uintptr(unsafe.Pointer(&which)))
	})
	if err != nil {
		return err
	}
	return setupErr
}

func (p *macPort) Read(b []byte) (int, error) {
	if err := p.f.SetReadDeadline(time.Now().Add(50 * time.Millisecond)); err != nil {
		return 0, err
	}
	n, err := p.f.Read(b)
	if errors.Is(err, os.ErrDeadlineExceeded) {
		err = nil
	} else if err == io.EOF {
		err = errors.New("the port closed")
	}
	return n, err
}
func (p *macPort) Write(b []byte) (int, error) {
	if err := p.f.SetWriteDeadline(time.Now().Add(2 * time.Second)); err != nil {
		return 0, err
	}
	n, err := p.f.Write(b)
	if errors.Is(err, os.ErrDeadlineExceeded) {
		err = errors.New("write timed out")
	}
	if err == nil && n != len(b) {
		err = io.ErrShortWrite
	}
	return n, err
}
func (p *macPort) Close() error { return p.f.Close() }

func runWindow(url, data string) (bool, bool) {
	if url == "dipdesk:activated" {
		return true, true
	}
	u := C.CString(url)
	defer C.free(unsafe.Pointer(u))
	C.dipdesk_window(u)
	return true, true
}
func showError(message string) {
	fmt.Fprintln(os.Stderr, message)
	s := C.CString(message)
	defer C.free(unsafe.Pointer(s))
	C.dipdesk_error(s)
}
func openURL(u string) error    { return exec.Command("/usr/bin/open", u).Run() }
func openFolder(d string) error { return exec.Command("/usr/bin/open", d).Run() }
func documentsDir() string      { home, _ := os.UserHomeDir(); return filepath.Join(home, "Documents") }

// A lock stays held until exit. Store a PID so a second launch activates the
// existing Cocoa window instead of starting another measurement session.
var macLock *os.File

func claim(data string, app *App) (string, bool) {
	if err := os.MkdirAll(data, 0700); err != nil {
		return "", true
	}
	f, err := os.OpenFile(filepath.Join(data, "running-macos"), os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return "", true
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		defer f.Close()
		var pid int
		var base, token string
		if _, err := fmt.Fscan(f, &pid, &base, &token); err != nil {
			return "", false
		}
		// Verify the live instance before using its PID (a PID may have been reused).
		ticket := ticketFrom(base, token)
		if ticket == "" {
			return "", false
		}
		if C.dipdesk_activate(C.int(pid)) != 0 {
			return "dipdesk:activated", false
		}
		return ticket, false
	}
	if err = f.Truncate(0); err == nil {
		_, err = fmt.Fprintf(f, "%d http://%s %s\n", os.Getpid(), app.addr, app.token)
	}
	if err != nil {
		f.Close()
		return "", true
	}
	macLock = f
	return "", true
}
func startURL(a *App) string { return a.ticket() }

const noBrowser = "DipDesk could not open its window or a web browser."
