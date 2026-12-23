package main

// Reading Touchstone files (.s1p, .s2p), so a saved sweep can be looked at on
// the same screens as a live one. Version 1 and the plain parts of version 2.

import (
	"errors"
	"fmt"
	"math"
	"math/cmplx"
	"net/http"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type tsFile struct {
	Name     string
	Note     string // the file's first comment line, if any
	F        []float64
	S11, S21 []complex128 // S21 is nil for a one-port file
}

func (t *tsFile) lo() float64 { return t.F[0] }
func (t *tsFile) hi() float64 { return t.F[len(t.F)-1] }

// parseTouchstone reads a one- or two-port file. name is used for the port count
// when the file doesn't give it (.s1p, .s2p).
func parseTouchstone(name, text string) (*tsFile, error) {
	ports := 0
	ext := strings.ToLower(filepath.Ext(name))
	if len(ext) == 4 && ext[1] == 's' && ext[3] == 'p' {
		ports = int(ext[2] - '0')
	}
	unit, format, param, ref := 1e9, "MA", "S", 50.0 // the standard's defaults
	order21 := true                                  // 2-port data comes as S11 S21 S12 S22
	var nums []float64
	note, sawOption, inData := "", false, true
	for n, line := range strings.Split(strings.ReplaceAll(text, "\r", "\n"), "\n") {
		if i := strings.IndexByte(line, '!'); i >= 0 {
			if c := strings.TrimSpace(line[i+1:]); note == "" && c != "" && !strings.HasPrefix(c, appName+" ") {
				note = c
			}
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if line[0] == '[' { // version 2 keywords
			k, v, _ := strings.Cut(line[1:], "]")
			k, v = strings.ToLower(strings.TrimSpace(k)), strings.ToLower(strings.TrimSpace(v))
			switch k {
			case "number of ports":
				ports, _ = strconv.Atoi(v)
			case "two-port data order":
				order21 = v != "12_21"
			case "network data":
				inData = true
			case "noise data", "end":
				inData = false
			case "number of frequencies", "version", "reference", "matrix format", "mixed-mode order", "begin information", "end information":
			}
			continue
		}
		if line[0] == '#' {
			if sawOption {
				continue // only the first counts
			}
			sawOption = true
			f := strings.Fields(strings.ToUpper(line[1:]))
			for i := 0; i < len(f); i++ {
				switch f[i] {
				case "HZ":
					unit = 1
				case "KHZ":
					unit = 1e3
				case "MHZ":
					unit = 1e6
				case "GHZ":
					unit = 1e9
				case "S", "Y", "Z", "H", "G":
					param = f[i]
				case "RI", "MA", "DB":
					format = f[i]
				case "R":
					if i+1 < len(f) {
						v, err := strconv.ParseFloat(f[i+1], 64)
						if err != nil || v <= 0 {
							return nil, fmt.Errorf("line %d: the reference impedance can't be read", n+1)
						}
						ref = v
						i++
					}
				}
			}
			continue
		}
		if !inData {
			continue
		}
		for _, w := range strings.Fields(line) {
			v, err := strconv.ParseFloat(w, 64)
			if err != nil {
				return nil, fmt.Errorf("line %d: %q isn't a number", n+1, w)
			}
			nums = append(nums, v)
		}
	}
	if param != "S" {
		return nil, fmt.Errorf("this file holds %s-parameters. DipDesk opens S-parameter files", param)
	}
	if ports == 0 {
		return nil, errors.New("can't tell how many ports this file has. Name it .s1p or .s2p")
	}
	if ports > 2 {
		return nil, fmt.Errorf("this is a %d-port file. DipDesk opens 1-port (.s1p) and 2-port (.s2p) files", ports)
	}
	per := 1 + 2*ports*ports
	if len(nums) < 2*per || len(nums)%per != 0 {
		return nil, errors.New("this file has too few readings, or a broken line")
	}
	pair := func(a, b float64) complex128 {
		switch format {
		case "RI":
			return complex(a, b)
		case "DB":
			return cmplx.Rect(math.Pow(10, a/20), b*math.Pi/180)
		}
		return cmplx.Rect(a, b*math.Pi/180)
	}
	type pt struct {
		f                  float64
		s11, s21, s12, s22 complex128
	}
	var pts []pt
	for i := 0; i < len(nums); i += per {
		p := pt{f: nums[i] * unit, s11: pair(nums[i+1], nums[i+2])}
		if ports == 2 {
			a, b, d := pair(nums[i+3], nums[i+4]), pair(nums[i+5], nums[i+6]), pair(nums[i+7], nums[i+8])
			p.s21, p.s12, p.s22 = a, b, d
			if !order21 {
				p.s21, p.s12 = b, a
			}
		}
		if math.IsNaN(p.f) || p.f < 0 {
			return nil, errors.New("this file has a frequency that can't be right")
		}
		pts = append(pts, p)
	}
	sort.SliceStable(pts, func(i, j int) bool { return pts[i].f < pts[j].f })
	t := &tsFile{Name: filepath.Base(name), Note: note}
	for _, p := range pts {
		if len(t.F) > 0 && p.f <= t.F[len(t.F)-1] {
			continue // the same frequency twice: keep the first
		}
		if ref != 50 { // DipDesk works in 50 ohms
			p.s11, p.s21, p.s12, p.s22 = renorm(ports, ref, p.s11, p.s21, p.s12, p.s22)
		}
		t.F = append(t.F, p.f)
		t.S11 = append(t.S11, p.s11)
		if ports == 2 {
			t.S21 = append(t.S21, p.s21)
		}
	}
	if len(t.F) < 2 {
		return nil, errors.New("this file has fewer than two frequencies")
	}
	return t, nil
}

// renorm turns S-parameters measured against r ohms into ones against 50 ohms.
func renorm(ports int, r float64, s11, s21, s12, s22 complex128) (complex128, complex128, complex128, complex128) {
	k := complex((r-50)/(r+50), 0) // the reflection of r ohms in a 50 ohm system
	if ports == 1 {
		return (s11 + k) / (1 + k*s11), 0, 0, 0
	}
	// S' = (S - k I)... done through Z: Z = r (I+S)(I-S)^-1, S' = (Z - 50)(Z + 50)^-1
	inv := func(a, b, c, d complex128) (complex128, complex128, complex128, complex128) {
		det := a*d - b*c
		return d / det, -b / det, -c / det, a / det
	}
	mul := func(a1, b1, c1, d1, a2, b2, c2, d2 complex128) (complex128, complex128, complex128, complex128) {
		return a1*a2 + b1*c2, a1*b2 + b1*d2, c1*a2 + d1*c2, c1*b2 + d1*d2
	}
	R := complex(r, 0)
	ia, ib, ic, id := inv(1-s11, -s12, -s21, 1-s22)
	za, zb, zc, zd := mul(1+s11, s12, s21, 1+s22, ia, ib, ic, id)
	za, zb, zc, zd = za*R, zb*R, zc*R, zd*R
	pa, pb, pc, pd := inv(za+50, zb, zc, zd+50)
	a, b, c, d := mul(za-50, zb, zc, zd-50, pa, pb, pc, pd)
	return a, c, b, d // S11, S21, S12, S22
}

// sample gives the file's readings at n evenly spaced frequencies from f0 to f1,
// in a straight line between the file's own points.
func (t *tsFile) sample(f0, f1 float64, n int) (s11, s21 []complex128) {
	s11 = make([]complex128, n)
	if t.S21 != nil {
		s21 = make([]complex128, n)
	}
	j := 0
	for i := 0; i < n; i++ {
		f := freqAt(f0, f1, n, i)
		for j < len(t.F)-2 && t.F[j+1] < f {
			j++
		}
		u := (f - t.F[j]) / (t.F[j+1] - t.F[j])
		u = math.Max(0, math.Min(1, u))
		w := complex(u, 0)
		s11[i] = t.S11[j] + (t.S11[j+1]-t.S11[j])*w
		if s21 != nil {
			s21[i] = t.S21[j] + (t.S21[j+1]-t.S21[j])*w
		}
	}
	return
}

// sweep stands in for the NanoVNA: the file's readings over f0..f1, which must overlap it.
func (t *tsFile) sweep(f0, f1 float64, n int, w21 bool) (s11, s21 []complex128, u usedCal, err error) {
	lo, hi := max(f0, t.lo()), min(f1, t.hi())
	if !(hi >= lo) || f1 < t.lo() || f0 > t.hi() {
		return nil, nil, u, userError(fmt.Sprintf("The file covers %s to %s MHz, and this range is outside it.", mhz(t.lo()), mhz(t.hi())))
	}
	if w21 && t.S21 == nil {
		return nil, nil, u, userError("This file has no PORT 2 readings (S21). Open a .s2p file for this screen.")
	}
	n = min(max(n, 11), 6401)
	s11, s21 = t.sample(f0, f1, n)
	if !w21 {
		s21 = nil
	}
	return s11, s21, usedCal{"ok", "file " + t.Name, t.S21 != nil}, nil
}

func mhz(f float64) string { return strconv.FormatFloat(f/1e6, 'f', -1, 64) }

func (a *App) apiFile(r *http.Request) (any, error) {
	q, err := body[struct{ Do, Name, Text string }](r)
	if err != nil {
		return nil, err
	}
	switch q.Do {
	case "open":
		t, err := parseTouchstone(q.Name, q.Text)
		if err != nil {
			return nil, userError("Can't open " + filepath.Base(q.Name) + ": " + err.Error() + ".")
		}
		a.disconnect()
		a.mu.Lock()
		a.file = t
		a.mu.Unlock()
		return map[string]any{"f0": t.lo(), "f1": t.hi(), "points": len(t.F), "s21": t.S21 != nil}, nil
	case "close":
		a.disconnect()
		return nil, nil
	case "ref": // behind live readings: the NanoVNA stays connected
		t, err := parseTouchstone(q.Name, q.Text)
		if err != nil {
			return nil, userError("Can't open " + filepath.Base(q.Name) + ": " + err.Error() + ".")
		}
		a.mu.Lock()
		a.ref = t
		a.mu.Unlock()
		return map[string]any{"f0": t.lo(), "f1": t.hi()}, nil
	case "unref":
		a.mu.Lock()
		a.ref = nil
		a.mu.Unlock()
		return nil, nil
	}
	return nil, userError("bad request")
}

// part is the reference's share of a sweep over f0..f1 of n points, at the same
// spacing, or nil when it has none of it.
func (t *tsFile) part(f0, f1 float64, n int) map[string]any {
	if t == nil || n < 2 || f1 <= f0 {
		return nil
	}
	lo, hi := max(f0, t.lo()), min(f1, t.hi())
	if hi <= lo {
		return nil
	}
	m := max(2, int(math.Round(float64(n-1)*(hi-lo)/(f1-f0)))+1)
	s11, s21 := t.sample(lo, hi, m)
	r := map[string]any{"f0": lo, "f1": hi, "s11": round6(s11), "name": t.Name}
	if s21 != nil {
		r["s21"] = round6(s21)
	}
	return r
}
