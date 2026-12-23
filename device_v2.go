package main

// NanoVNA V2 register/FIFO protocol (independent of the operating system).
// https://www.nanorfe.com/nanovna-v2-user-manual.html, Appendix II.
import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"time"
)

func (d *Device) v2Write(b []byte) error {
	n, err := d.port.Write(b)
	if err == nil && n != len(b) {
		err = io.ErrShortWrite
	}
	if err != nil {
		return d.fail(fmt.Errorf("lost the USB link: %w", err))
	}
	return nil
}

func (d *Device) v2Read(command []byte, n int, timeout time.Duration) ([]byte, error) {
	d.buf = d.buf[:0]
	if err := d.v2Write(command); err != nil {
		return nil, err
	}
	// Bound the whole transaction, not just silence, to reject endless bad data.
	deadline := time.Now().Add(timeout)
	for len(d.buf) < n {
		if time.Now().After(deadline) {
			return nil, errNoReply
		}
		if _, err := d.fill(); err != nil {
			return nil, err
		}
	}
	if len(d.buf) != n {
		return nil, errors.New("unexpected NanoVNA V2 reply length")
	}
	return d.buf, nil
}

func (d *Device) initV2() error {
	// Eight NOPs finish any incomplete command without changing device settings.
	if err := d.v2Write(make([]byte, 8)); err != nil {
		return err
	}
	id, err := d.v2Read([]byte{0x10, 0xf0, 0x10, 0xf1, 0x10, 0xf2, 0x10, 0xf3, 0x10, 0xf4}, 5, 2*time.Second)
	if err != nil {
		return err
	}
	if id[0] != 2 || id[1] != 1 {
		return fmt.Errorf("unsupported NanoVNA V2 protocol: device %d, protocol %d", id[0], id[1])
	}
	if id[3] == 0xff {
		return errors.New("NanoVNA V2 is in bootloader mode; restart it normally before connecting")
	}
	d.Board = fmt.Sprintf("NanoVNA V2 (hardware %d)", id[2])
	d.Version = fmt.Sprintf("%d.%d", id[3], id[4])
	d.v2MaxHz = 3e9
	if id[2] >= 4 {
		d.v2MaxHz = 4.4e9
	}
	// Conservative batch limit; the shared Scan method joins larger sweeps.
	d.MaxPoints = 401
	// The USB FIFO is raw: device screen calibrations are never included.
	d.DevCal = false
	return nil
}

func (d *Device) resyncV2() error {
	// Discard a pending reply before asking for identification again.
	until := time.Now().Add(3 * time.Second)
	for time.Now().Before(until) {
		d.buf = d.buf[:0]
		n, err := d.fill()
		if err != nil {
			return err
		}
		if n == 0 {
			break
		}
	}
	if err := d.v2Write(make([]byte, 8)); err != nil {
		return err
	}
	b, err := d.v2Read([]byte{0x0d}, 1, time.Second)
	if err != nil {
		return err
	}
	if b[0] != '2' {
		return errors.New("NanoVNA V2 did not acknowledge the connection")
	}
	return nil
}

func v2Register(address byte, value uint64, size int) []byte {
	op := map[int]byte{1: 0x20, 2: 0x21, 4: 0x22, 8: 0x23}[size]
	b := make([]byte, 2+size)
	b[0], b[1] = op, address
	for i := 0; i < size; i++ {
		b[2+i] = byte(value >> (8 * i))
	}
	return b
}

// V2 FIFO packet integrity checksum.
func v2Checksum(b []byte) byte {
	c := byte(0x46)
	for _, v := range b {
		c = (c ^ ((c << 1) | 1)) ^ v
	}
	return c
}
func decodeV2Point(b []byte, n int) (int, complex128, complex128, error) {
	if len(b) != 32 || v2Checksum(b[:31]) != b[31] {
		return 0, 0, 0, errors.New("NanoVNA V2 FIFO checksum mismatch")
	}
	i := int(binary.LittleEndian.Uint16(b[24:]))
	if i >= n {
		return 0, 0, 0, fmt.Errorf("NanoVNA V2 returned frequency index %d outside %d points", i, n)
	}
	pair := func(offset int) complex128 {
		return complex(float64(int32(binary.LittleEndian.Uint32(b[offset:]))), float64(int32(binary.LittleEndian.Uint32(b[offset+4:]))))
	}
	reference := pair(0)
	if reference == 0 {
		return 0, 0, 0, errors.New("NanoVNA V2 returned a zero reference channel")
	}
	a, b21 := pair(8)/reference, pair(16)/reference
	if bad(a) || bad(b21) {
		return 0, 0, 0, errors.New("NanoVNA V2 returned invalid measurement data")
	}
	return i, a, b21, nil
}

func (d *Device) scanV2(ctx context.Context, f0, f1 int64, n int, want21 bool) ([]complex128, []complex128, error) {
	if f0 < 50000 || f1 < f0 || float64(f1) > d.v2MaxHz {
		return nil, nil, fmt.Errorf("this NanoVNA V2 supports 50 kHz to %.1f GHz", d.v2MaxHz/1e9)
	}
	// The wire protocol represents the uniform frequency step as integer Hz.
	step := uint64(0)
	if n > 1 {
		step = uint64(math.Round(float64(f1-f0) / float64(n-1)))
	}
	for _, reg := range []struct {
		address byte
		value   uint64
		size    int
	}{
		{0x00, uint64(f0), 8}, {0x10, step, 8}, {0x20, uint64(n), 2}, {0x22, 1, 2}, {0x30, 0, 1},
	} {
		if err := d.v2Write(v2Register(reg.address, reg.value, reg.size)); err != nil {
			return nil, nil, err
		}
	}
	s11 := make([]complex128, n)
	var s21 []complex128
	if want21 {
		s21 = make([]complex128, n)
	}
	seen := make([]bool, n)
	count := 0
	started := false
	deadline := time.Now().Add(10*time.Second + time.Duration(n)*60*time.Millisecond)
	// Read bounded batches. Indices may start mid-sweep after a FIFO clear: wait
	// for zero before collecting, then require every index exactly once.
	for attempts := 0; count < n && attempts < 4*n+64; {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if time.Now().After(deadline) {
			return nil, nil, errNoReply
		}
		batch := min(16, n-count)
		data, err := d.v2Read([]byte{0x18, 0x30, byte(batch)}, batch*32, 5*time.Second)
		if err != nil {
			return nil, nil, err
		}
		for j := 0; j < batch; j++ {
			attempts++
			i, a, b, err := decodeV2Point(data[j*32:(j+1)*32], n)
			if err != nil {
				return nil, nil, err
			}
			if !started {
				if i != 0 {
					continue
				}
				started = true
			}
			if seen[i] {
				continue
			}
			seen[i] = true
			count++
			s11[i] = a
			if want21 {
				s21[i] = b
			}
		}
	}
	if count != n {
		return nil, nil, errors.New("NanoVNA V2 did not return a complete sweep")
	}
	return s11, s21, nil
}
