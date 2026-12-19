package main

import (
	"encoding/json"
	"math"
	"net/http/httptest"
	"strings"
	"testing"
)

// Every band in the Cable Check table must read the simulated cable's true loss.
func TestCableTable(t *testing.T) {
	a := newApp(t.TempDir(), t.TempDir())
	s, d := simDev(t, nil)
	a.dev = d
	for _, r := range [][2]float64{{1.5e6, 31e6}, {45e6, 475e6}, {800e6, 1000e6}, {1210e6, 1330e6}} {
		c := calibrate(t, s, d, r[0], r[1], 802)
		a.cals = append(a.cals, c)
	}
	s.Attach("cable75-open")
	v, err := a.apiCable(httptest.NewRequest("POST", "/", strings.NewReader("{}")))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(v)
	var out struct {
		Table []struct {
			Name    string
			F, Loss float64
			Rough   bool
		}
	}
	json.Unmarshal(b, &out)
	if len(out.Table) != 17 {
		t.Fatal(len(out.Table))
	}
	for _, r := range out.Table {
		t.Logf("%-9s %8.1f MHz %.2f dB", r.Name, r.F/1e6, r.Loss)
		if r.Loss < 0 || r.Rough {
			t.Errorf("%s: no calibrated reading", r.Name)
		}
	}
	s.Attach("cable-open") // 50 ohm, so the reading is the true loss
	v, _ = a.apiCable(httptest.NewRequest("POST", "/", strings.NewReader("{}")))
	b, _ = json.Marshal(v)
	out.Table = nil
	json.Unmarshal(b, &out)
	for _, r := range out.Table {
		if r.F < 500e6 {
			near(t, r.Name, r.Loss, 0.148*math.Sqrt(r.F/100e6)*15.24, 0.06)
		}
	}
}
