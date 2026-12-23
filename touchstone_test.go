package main

import (
	"math"
	"math/cmplx"
	"strings"
	"testing"
)

// What DipDesk writes, it reads back the same.
func TestTouchstoneRoundTrip(t *testing.T) {
	s11 := []complex128{0.5 + 0.1i, -0.2 + 0.3i, 0.01 - 0.4i}
	s21 := []complex128{0.9, 0.5i, -0.1 + 0.02i}
	for _, two := range []bool{false, true} {
		var b []complex128
		name := "x.s1p"
		if two {
			b, name = s21, "x.s2p"
		}
		f, err := parseTouchstone(name, touchstone(1e6, 3e6, s11, b, "my dipole"))
		if err != nil {
			t.Fatal(err)
		}
		if len(f.F) != 3 || f.F[0] != 1e6 || f.F[2] != 3e6 || f.Note != "my dipole" || (f.S21 != nil) != two {
			t.Fatalf("%+v", f)
		}
		for i := range s11 {
			if cmplx.Abs(f.S11[i]-s11[i]) > 1e-7 || two && cmplx.Abs(f.S21[i]-s21[i]) > 1e-7 {
				t.Fatal(i, f.S11[i], s11[i])
			}
		}
	}
}

func TestTouchstoneFormats(t *testing.T) {
	g := cmplx.Rect(0.5, 30*math.Pi/180)
	for _, c := range []struct{ name, text string }{
		{"a.s1p", "! from somewhere\n# MHz S MA R 50\n1 0.5 30\n2 0.5 30\n"},
		{"a.s1p", "# khz s db r 50\n1000 -6.0206 30\n2000 -6.0206 30\n"},
		{"a.s1p", "#\n0.001 0.5 30\n0.002 0.5 30\n"}, // the defaults: GHz, MA
		{"a.ts", "[Version] 2.0\n# Hz S RI R 50\n[Number of Ports] 1\n[Number of Frequencies] 2\n[Network Data]\n1e6 0.4330127 0.25\n2e6 0.4330127 0.25\n[End]\n"},
	} {
		f, err := parseTouchstone(c.name, c.text)
		if err != nil {
			t.Fatal(c.text, err)
		}
		if f.F[0] != 1e6 || f.F[1] != 2e6 || cmplx.Abs(f.S11[0]-g) > 1e-4 {
			t.Fatalf("%q: %v %v", c.text, f.F, f.S11)
		}
	}
	// Two-port, with S21 and S12 apart, and the version 2 order switch
	f, _ := parseTouchstone("b.s2p", "# Hz S RI R 50\n1e6 0.1 0 0.9 0 0.2 0 0.3 0\n2e6 0.1 0 0.9 0 0.2 0 0.3 0\n")
	if real(f.S21[0]) != 0.9 {
		t.Fatal(f.S21)
	}
	f, _ = parseTouchstone("b.ts", "[Version] 2.0\n# Hz S RI R 50\n[Number of Ports] 2\n[Two-Port Data Order] 12_21\n[Network Data]\n1e6 0.1 0 0.9 0 0.2 0 0.3 0\n2e6 0.1 0 0.9 0 0.2 0 0.3 0\n")
	if real(f.S21[0]) != 0.2 {
		t.Fatal("12_21", f.S21)
	}
	// 75 ohms: a 75 ohm load reads 0 in the file and 0.2 in 50 ohms
	f, _ = parseTouchstone("c.s1p", "# Hz S RI R 75\n1e6 0 0\n2e6 0 0\n")
	if cmplx.Abs(f.S11[0]-0.2) > 1e-9 {
		t.Fatal(f.S11)
	}
	f, _ = parseTouchstone("c.s2p", "# Hz S RI R 75\n1e6 0 0 1 0 1 0 0 0\n2e6 0 0 1 0 1 0 0 0\n") // a 75 ohm thru
	if cmplx.Abs(f.S11[0]) > 1e-9 || cmplx.Abs(f.S21[0]-1) > 1e-9 {
		t.Fatal("75 ohm thru", f.S11[0], f.S21[0])
	}
	for _, c := range []struct{ name, text, want string }{
		{"z.s1p", "# Hz Z RI R 50\n1 50 0\n2 50 0\n", "Z-parameters"},
		{"z.s3p", "# Hz S RI R 50\n1 " + strings.Repeat("0 0 ", 9) + "\n", "3-port"},
		{"z.txt", "# Hz S RI R 50\n1 0 0\n2 0 0\n", "how many ports"},
		{"z.s1p", "# Hz S RI R 50\n1 0 0\n2 0 x\n", "isn't a number"},
		{"z.s1p", "# Hz S RI R 50\n1 0 0\n", "too few"},
	} {
		if _, err := parseTouchstone(c.name, c.text); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

func TestTouchstoneSample(t *testing.T) {
	f, _ := parseTouchstone("s.s1p", "# Hz S RI R 50\n1e6 0 0\n2e6 1 0\n4e6 1 1\n") // uneven steps
	a, _ := f.sample(1e6, 4e6, 7)
	want := []complex128{0, 0.5, 1, 1 + 0.25i, 1 + 0.5i, 1 + 0.75i, 1 + 1i}
	for i := range want {
		if cmplx.Abs(a[i]-want[i]) > 1e-12 {
			t.Fatal(i, a[i], want[i])
		}
	}
}

// Through the app: a file stands in for the NanoVNA, inside its range only.
func TestFileAsDevice(t *testing.T) {
	a := newApp(t.TempDir(), t.TempDir())
	f, _ := parseTouchstone("d.s2p", touchstone(7e6, 7.3e6, []complex128{0.2, 0.1, 0.3}, []complex128{0.5, 0.5, 0.5}, ""))
	a.file = f
	s11, s21, u, err := a.sweep(nil, 7e6, 7.3e6, 31, 1, true, 7e6, 7.3e6)
	if err != nil || len(s11) != 31 || len(s21) != 31 || u.Kind != "ok" || cmplx.Abs(s11[15]-0.1) > 1e-9 {
		t.Fatal(err, u, s11[15])
	}
	if _, _, _, err := a.sweep(nil, 14e6, 14.35e6, 31, 1, false, 14e6, 14.35e6); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Fatal(err)
	}
	if _, err := a.device(); err == nil || !strings.Contains(err.Error(), "Close the file") {
		t.Fatal(err)
	}
}

// A reference covers only its own part of a sweep, at the sweep's spacing.
func TestReferencePart(t *testing.T) {
	f, _ := parseTouchstone("r.s2p", "# MHz S RI R 50\n14 0 0 1 0 0 0 0 0\n14.35 0.5 0 0.5 0 0 0 0 0\n")
	r := f.part(13.825e6, 14.525e6, 401)
	if r == nil || r["f0"].(float64) != 14e6 || r["f1"].(float64) != 14.35e6 {
		t.Fatal(r)
	}
	if n := len(r["s11"].([][2]float64)); n != 201 || len(r["s21"].([][2]float64)) != n {
		t.Fatal(n)
	}
	if f.part(7e6, 7.3e6, 101) != nil {
		t.Fatal("a reference outside the sweep")
	}
}
