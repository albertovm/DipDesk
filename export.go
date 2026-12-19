package main

import (
	"fmt"
	"math"
	"math/cmplx"
	"strings"
)

func unpack(v [][2]float64) []complex128 {
	o := make([]complex128, len(v))
	for i, c := range v {
		o[i] = complex(c[0], c[1])
	}
	return o
}

// touchstone writes .s1p, or .s2p when there is S21. The H4 only measures from
// port 1, so S12 and S22 are written as zero and the file says so.
func touchstone(f0, f1 float64, s11, s21 []complex128, note string) string {
	var b strings.Builder
	n := len(s11)
	fmt.Fprintf(&b, "! %s %s\r\n", appName, appVersion)
	if note != "" {
		fmt.Fprintf(&b, "! %s\r\n", strings.NewReplacer("\r", " ", "\n", " ").Replace(note))
	}
	if s21 != nil {
		b.WriteString("! The NanoVNA measures S11 and S21 only: S12 and S22 are zero here, not measured\r\n")
	}
	b.WriteString("# HZ S RI R 50\r\n")
	for i := 0; i < n; i++ {
		f := math.Round(freqAt(f0, f1, n, i))
		fmt.Fprintf(&b, "%.0f %.8f %.8f", f, real(s11[i]), imag(s11[i]))
		if s21 != nil {
			fmt.Fprintf(&b, " %.8f %.8f 0 0 0 0", real(s21[i]), imag(s21[i]))
		}
		b.WriteString("\r\n")
	}
	return b.String()
}

func csvTable(f0, f1 float64, s11, s21 []complex128, z0 float64) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Frequency (Hz),S11 real,S11 imaginary,SWR (%.0f ohm),Return loss (dB),R (ohm),X (ohm),|Z| (ohm),Z phase (deg)", z0)
	if s21 != nil {
		b.WriteString(",S21 real,S21 imaginary,S21 gain (dB),S21 phase (deg)")
	}
	b.WriteString("\r\n")
	n := len(s11)
	for i, g := range s11 {
		r := rereference(g, z0)
		d := 1 - g
		if cmplx.Abs(d) < 1e-6 {
			d = 1e-6
		}
		z := 50 * (1 + g) / d
		fmt.Fprintf(&b, "%.0f,%.6f,%.6f,%.4f,%.3f,%.3f,%.3f,%.3f,%.2f", math.Round(freqAt(f0, f1, n, i)), real(g), imag(g),
			swrOf(r), -20*math.Log10(math.Max(cmplx.Abs(r), 1e-5)), real(z), imag(z), cmplx.Abs(z), cmplx.Phase(z)*180/math.Pi)
		if s21 != nil {
			v := s21[i]
			fmt.Fprintf(&b, ",%.6f,%.6f,%.3f,%.2f", real(v), imag(v), gainDB(v), cmplx.Phase(v)*180/math.Pi)
		}
		b.WriteString("\r\n")
	}
	return b.String()
}
