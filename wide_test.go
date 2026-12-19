package main

import (
	"encoding/json"
	"math/cmplx"
	"net/http/httptest"
	"strings"
	"testing"
)

// A sweep across two calibrations and the gap between them: in order, evenly
// spaced, and each covered stretch corrected with its own calibration.
func TestWideSweep(t *testing.T) {
	a := newApp(t.TempDir(), t.TempDir())
	s, d := simDev(t, nil)
	a.dev = d
	for i, r := range [][2]float64{{1.5e6, 31e6}, {45e6, 475e6}, {7e6, 7.3e6}} {
		c := calibrate(t, s, d, r[0], r[1], 802)
		c.Name = []string{"HF", "VHF", "40m"}[i]
		a.cals = append(a.cals, c)
	}
	s.Attach("antenna")
	for _, n := range []int{1601, 11} { // 11 gives stretches of one point
		b, _ := json.Marshal(map[string]any{"f0": 2e6, "f1": 500e6, "points": n})
		v, err := a.apiWide(httptest.NewRequest("POST", "/", strings.NewReader(string(b))))
		if err != nil {
			t.Fatal(err)
		}
		m := v.(map[string]any)
		g, segs := unpack(m["s11"].([][2]float64)), m["segs"].([]wideSeg)
		if len(g) != n {
			t.Fatalf("%d points, want %d", len(g), n)
		}
		next := 0
		for _, q := range segs {
			if q.From != next {
				t.Fatalf("stretches do not join: %+v", segs)
			}
			next = q.To + 1
			t.Logf("%d points: %d to %d %s", n, q.From, q.To, q.Cal.Name)
			for i := q.From; i <= q.To; i++ {
				w, _ := partS("antenna", freqAt(2e6, 500e6, n, i))
				if e := cmplx.Abs(g[i] - w); q.Cal.Kind == "ok" && e > 0.006 {
					t.Errorf("%d points: point %d off by %.4f", n, i, e)
				}
			}
		}
		if next != n {
			t.Fatal(next)
		}
	}
}
