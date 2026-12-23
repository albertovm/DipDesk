//go:build darwin && cgo

package main

import (
	"bufio"
	"bytes"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestMacSerialRejectsNonCalloutPaths(t *testing.T) {
	for _, path := range []string{"", "/dev/tty.usbmodem1", "/tmp/cu.usbmodem1", "/dev/cu.", "/dev/cu.foo/../../etc/passwd"} {
		if _, err := openSerial(path); err == nil {
			t.Errorf("accepted %q", path)
		}
	}
}

// A real Darwin pseudo-terminal exercises the same file polling and termios
// path as hardware, including binary data and an idle timeout. No NanoVNA needed.
func TestMacSerialPTY(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is needed for the pseudo-terminal fixture")
	}
	cmd := exec.Command(python, "-u", "-c", `
import os, pty, sys
master, slave = pty.openpty()
print(os.ttyname(slave), flush=True)
sys.stdin.readline()
while True:
    data = os.read(master, 4096)
    if not data: break
    os.write(master, data)
`)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { stdin.Close(); cmd.Process.Kill(); cmd.Wait() }()
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(strings.TrimSpace(line), os.O_RDWR|syscall.O_NOCTTY|syscall.O_NONBLOCK, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := configureMacSerial(f); err != nil {
		t.Fatal(err)
	}
	p := &macPort{f}
	if _, err := stdin.Write([]byte("ready\n")); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	b := make([]byte, 1024)
	n, err := p.Read(b)
	if err != nil || n != 0 {
		t.Fatalf("idle read = %d, %v", n, err)
	}
	if elapsed := time.Since(start); elapsed < 30*time.Millisecond || elapsed > time.Second {
		t.Fatalf("idle timeout: %v", elapsed)
	}
	want := []byte{0, 1, 10, 13, 17, 19, 127, 128, 255}
	if _, err := p.Write(want); err != nil {
		t.Fatal(err)
	}
	var got []byte
	deadline := time.Now().Add(2 * time.Second)
	for len(got) < len(want) && time.Now().Before(deadline) {
		n, err := p.Read(b)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, b[:n]...)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("binary round trip = %v; want %v", got, want)
	}
}
