package main

import (
	"math"
	"math/cmplx"
	"strings"
	"testing"
)

func simV2Dev(t *testing.T, mod func(*Sim)) (*Sim, *Device) {
	t.Helper()
	s := newSimV2(false)
	if mod != nil {
		mod(s)
	}
	d, err := openDevice(s, "SIM")
	if err != nil {
		t.Fatal(err)
	}
	return s, d
}

func TestV2Connect(t *testing.T) {
	_, d := simV2Dev(t, nil)
	if !d.v2.on || d.Board != "NanoVNA V2_2" || d.Version != "1.3" || d.MaxPoints != 1023 || d.DevCal || d.v2.hack || d.battery != -1 {
		t.Fatalf("%+v", d)
	}
}

// What comes back must be exactly what the receiver measured, at the right
// frequencies, through sweeps that change and sweeps that repeat.
func TestV2Readings(t *testing.T) {
	for _, old := range []bool{false, true} {
		s, d := simV2Dev(t, func(s *Sim) {
			if old {
				s.v2.oldFirmware = true
				s.v2.regs[0xf3], s.v2.regs[0xf4] = 1, 1
			}
		})
		if d.v2.hack != old {
			t.Fatal("hack", old)
		}
		s.noise = 0
		for _, r := range []struct {
			lo, hi float64
			n      int
		}{{1.8e6, 2e6, 101}, {1.8e6, 2e6, 101}, {45e6, 475e6, 1023}, {1e6, 30e6, 2401}, {14.2e6, 14.2e6, 2}} {
			s.Attach("antenna")
			a, b := scan(t, d, r.lo, r.hi, r.n, true, true)
			worst := 0.0
			for i := range a {
				g, h := s.measure(math.Round(freqAt(r.lo, r.hi, r.n, i)), false)
				worst = math.Max(worst, math.Max(cmplx.Abs(a[i]-g), cmplx.Abs(b[i]-h)))
			}
			if worst > 2e-4 {
				t.Errorf("old=%v %.1f-%.1f MHz x%d: worst error %.2g", old, r.lo/1e6, r.hi/1e6, r.n, worst)
			}
		}
	}
}

func TestV2CalibrationAccuracy(t *testing.T) {
	for _, r := range []struct {
		lo, hi float64
		n      int
	}{{1.5e6, 31e6, 401}, {45e6, 475e6, 802}, {800e6, 1000e6, 401}} {
		s, d := simV2Dev(t, nil)
		c := calibrate(t, s, d, r.lo, r.hi, r.n)
		for _, part := range []string{"antenna", "cable-open", "lowpass", "thru", "load"} {
			s.Attach(part)
			a, b := scan(t, d, r.lo, r.hi, 1601, true, true)
			c.apply(r.lo, r.hi, a, b)
			w1, w2 := 0.0, 0.0
			for i := range a {
				g, h := partS(part, math.Round(freqAt(r.lo, r.hi, 1601, i)))
				w1 = math.Max(w1, cmplx.Abs(a[i]-g))
				w2 = math.Max(w2, cmplx.Abs(b[i]-h))
			}
			if w1 > 0.004 || w2 > 0.004 {
				t.Errorf("%s %.0f MHz: worst S11 error %.4f, S21 %.4f", part, r.lo/1e6, w1, w2)
			}
		}
	}
}

func TestV2Close(t *testing.T) {
	s, d := simV2Dev(t, nil)
	scan(t, d, 1e6, 2e6, 11, true, false)
	if !s.v2.usbMode {
		t.Fatal("not in USB mode")
	}
	d.Close()
	if s.v2.usbMode {
		t.Fatal("left in USB mode")
	}
}

func TestV2DFU(t *testing.T) {
	s := newSimV2(false)
	s.v2.regs[0xf3] = 0xff
	if _, err := openDevice(s, "SIM"); err == nil || !strings.Contains(err.Error(), "DFU") {
		t.Fatal(err)
	}
}

// Caught halfway through a command (another program quit mid-write): still found.
func TestV2HalfCommand(t *testing.T) {
	s := newSimV2(false)
	s.v2Input([]byte{0x23, 0x10, 1, 2}) // 6 bytes of an 8-byte write still to come
	d, err := openDevice(s, "SIM")
	if err != nil || !d.v2.on {
		t.Fatal(err)
	}
	scan(t, d, 1e6, 2e6, 11, true, false)
}
