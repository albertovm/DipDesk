package main

import (
	"encoding/json"
	"math"
	"math/cmplx"
	"net/http/httptest"
	"strings"
	"testing"
)

// The simulated choke without its leads: what Choke Check should report.
func chokeTrue(f float64) complex128 {
	w := 2 * math.Pi * f
	return 1 / (1/complex(9000, 0) + 1/complex(0, w*60e-6) + complex(0, w*2.6e-12))
}

func chokeApp(t *testing.T, ranges ...[2]float64) (*App, *Sim) {
	t.Helper()
	a := newApp(t.TempDir(), t.TempDir())
	s, d := simDev(t, nil)
	a.dev = d
	for i, r := range ranges {
		c := calibrate(t, s, d, r[0], r[1], 401)
		c.Name, c.HasThru = []string{"HF all bands", "VHF / UHF"}[i], true
		a.cals = append(a.cals, c)
	}
	return a, s
}

func chokeDo(t *testing.T, a *App, do string) map[string]any {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"do": do})
	v, err := a.apiChoke(httptest.NewRequest("POST", "/", strings.NewReader(string(b))))
	if err != nil {
		t.Fatal(err)
	}
	return v.(map[string]any)
}

func TestChokeCheck(t *testing.T) {
	a, s := chokeApp(t, [2]float64{1.5e6, 31e6}, [2]float64{45e6, 475e6})
	v := chokeDo(t, a, "open")
	rows := v["rows"].([]chokeRow)
	names := []string{}
	for _, r := range rows {
		names = append(names, r.Name)
	}
	if strings.Join(names, " ") != "160m 80m 60m 40m 30m 20m 17m 15m 12m 10m 6m 2m" {
		t.Fatal(names)
	}

	// Without reading the leads: HF is close, and 6m and 2m are marked as having the leads in them
	s.Attach("choke")
	rows = chokeDo(t, a, "measure")["rows"].([]chokeRow)
	for _, r := range rows {
		want := chokeDB(chokeTrue(r.F))
		if r.State != 1 {
			t.Fatalf("%s not measured", r.Name)
		}
		if r.Group == 0 { // the leads still shift HF a little
			near(t, r.Name+" dB, leads in", r.DB, want, 3.0)
			if r.Bad || r.Leads {
				t.Errorf("%s flagged: %+v", r.Name, r)
			}
		} else if !r.Leads {
			t.Errorf("%s does not say the leads are in it", r.Name)
		}
		t.Logf("%-4s leads in: %6.1f dB (true %6.1f), |Z| %5.0f", r.Name, r.DB, want, r.Z)
	}

	// Nothing between the ports is past what can be measured, and not called a fault
	s.Attach("none")
	for _, r := range chokeDo(t, a, "measure")["rows"].([]chokeRow) {
		if r.DB > -60 || r.Bad {
			t.Errorf("%s with nothing joined: %.1f dB, bad %v", r.Name, r.DB, r.Bad)
		}
	}
	// The ports joined: no loss
	s.Attach("thru")
	for _, r := range chokeDo(t, a, "measure")["rows"].([]chokeRow) {
		near(t, r.Name+" thru", r.DB, 0, 0.3)
	}

	// Reading the leads, the way the screen asks for it
	if chokeDo(t, a, "leads")["step"] != 1 {
		t.Fatal("not at step 1")
	}
	s.Attach("none") // not joined
	if v = chokeDo(t, a, "measure"); v["err"] != 1 || v["step"] != 1 {
		t.Fatalf("open leads taken as joined: %v %v", v["err"], v["step"])
	}
	s.Attach("choke") // the choke left between them
	if v = chokeDo(t, a, "measure"); v["err"] != 1 {
		t.Fatalf("a choke taken as joined leads: %v", v["err"])
	}
	s.Attach("leads-joined")
	if v = chokeDo(t, a, "measure"); v["err"] != 0 || v["step"] != 2 {
		t.Fatalf("joined leads: err %v step %v", v["err"], v["step"])
	}
	if v = chokeDo(t, a, "measure"); v["err"] != 2 || v["step"] != 2 { // still joined
		t.Fatalf("leads still joined: err %v step %v", v["err"], v["step"])
	}
	s.Attach("leads-apart")
	if v = chokeDo(t, a, "measure"); v["err"] != 0 || v["step"] != 0 || v["done"] != true {
		t.Fatalf("leads apart: err %v step %v done %v", v["err"], v["step"], v["done"])
	}
	for _, r := range v["rows"].([]chokeRow) {
		if r.State != 0 {
			t.Fatal("readings with the leads in them were kept")
		}
	}

	// Now every band, 6m and 2m included, matches the choke alone
	s.Attach("choke")
	rows = chokeDo(t, a, "measure")["rows"].([]chokeRow)
	for _, r := range rows {
		z := chokeTrue(r.F)
		near(t, r.Name+" dB", r.DB, chokeDB(z), 0.6)
		near(t, r.Name+" |Z| ratio", r.Z/cmplx.Abs(z), 1, 0.08)
		if r.Bad || r.Leads {
			t.Errorf("%s flagged: %+v", r.Name, r)
		}
		t.Logf("%-4s %6.1f dB (true %6.1f), |Z| %5.0f (true %5.0f)", r.Name, r.DB, chokeDB(z), r.Z, cmplx.Abs(z))
	}

	// The leads parted with no choke: nothing between them, past what can be measured
	s.Attach("leads-apart")
	for _, r := range chokeDo(t, a, "measure")["rows"].([]chokeRow) {
		if r.DB > -60 || r.Bad {
			t.Errorf("%s, leads apart: %.1f dB, bad %v", r.Name, r.DB, r.Bad)
		}
	}
	// The leads joined: no loss
	s.Attach("leads-joined")
	for _, r := range chokeDo(t, a, "measure")["rows"].([]chokeRow) {
		near(t, r.Name+" leads joined", r.DB, 0, 0.3)
	}

	// Opening it again forgets the leads
	if v = chokeDo(t, a, "open"); v["done"] != false || a.choke.jigOK[1] {
		t.Fatal("the leads were kept")
	}
}

func TestChokeNeedsThru(t *testing.T) {
	a, s := chokeApp(t, [2]float64{1.5e6, 31e6})
	a.cals[0].HasThru = false
	s.Attach("choke")
	v := chokeDo(t, a, "measure")
	g := v["groups"].([2]chokeGroup)
	if g[0].Cal != "" || g[0].Need != "HF all bands" || g[1].Need != "VHF / UHF" {
		t.Fatalf("%+v", g)
	}
	for _, r := range v["rows"].([]chokeRow) {
		if r.State != 0 {
			t.Fatalf("%s measured without a THRU step", r.Name)
		}
	}
}
