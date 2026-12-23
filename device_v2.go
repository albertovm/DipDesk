package main

// The NanoVNA V2 family (S-A-A-2, SAA-2N, V2 Plus, V2 Plus4, and the LiteVNA)
// speaks a binary protocol of registers instead of the H4's text console:
//
//	0x0D               "indicate": the device answers '2'
//	0x10 a / 0x11 a    read 1 or 2 bytes from register a
//	0x18 a n           read n values from the FIFO at a (0x30), 32 bytes each
//	0x20 a v           write 1 byte; 0x21 2 bytes; 0x23 8 bytes (little-endian)
//
// Registers: 0x00 sweep start (Hz, 8 bytes), 0x10 step (Hz, 8 bytes), 0x20 points,
// 0x22 values per frequency, 0x26 raw mode (2: leave USB mode), 0x30 the FIFO
// (writing it empties it), 0x5C battery mV (LiteVNA), 0xF0 variant, 0xF2 board
// revision, 0xF3 and 0xF4 firmware version.
//
// Each FIFO value: forward, reflected and through as int32 pairs (re, im), then the
// point's index (uint16), then reserved bytes; newer firmware puts a checksum last.
// S11 = reflected / forward and S21 = through / forward, before any calibration
// done on the device's screen. The device sweeps continuously; DipDesk calibrates.

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"time"
)

const (
	v2Indicate = 0x0d
	v2Read     = 0x10
	v2Read2    = 0x11
	v2ReadFIFO = 0x18
	v2Write    = 0x20
	v2Write2   = 0x21
	v2Write8   = 0x23
	v2MinHz    = 50e3
)

type v2State struct {
	on     bool
	hack   bool      // firmware 1.0.1 and older: the first point's S21 is wrong, so sweep one extra
	sweep  [3]uint64 // start, step and points last set
	hasBat bool
}

func (d *Device) v2Send(b ...byte) error {
	if _, err := d.port.Write(b); err != nil {
		return d.fail(fmt.Errorf("lost the link to the NanoVNA: %w", err))
	}
	return nil
}

// v2Drain throws away whatever arrives until the line goes quiet.
func (d *Device) v2Drain() error {
	for quiet := 0; quiet < 2; {
		d.buf = d.buf[:0]
		n, err := d.fill()
		if err != nil {
			return err
		}
		if n == 0 {
			quiet++
		} else {
			quiet = 0
		}
	}
	d.buf = d.buf[:0]
	return nil
}

// v2Get reads n bytes of reply.
func (d *Device) v2Get(n int, idle time.Duration) ([]byte, error) {
	if err := d.need(idle, func(b []byte) bool { return len(b) >= n }); err != nil {
		return nil, err
	}
	out := append([]byte(nil), d.buf[:n]...)
	d.buf = d.buf[n:]
	return out, nil
}

// v2Reset ends any half-sent command, empties the line, and checks it answers '2'.
func (d *Device) v2Reset() error {
	if err := d.v2Send(make([]byte, 16)...); err != nil { // zeros do nothing between commands
		return err
	}
	time.Sleep(50 * time.Millisecond)
	if err := d.v2Drain(); err != nil {
		return err
	}
	if err := d.v2Send(v2Indicate); err != nil {
		return err
	}
	b, err := d.v2Get(1, time.Second)
	if err != nil {
		return err
	}
	if b[0] != '2' {
		return errNoReply
	}
	return nil
}

// isV2 asks "indicate" the way NanoVNA Saver does: a CR is 0x0D, which a V2 answers
// with '2' and the H4's console with a new prompt.
// Silence means a V2 caught halfway through a command, which took the CR as part of it.
func (d *Device) isV2() (bool, error) {
	if err := d.v2Send('\r'); err != nil {
		return false, err
	}
	err := d.need(400*time.Millisecond, func(b []byte) bool { return len(b) > 0 && (b[0] == '2' || atPrompt(b)) })
	if d.dead != nil {
		return false, d.dead
	}
	if len(d.buf) == 0 {
		return d.v2Reset() == nil, d.dead
	}
	return err == nil && d.buf[0] == '2', nil
}

func (d *Device) openV2() error {
	d.v2.on = true
	if err := d.v2Reset(); err != nil {
		return err
	}
	if err := d.v2Send(v2Read, 0xf0, v2Read, 0xf2, v2Read, 0xf3, v2Read, 0xf4); err != nil {
		return err
	}
	r, err := d.v2Get(4, 2*time.Second)
	if err != nil {
		return err
	}
	variant, rev, major, minor := r[0], r[1], r[2], r[3]
	if major == 0xff {
		return errors.New("the NanoVNA V2 is in firmware-update (DFU) mode. Switch it off and on again, without holding the jog switch")
	}
	_ = variant
	d.Version = fmt.Sprintf("%d.%d", major, minor)
	switch rev {
	case 2:
		d.Board = "NanoVNA V2_2"
	case 3:
		d.Board = "NanoVNA V2 Plus"
	case 4:
		d.Board = "NanoVNA V2 Plus4"
	default:
		d.Board = "NanoVNA V2"
	}
	d.v2.hack = major < 1 || major == 1 && minor <= 1
	d.MaxPoints = 1023 // what every V2 firmware takes over USB
	d.DevCal = false   // what comes over USB has none of the screen's calibration
	return nil
}

func (d *Device) readBatteryV2() {
	d.batteryAt = time.Now()
	if err := d.v2Send(v2Read2, 0x5c); err != nil {
		return
	}
	b, err := d.v2Get(2, time.Second)
	if err != nil {
		return
	}
	if mv := int(binary.LittleEndian.Uint16(b)); mv > 2500 && mv < 5000 { // only the LiteVNA has it
		d.battery = min(100, max(0, (mv-3200)*100/900))
	}
}

func (d *Device) closeV2() {
	d.v2Send(v2Write, 0x26, 2) // back to its own screen and sweep
	time.Sleep(50 * time.Millisecond)
}

func v2Checksum(b []byte) byte {
	c := byte(0b01000110)
	for _, x := range b[:31] {
		c = (c ^ (c<<1 | 1)) ^ x
	}
	return c
}

// scanV2 measures n points from f0 to f1 in one pass of the device's sweep.
func (d *Device) scanV2(f0, f1 int64, n int, want21 bool) (s11, s21 []complex128, err error) {
	f0 = max(f0, int64(v2MinHz))
	f1 = max(f1, f0)
	step := int64(0)
	if n > 1 {
		step = int64(math.Round(float64(f1-f0) / float64(n-1)))
	}
	if n > 1 { // the device steps in whole hertz: share the rounding between both ends
		f0 += (f1 - f0 - step*int64(n-1)) / 2
		f0 = max(f0, int64(v2MinHz))
	}
	pts, start := n, f0
	if d.v2.hack {
		pts++
		start = max(int64(v2MinHz), f0-step)
	}
	sw := [3]uint64{uint64(start), uint64(step), uint64(pts)}
	fresh := sw != d.v2.sweep
	if fresh {
		var b bytes.Buffer
		b.Write([]byte{v2Write8, 0x00})
		binary.Write(&b, binary.LittleEndian, uint64(start))
		b.Write([]byte{v2Write8, 0x10})
		binary.Write(&b, binary.LittleEndian, uint64(step))
		b.Write([]byte{v2Write2, 0x20})
		binary.Write(&b, binary.LittleEndian, uint16(pts))
		b.Write([]byte{v2Write2, 0x22, 1, 0})
		if err = d.v2Send(b.Bytes()...); err != nil {
			return
		}
		d.v2.sweep = sw
		time.Sleep(20 * time.Millisecond)
	}
	if err = d.v2Send(v2Write, 0x30, 0); err != nil { // empty the FIFO: only new values from here
		return
	}
	d.buf = d.buf[:0]

	vals := make([][2]complex128, pts)
	got := make([]bool, pts)
	have := 0
	// After a new sweep is set, the pass under way may have started with the old one
	// (and the device measures its own corrections on that pass): wait for its last point.
	skipping := fresh
	for read := 0; have < pts; {
		if read > 4*pts+1024 {
			return nil, nil, errors.New("the NanoVNA V2 sent the wrong points")
		}
		want := pts - have
		if skipping {
			want = pts
		}
		want = min(want, 255)
		if err = d.v2Send(v2ReadFIFO, 0x30, byte(want)); err != nil {
			return
		}
		var b []byte
		if b, err = d.v2Get(want*32, 10*time.Second); err != nil {
			return
		}
		read += want
		for k := 0; k < want; k++ {
			r := b[k*32 : k*32+32]
			if r[31] != 0 && r[31] != v2Checksum(r) {
				return nil, nil, errors.New("reply from the NanoVNA was garbled")
			}
			i32 := func(o int) float64 { return float64(int32(binary.LittleEndian.Uint32(r[o:]))) }
			idx := int(binary.LittleEndian.Uint16(r[24:]))
			if idx >= pts {
				continue
			}
			if skipping {
				if idx == pts-1 {
					skipping = false
				}
				continue
			}
			fwd := complex(i32(0), i32(4))
			vals[idx] = [2]complex128{complex(i32(8), i32(12)) / fwd, complex(i32(16), i32(20)) / fwd}
			if !got[idx] {
				got[idx] = true
				have++
			}
		}
	}
	if d.v2.hack {
		vals = vals[1:]
	}
	s11 = make([]complex128, n)
	if want21 {
		s21 = make([]complex128, n)
	}
	for i := range s11 {
		s11[i] = vals[i][0]
		if want21 {
			s21[i] = vals[i][1]
		}
	}
	return
}
