package main

// Where each mode sits in each band, for the second shading on Antenna Check.
//
// Region 2: ARRL band plan (arrl.org/band-plan) and, for the edges between
// CW/data and phone, the FCC's US allocations (arrl.org/frequency-allocations).
// Region 1: IARU Region 1 HF (2020) and VHF/UHF band plans.
// Region 3: IARU Region 3 band plan R3-004, November 2024.
// Checked December 2026. These are guides to usage, not license privileges.
//
// kHz, in pairs: low, high. Order: CW, DIGITAL, SSB, AM, FM. Where a plan names
// only a calling frequency the list is empty and the app marks that spot.

type segRow struct {
	band string
	s    [5][]float64
}

var usWarcUp = []segRow{ // bands that only Region 2 plans cover, or that share one plan
	{"1.25m", [5][]float64{{222000, 222150}, {223520, 223640}, {222100, 222150}, nil, {222250, 223520, 223710, 224980}}},
	{"33cm", [5][]float64{{902075, 902125, 903000, 903400}, nil, {902075, 902125, 903000, 903400}, nil, {902125, 903000, 927000, 928000}}},
}

var modeSegs = [3][]segRow{
	{ // Region 1
		{"160m", [5][]float64{{1810, 1838}, {1838, 1843}, {1843, 2000}, nil, nil}},
		{"80m", [5][]float64{{3500, 3570}, {3570, 3600}, {3600, 3800}, nil, nil}},
		{"60m", [5][]float64{{5351.5, 5366}, {5351.5, 5366.5}, {5354, 5366}, nil, nil}},
		{"40m", [5][]float64{{7000, 7040}, {7040, 7060, 7074, 7077}, {7060, 7200}, nil, nil}}, // 7074: FT8
		{"30m", [5][]float64{{10100, 10130}, {10130, 10150}, nil, nil, nil}},
		{"20m", [5][]float64{{14000, 14070}, {14070, 14099, 14101, 14112}, {14112, 14350}, nil, nil}},
		{"17m", [5][]float64{{18068, 18095}, {18095, 18109, 18111, 18120}, {18120, 18168}, nil, nil}},
		{"15m", [5][]float64{{21000, 21070}, {21070, 21120}, {21151, 21450}, nil, nil}},
		{"12m", [5][]float64{{24890, 24915}, {24915, 24929, 24931, 24940}, {24940, 24990}, nil, nil}},
		{"10m", [5][]float64{{28000, 28070}, {28070, 28150}, {28320, 29000}, {29000, 29200}, {29520, 29700}}},
		{"6m", [5][]float64{{50000, 50100}, {50300, 50400}, {50100, 50300}, nil, {50700, 50900, 51200, 51600, 51800, 52000}}},
		{"2m", [5][]float64{{144025, 144100}, {144794, 144962.5}, {144150, 144400}, nil, {144975, 145793.5}}},
		{"70cm", [5][]float64{{432000, 432100}, nil, {432100, 432400}, nil, {433000, 433575}}},
	},
	{ // Region 2
		{"160m", [5][]float64{{1800, 1843}, {1800, 1810}, {1843, 2000}, nil, nil}},
		{"80m", [5][]float64{{3500, 3570}, {3570, 3600}, {3600, 4000}, nil, nil}},
		{"60m", [5][]float64{us60, us60, us60, nil, nil}},
		{"40m", [5][]float64{{7000, 7080}, {7080, 7125}, {7125, 7300}, nil, nil}},
		{"30m", [5][]float64{{10100, 10130}, {10130, 10150}, nil, nil, nil}},
		{"20m", [5][]float64{{14000, 14070}, {14070, 14099.5, 14100.5, 14112}, {14150, 14350}, nil, nil}},
		{"17m", [5][]float64{{18068, 18100}, {18100, 18110}, {18110, 18168}, nil, nil}},
		{"15m", [5][]float64{{21000, 21070}, {21070, 21110}, {21200, 21450}, nil, nil}},
		{"12m", [5][]float64{{24890, 24920}, {24920, 24930}, {24930, 24990}, nil, nil}},
		{"10m", [5][]float64{{28000, 28070, 28150, 28190}, {28070, 28150}, {28300, 29000}, {29000, 29200}, {29520, 29700}}},
		{"6m", [5][]float64{{50000, 50100}, {50600, 50800}, {50100, 50300}, nil, {51120, 54000}}},
		{"2m", [5][]float64{{144000, 144100}, {144900, 145100}, {144100, 144275}, nil, {144600, 144900, 145200, 145500, 146000, 148000}}},
		{"70cm", [5][]float64{{432000, 432100}, nil, {432100, 432300, 432400, 433000}, nil, {442000, 450000}}},
		{"23cm", [5][]float64{{1295800, 1296400}, nil, {1295800, 1296200}, nil, {1270000, 1276000, 1282000, 1288000, 1294000, 1295000}}},
	},
	{ // Region 3
		{"160m", [5][]float64{{1800, 1830}, {1830, 1840}, {1840, 2000}, nil, nil}},
		{"80m", [5][]float64{{3500, 3535}, {3535, 3600}, {3600, 3900}, nil, nil}},
		{"60m", [5][]float64{{5351.5, 5366}, {5351.5, 5366.5}, {5354, 5366}, nil, nil}},
		{"40m", [5][]float64{{7000, 7030}, {7030, 7060, 7074, 7077}, {7060, 7200}, nil, nil}},
		{"30m", [5][]float64{{10100, 10130}, {10130, 10150}, nil, nil, nil}},
		{"20m", [5][]float64{{14000, 14070}, {14070, 14099.5, 14100.5, 14112}, {14112, 14350}, nil, nil}},
		{"17m", [5][]float64{{18068, 18095}, {18095, 18109.5}, {18110.5, 18168}, nil, nil}},
		{"15m", [5][]float64{{21000, 21070}, {21070, 21125}, {21150.5, 21450}, nil, nil}},
		{"12m", [5][]float64{{24890, 24915}, {24915, 24929.5}, {24930.5, 24990}, nil, nil}},
		{"10m", [5][]float64{{28000, 28070}, {28070, 28150}, {28225, 29100}, {29100, 29300}, {29510, 29700}}},
		{"6m", [5][]float64{{50000, 50100}, {50100, 50500}, {50100, 50500}, nil, {50500, 54000}}},
		{"2m", [5][]float64{{144035, 145800}, {144035, 145800}, {144035, 145800}, nil, {144035, 145800, 146000, 148000}}},
		{"70cm", [5][]float64{{431900, 432240}, nil, {431900, 432240}, nil, {430000, 431900, 432240, 435000, 438000, 440000}}},
	},
}

// The 60 m channels are listed by their USB dial frequency, so each reaches 2.8 kHz up
var us60 = []float64{5330.5, 5333.3, 5346.5, 5349.3, 5351.5, 5366.5, 5371.5, 5374.3, 5403.5, 5406.3}

type Seg struct {
	Lo   float64 `json:"lo"`
	Hi   float64 `json:"hi"`
	Spot bool    `json:"spot,omitempty"` // only a calling frequency is named
}

// segsFor lists a mode's segments (1 = CW ... 5 = FM), cut to the band's edges.
func segsFor(region int, b BandInfo, mode int) []Seg {
	t := b.Modes[mode]
	if mode == 0 || t == 0 {
		return nil
	}
	if b.Group >= 2 { // not amateur plans: one service, one mode, the whole range
		if b.Name == "CB" && mode == 3 {
			return []Seg{{27365e3, b.Hi, false}} // channels 37 to 40, by custom
		}
		return []Seg{{b.Lo, b.Hi, false}}
	}
	var out []Seg
	for _, r := range append(append([]segRow{}, modeSegs[region-1]...), usWarcUp...) {
		if r.band != b.Name {
			continue
		}
		v := r.s[mode-1]
		for i := 0; i+1 < len(v); i += 2 {
			if lo, hi := max(v[i]*1e3, b.Lo), min(v[i+1]*1e3, b.Hi); hi > lo {
				out = append(out, Seg{lo, hi, false})
			}
		}
		break
	}
	if out == nil && mode == 4 { // an AM signal is about 6 kHz wide
		out = []Seg{{t - 3e3, t + 3e3, true}}
	}
	return out
}
