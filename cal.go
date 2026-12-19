package main

// Calibration on the PC. The app asks the H4 for raw readings and corrects them
// here, so nothing is written to the H4 and there is no limit on saved ranges.
// Error terms, the wrong-part check and the spike repair follow NanoVNA-D and
// DipStick (GPL v3 or later).

import (
	"math"
	"math/cmplx"
	"sort"
)

type Calibration struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	Lo      float64      `json:"lo"`
	Hi      float64      `json:"hi"`
	Points  int          `json:"points"`
	Created string       `json:"created"`
	HasThru bool         `json:"hasThru"`
	Ed      [][2]float64 `json:"ed"`
	Es      [][2]float64 `json:"es"`
	Er      [][2]float64 `json:"er"`
	Ex      [][2]float64 `json:"ex,omitempty"`
	Et      [][2]float64 `json:"et,omitempty"`
}

type terms struct{ ed, es, er, ex, et complex128 }

func pack(v []complex128) [][2]float64 {
	o := make([][2]float64, len(v))
	for i, c := range v {
		o[i] = [2]float64{real(c), imag(c)}
	}
	return o
}

func bad(c complex128) bool { return cmplx.IsNaN(c) || cmplx.IsInf(c) }

// computeCal turns raw OPEN, SHORT, LOAD (and optional THRU) readings into error
// terms. loadS21 is port 2's leakage, read during the LOAD step.
func computeCal(open, short, load, loadS21, thruS11, thruS21 []complex128) *Calibration {
	n := len(open)
	ed, es, er := make([]complex128, n), make([]complex128, n), make([]complex128, n)
	for i := range open {
		ed[i] = load[i]
		o, s := open[i]-ed[i], short[i]-ed[i]
		es[i] = (o + s) / (o - s)
		er[i] = -2 * o * s / (o - s)
		if bad(es[i]) || bad(er[i]) {
			es[i], er[i] = 0, 1
		}
	}
	repairSpikes(ed)
	repairSpikes(es)
	repairSpikes(er)
	c := &Calibration{Points: n, Ed: pack(ed), Es: pack(es), Er: pack(er)}
	if thruS21 != nil {
		ex, et := make([]complex128, n), make([]complex128, n)
		for i := range ex {
			ex[i] = loadS21[i]
			// The S11 read with the THRU on is port 2's own match, as port 1 sees it
			el := correctS11(thruS11[i], terms{ed: ed[i], es: es[i], er: er[i]})
			et[i] = (thruS21[i] - ex[i]) * (1 - es[i]*el)
			if bad(et[i]) || cmplx.Abs(et[i]) < 1e-9 {
				et[i] = 1
			}
		}
		c.HasThru, c.Ex, c.Et = true, pack(ex), pack(et)
	}
	return c
}

func correctS11(m complex128, t terms) complex128 {
	d := m - t.ed
	g := d / (t.er + t.es*d)
	if bad(g) {
		return 1
	}
	return g
}

func correctS21(m, s11 complex128, t terms) complex128 {
	g := (m - t.ex) / t.et * (1 - t.es*s11)
	if bad(g) {
		return 0
	}
	return g
}

// The generator changes mode at these frequencies (the tables for all three
// oscillator chips in the firmware's si5351.c). Readings step there, so the
// terms must not be blended across one.
var modeEdges = []float64{100e6, 120e6, 130e6, 180e6, 300000100, 400e6, 460e6, 588e6, 600e6, 900000300, 1200e6, 1500000500}

func (c *Calibration) at(f float64) terms {
	n := len(c.Ed)
	step := (c.Hi - c.Lo) / float64(n-1)
	x := (f - c.Lo) / step
	i := int(math.Floor(x))
	k := x - float64(i)
	switch {
	case x <= 0:
		i, k = 0, 0
	case i >= n-1:
		i, k = n-2, 1
	default:
		a, b := c.Lo+step*float64(i), c.Lo+step*float64(i+1)
		for _, e := range modeEdges {
			if e > a && e < b { // extend the side f is on instead
				if f <= e && i > 0 {
					i--
					k++
				} else if f > e && i < n-2 {
					i++
					k--
				}
				break
			}
		}
	}
	lerp := func(v [][2]float64) complex128 {
		return complex(v[i][0]+k*(v[i+1][0]-v[i][0]), v[i][1]+k*(v[i+1][1]-v[i][1]))
	}
	t := terms{ed: lerp(c.Ed), es: lerp(c.Es), er: lerp(c.Er), et: 1}
	if c.HasThru {
		t.ex, t.et = lerp(c.Ex), lerp(c.Et)
	}
	return t
}

func (c *Calibration) apply(f0, f1 float64, s11, s21 []complex128) {
	n := len(s11)
	if n == 0 {
		n = len(s21)
	}
	for i := 0; i < n; i++ {
		t := c.at(freqAt(f0, f1, n, i))
		var g complex128
		if len(s11) > 0 {
			g = correctS11(s11[i], t)
			s11[i] = g
		}
		if len(s21) > 0 && c.HasThru {
			s21[i] = correctS21(s21[i], g, t)
		}
	}
}

func median(v []float64) float64 {
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	return s[len(s)/2]
}

// repairSpikes replaces single odd points (where the generator switches mode)
// by a line between their good neighbours.
func repairSpikes(x []complex128) int {
	n := len(x)
	isBad := make([]bool, n)
	for i := range x {
		var re, im []float64
		for j := max(0, i-3); j < min(n, i+4); j++ {
			re = append(re, real(x[j]))
			im = append(im, imag(x[j]))
		}
		dr, di := real(x[i])-median(re), imag(x[i])-median(im)
		isBad[i] = dr*dr+di*di > 0.01
	}
	fixed := 0
	for i := range x {
		if !isBad[i] {
			continue
		}
		a, b := i-1, i+1
		for a >= 0 && isBad[a] {
			a--
		}
		for b < n && isBad[b] {
			b++
		}
		switch {
		case a < 0 && b >= n:
		case a < 0:
			x[i] = x[b]
		case b >= n:
			x[i] = x[a]
		default:
			t := complex(float64(i-a)/float64(b-a), 0)
			x[i] = x[a]*(1-t) + x[b]*t
		}
		fixed++
	}
	return fixed
}

// What the part just measured looks like. 0 = looks right.
const (
	warnOpen     = 1 // reads like an OPEN
	warnShort    = 2 // reads like a SHORT
	warnLoad     = 3 // reads like a LOAD
	warnOpenBad  = 4 // the part at the OPEN step was probably wrong
	warnSameOS   = 5 // OPEN and SHORT read alike: unusable
	warnNoThru   = 6 // nothing reached port 2
	thruMinRatio = 5
)

// checkPart ports DipStick's dt_cal_check: judged from raw readings by shape,
// not size, so it holds on every band and on units with a weak signal.
func checkPart(step int, open, short, load []complex128) int {
	if step == 0 || len(open) == 0 {
		return 0
	}
	var vLoad, vOpen, vShort, vOpenLoad, esBad int
	sq := func(c complex128) float64 { return real(c)*real(c) + imag(c)*imag(c) }
	for i := range open {
		o, s := open[i], short[i]
		sum2, span2 := sq(o+s), sq(o-s)
		if step == 1 {
			if sum2 <= 0.81*span2 {
				continue
			}
			mo, ms := sq(o), sq(s)
			switch {
			case real(s)*real(o)+imag(s)*imag(o) > 0 && mo < 4*ms && ms < 4*mo:
				vOpen++
			case ms < mo:
				vLoad++
			default:
				vOpenLoad++
			}
			continue
		}
		l := load[i]
		dopen, dshort := sq(l-o), sq(l-s)
		if dopen < dshort {
			if dopen < 0.0625*span2 {
				if sum2 <= 0.16*span2 {
					vOpen++
				} else {
					vOpenLoad++
				}
			}
		} else if dshort < 0.0625*span2 {
			vShort++
		}
		op, sp := o-l, s-l
		if sq(op+sp) > sq(op-sp) {
			esBad++
		}
	}
	half := len(open) / 2
	if step == 2 && vOpen+vOpenLoad > half {
		if vOpenLoad > vOpen {
			return warnOpenBad
		}
		return warnOpen
	}
	switch {
	case vOpenLoad > half:
		return warnOpenBad
	case vLoad > half:
		return warnLoad
	case vOpen > half:
		return warnOpen
	case vShort > half:
		return warnShort
	case step == 2 && esBad > half:
		return warnSameOS
	}
	return 0
}

func checkThru(thru, leak []complex128) int {
	a, b := 0.0, 0.0
	for i := range thru {
		a += cmplx.Abs(thru[i])
		b += cmplx.Abs(leak[i])
	}
	if a < thruMinRatio*b || a/float64(len(thru)) < 1e-4 {
		return warnNoThru
	}
	return 0
}
