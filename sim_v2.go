package main

// A simulated NanoVNA V2 (SAA-2N), speaking its binary protocol: see device_v2.go.

import (
	"encoding/binary"
	"math"
	"time"
)

type simV2 struct {
	regs        [256]byte
	op, addr    byte
	end         byte
	phase       int
	pos         int  // where the continuous sweep is
	stale       int  // values from the old sweep still to come out after a change
	oldFirmware bool // 1.0.1: no checksum, and the first point's S21 is off
	usbMode     bool
}

func newSimV2(slow bool) *Sim {
	s := newSim(slow)
	s.v2 = &simV2{}
	v := s.v2
	v.regs[0xf0], v.regs[0xf1], v.regs[0xf2], v.regs[0xf3], v.regs[0xf4] = 2, 1, 2, 1, 3
	binary.LittleEndian.PutUint64(v.regs[0x00:], 200e6)
	binary.LittleEndian.PutUint64(v.regs[0x10:], 1e6)
	binary.LittleEndian.PutUint16(v.regs[0x20:], 101)
	return s
}

func (s *Sim) v2Input(p []byte) {
	v := s.v2
	for _, c := range p {
		switch v.phase {
		case 0:
			v.op = c
			if c == 0 {
				continue
			}
			if c == 0x0d {
				s.out.WriteByte('2')
				continue
			}
			v.phase = 1
		case 1:
			v.addr = c
			switch v.op {
			case 0x10, 0x11, 0x12, 0x13:
				n := map[byte]int{0x10: 1, 0x11: 2, 0x12: 4, 0x13: 8}[v.op]
				for i := 0; i < n; i++ {
					s.out.WriteByte(v.regs[c+byte(i)])
				}
				v.phase = 0
			case 0x21:
				v.end, v.phase = c+2, 2
			case 0x22:
				v.end, v.phase = c+4, 2
			case 0x23:
				v.end, v.phase = c+8, 2
			default:
				v.phase = 2
			}
		default:
			switch v.op {
			case 0x18:
				v.phase = 0
				s.v2FIFO(v.addr, int(c))
			case 0x20:
				v.regs[v.addr] = c
				v.phase = 0
				s.v2Wrote(v.addr)
			case 0x21, 0x22, 0x23:
				v.regs[v.addr] = c
				v.addr++
				if v.addr == v.end {
					v.phase = 0
					s.v2Wrote(v.end - map[byte]byte{0x21: 2, 0x22: 4, 0x23: 8}[v.op])
				}
			default:
				v.phase = 0
			}
		}
	}
}

func (s *Sim) v2Wrote(a byte) {
	v := s.v2
	switch a {
	case 0x00, 0x10, 0x20, 0x22:
		v.usbMode = true
		v.pos, v.stale = 0, 3 // a few values of the old sweep are already on their way
	case 0x26:
		if v.regs[0x26] == 2 {
			v.usbMode = false
		}
	case 0x30:
		v.stale = min(v.stale, 1)
	}
}

func (s *Sim) v2FIFO(a byte, n int) {
	v := s.v2
	if a != 0x30 {
		return
	}
	v.usbMode = true
	if n == 0 {
		n = int(binary.LittleEndian.Uint16(v.regs[0x20:]))
	}
	start := float64(binary.LittleEndian.Uint64(v.regs[0x00:]))
	step := float64(binary.LittleEndian.Uint64(v.regs[0x10:]))
	pts := max(1, int(binary.LittleEndian.Uint16(v.regs[0x20:])))
	if s.slow {
		s.mu.Unlock()
		time.Sleep(time.Duration(n) * 400 * time.Microsecond)
		s.mu.Lock()
	}
	for k := 0; k < n; k++ {
		var r [32]byte
		idx := v.pos
		var m11, m21 complex128
		if v.stale > 0 { // from the sweep before: a different frequency entirely
			v.stale--
			idx = (pts + 5 - v.stale) % pts
			m11, m21 = 0.9, 0.9
		} else {
			f := start + step*float64(idx)
			m11, m21 = s.measure(f, false)
			if v.oldFirmware && idx == 0 {
				m21 *= 3
			}
			v.pos = (v.pos + 1) % pts
		}
		fwd := complex(5e5, -2e5) // the forward wave, in the receiver's own units
		put := func(o int, z complex128) {
			binary.LittleEndian.PutUint32(r[o:], uint32(int32(math.Round(real(z)))))
			binary.LittleEndian.PutUint32(r[o+4:], uint32(int32(math.Round(imag(z)))))
		}
		put(0, fwd)
		put(8, m11*fwd)
		put(16, m21*fwd)
		binary.LittleEndian.PutUint16(r[24:], uint16(idx))
		if !v.oldFirmware {
			r[31] = v2Checksum(r[:])
		}
		s.out.Write(r[:])
	}
}
