package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Notice ends every stress report.
const Notice = "Demonstration only. Not load rated. Not a medical device."

// Severity levels of a finding.
const (
	SevError   = "error"
	SevWarning = "warning"
)

// Finding is one check result with its rule ID.
type Finding struct {
	ID       string
	Severity string
	Message  string
}

func hasError(fs []Finding) bool {
	for _, f := range fs {
		if f.Severity == SevError {
			return true
		}
	}
	return false
}

// Screw is a set-screw size: nominal diameter and tap drill, in mm.
type Screw struct{ Nominal, TapDrill float64 }

var screws = map[string]Screw{"M4": {4.0, 3.3}, "M5": {5.0, 4.2}, "M6": {6.0, 5.0}}

// Keys lists the parameter names in their fixed order.
var Keys = []string{"n_splines", "minor_d", "major_d", "spline_width", "chamfer",
	"engage_len", "fit_clearance", "sleeve_wall", "set_screw"}

type valueRange struct {
	lo, hi float64
	text   string // as the original prints it
}

// major_d has no plain range: it is checked against minor_d.
var ranges = map[string]valueRange{
	"n_splines":     {4, 10, "4..10"},
	"minor_d":       {10, 60, "10..60"},
	"spline_width":  {2, 12, "2..12"},
	"chamfer":       {0, 1.0, "0..1.0"},
	"engage_len":    {8, 80, "8..80"},
	"fit_clearance": {0, 0.6, "0..0.6"},
	"sleeve_wall":   {3, 12, "3..12"},
}

const (
	sleeveExtra = 10 // sleeve length beyond the engaged length, mm
	stubExtra   = 5  // male stub length beyond the engaged length, mm
)

// Defaults is the reference parameter set (ISO 14 light series 6 x 23 x 26).
var Defaults = Params{
	{"n_splines", intVal(6)}, {"minor_d", intVal(23)}, {"major_d", intVal(26)},
	{"spline_width", intVal(6)}, {"chamfer", floatVal(0.3)}, {"engage_len", intVal(20)},
	{"fit_clearance", floatVal(0.2)}, {"sleeve_wall", intVal(6)}, {"set_screw", strVal("M5")},
}

// Preset is a named synthetic parameter set.
type Preset struct {
	Name   string
	Params Params
}

// Presets are in the fixed order of the original.
var Presets = []Preset{
	{"REF-6x23", Defaults},
	{"SHORT-6x23", Defaults.with("engage_len", intVal(10))},
	{"SIX-16", Defaults.with("minor_d", intVal(16)).with("major_d", intVal(20)).
		with("spline_width", intVal(4)).with("engage_len", intVal(16))},
	{"EIGHT-32", Defaults.with("n_splines", intVal(8)).with("minor_d", intVal(32)).
		with("major_d", intVal(36)).with("spline_width", intVal(6)).
		with("engage_len", intVal(24)).with("sleeve_wall", intVal(8))},
	{"FOUR-12", Defaults.with("n_splines", intVal(4)).with("minor_d", intVal(12)).
		with("major_d", intVal(15)).with("spline_width", intVal(3)).with("engage_len", intVal(12))},
}

func findPreset(name string) (Params, bool) {
	for _, p := range Presets {
		if p.Name == name {
			return p.Params, true
		}
	}
	return nil, false
}

func isKey(k string) bool {
	for _, x := range Keys {
		if x == k {
			return true
		}
	}
	return false
}

func screwChoices() string {
	names := make([]string, 0, len(screws))
	for n := range screws {
		names = append(names, "'"+n+"'")
	}
	sort.Strings(names)
	return "[" + strings.Join(names, ", ") + "]"
}

// Validate returns the findings for a parameter set, in the order of the original.
// Geometry rules (CPL010 and up) run only when the plain checks give no error.
func Validate(p Params) []Finding {
	var out []Finding
	add := func(id, sev, format string, a ...any) {
		out = append(out, Finding{id, sev, fmt.Sprintf(format, a...)})
	}
	for _, f := range p {
		if !isKey(f.Key) {
			add("CPL001", SevError, "unknown key '%s'", f.Key)
		}
	}
	for _, k := range Keys {
		if _, ok := p.Get(k); !ok {
			add("CPL002", SevError, "missing key '%s'", k)
		}
	}
	for _, k := range Keys {
		v, ok := p.Get(k)
		if !ok {
			continue
		}
		if k == "set_screw" {
			if _, known := screws[v.Lit]; v.Kind != KindString || !known {
				add("CPL005", SevError, "set_screw must be one of %s", screwChoices())
			}
			continue
		}
		if !v.IsNum() {
			add("CPL003", SevError, "'%s' is not a number", k)
			continue
		}
		if k == "major_d" {
			continue
		}
		r := ranges[k]
		if v.Num < r.lo || v.Num > r.hi {
			add("CPL004", SevError, "'%s' %s is outside %s", k, v, r.text)
		} else if k == "n_splines" && (v.Num != math.Trunc(v.Num) || int(v.Num)%2 != 0) {
			add("CPL004", SevError, "'n_splines' must be an even whole number")
		}
	}
	// The original reports a non-number major_d twice (CPL003 above and here).
	d, dOK := p.Get("minor_d")
	if big, ok := p.Get("major_d"); ok {
		if !big.IsNum() {
			add("CPL003", SevError, "'major_d' is not a number")
		} else if dOK && d.IsNum() && !(d.Num+1 <= big.Num && big.Num <= d.Num+12) {
			add("CPL004", SevError, "'major_d' %s is outside minor_d+1..minor_d+12", big)
		}
	}
	if hasError(out) {
		return out
	}

	n := math.Trunc(p.num("n_splines"))
	dia, major := p.num("minor_d"), p.num("major_d")
	g := Derive(p)
	if n*p.num("spline_width") >= math.Pi*dia {
		add("CPL010", SevError, "splines do not fit around the minor circle")
	}
	if g.HSt <= 0 {
		add("CPL011", SevError, "chamfers remove the bearing face")
	}
	if major-dia < 2 {
		add("CPL012", SevError, "spline is too shallow to print")
	}
	if p.num("engage_len") < 0.5*dia {
		add("CPL013", SevWarning, "short engagement, end loading likely")
	}
	wall := p.num("sleeve_wall")
	if wall < 0.25*dia {
		add("CPL014", SevWarning, "sleeve wall is thin compared with the minor diameter")
	}
	sv, _ := p.Get("set_screw")
	if wall < screws[sv.Lit].Nominal {
		add("CPL015", SevError, "too few threads for the set screw")
	}
	return out
}

// Geometry holds the derived dimensions of a valid parameter set, in mm.
type Geometry struct {
	DS, H, HSt                           float64
	FemaleMinor, FemaleMajor, FemaleSlot float64
	SleeveOD, SleeveLen, StubLen, HoleD  float64
}

// Rows gives the derived values with their report names, in report order.
func (g Geometry) Rows() []struct {
	Name  string
	Value float64
} {
	return []struct {
		Name  string
		Value float64
	}{
		{"d_s", g.DS}, {"h", g.H}, {"h_st", g.HSt},
		{"female_minor", g.FemaleMinor}, {"female_major", g.FemaleMajor}, {"female_slot", g.FemaleSlot},
		{"sleeve_od", g.SleeveOD}, {"sleeve_len", g.SleeveLen}, {"stub_len", g.StubLen}, {"hole_d", g.HoleD},
	}
}

// Derive computes the geometry. Explicit float64() conversions stop the compiler
// from fusing a multiply and an add, so the results match the original to the last bit.
func Derive(p Params) Geometry {
	d, big := p.num("minor_d"), p.num("major_d")
	s, c := p.num("chamfer"), p.num("fit_clearance")
	h := (big - d) / 2
	sv, _ := p.Get("set_screw")
	return Geometry{
		DS:          (big + d) / 2,
		H:           h,
		HSt:         h - float64(2*s),
		FemaleMinor: d + float64(2*c),
		FemaleMajor: big + float64(2*c),
		FemaleSlot:  p.num("spline_width") + float64(2*c),
		SleeveOD:    float64(big+float64(2*c)) + float64(2*p.num("sleeve_wall")),
		SleeveLen:   p.num("engage_len") + sleeveExtra,
		StubLen:     p.num("engage_len") + stubExtra,
		HoleD:       screws[sv.Lit].TapDrill,
	}
}

// Material holds example allowable stresses in MPa.
type Material struct {
	AllowBearing float64 `json:"allow_bearing_MPa"`
	AllowShear   float64 `json:"allow_shear_MPa"`
}

// Ratios compare the stresses with a material.
type Ratios struct{ Bearing, ToothShear, ShaftShear float64 }

// StressResult holds the calculator output.
type StressResult struct {
	TNm, DS, HSt, FtN, PMPa, TauTooth, TauShaft float64
	Ratios                                      *Ratios // nil without a material
}

// LoadCase holds the stress inputs: push force F (N), rim radius R (mm),
// peak factor P and load-sharing fraction K.
type LoadCase struct{ PushN, RimMM, Peak, K float64 }

// DefaultLoad gives the defaults of the original for R, P and K.
func DefaultLoad(push float64) LoadCase { return LoadCase{push, 265.0, 2.0, 0.5} }

// cube gives d^3 like Python d ** 3: exact for whole numbers, pow otherwise.
func cube(d float64) float64 {
	if d == math.Trunc(d) && math.Abs(d) < 1<<17 {
		return d * d * d
	}
	return math.Pow(d, 3)
}

// Stress runs the stated method. The caller checks CPL103 first.
func Stress(p Params, lc LoadCase, mat *Material) StressResult {
	g := Derive(p)
	t := lc.PushN * lc.RimMM * lc.Peak // N*mm
	ft := 2 * t / g.DS
	n, b, l := math.Trunc(p.num("n_splines")), p.num("spline_width"), p.num("engage_len")
	r := StressResult{
		TNm:      t / 1000,
		DS:       g.DS,
		HSt:      g.HSt,
		FtN:      ft,
		PMPa:     ft / (n * lc.K * g.HSt * l),
		TauTooth: ft / (n * lc.K * b * l),
		TauShaft: 16 * t / (math.Pi * cube(p.num("minor_d"))),
	}
	if mat != nil {
		r.Ratios = &Ratios{r.PMPa / mat.AllowBearing, r.TauTooth / mat.AllowShear, r.TauShaft / mat.AllowShear}
	}
	return r
}

// InputFindings checks the load case (CPL103, CPL102).
func InputFindings(lc LoadCase) []Finding {
	if lc.PushN <= 0 || lc.RimMM <= 0 || lc.Peak <= 0 || !(0 < lc.K && lc.K <= 1) {
		return []Finding{{"CPL103", SevError, "F, R and P must be above 0 and K must be in (0, 1]"}}
	}
	var out []Finding
	if lc.K > 0.75 {
		out = append(out, Finding{"CPL102", SevWarning, "K above 0.75 assumes very even load sharing"})
	}
	return out
}

// over reports whether any ratio is above 1.0 (CPL101).
func (q *Ratios) over() bool {
	return q != nil && (q.Bearing > 1.0 || q.ToothShear > 1.0 || q.ShaftShear > 1.0)
}
