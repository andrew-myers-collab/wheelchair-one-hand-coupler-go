package main

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func ids(fs []Finding) []string {
	out := []string{}
	for _, f := range fs {
		out = append(out, f.ID)
	}
	return out
}

func without(p Params, key string) Params {
	var out Params
	for _, f := range p {
		if f.Key != key {
			out = append(out, f)
		}
	}
	return out
}

func mustParse(t *testing.T, s string) Params {
	t.Helper()
	p, err := ParseParams([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestValidateRules(t *testing.T) {
	cases := []struct {
		name string
		p    Params
		want []string
	}{
		{"defaults clean", Defaults, []string{}},
		{"CPL001 unknown key", Defaults.with("extra", intVal(1)), []string{"CPL001"}},
		{"CPL002 missing key", without(Defaults, "chamfer"), []string{"CPL002"}},
		{"CPL003 string", Defaults.with("minor_d", strVal("abc")), []string{"CPL003"}},
		{"CPL003 bool", Defaults.with("chamfer", Value{Kind: KindOther, Lit: "true"}), []string{"CPL003"}},
		{"CPL003 major_d twice", Defaults.with("major_d", strVal("x")), []string{"CPL003", "CPL003"}},
		{"CPL004 range", Defaults.with("engage_len", intVal(200)), []string{"CPL004"}},
		{"CPL004 odd splines", Defaults.with("n_splines", intVal(5)), []string{"CPL004"}},
		{"CPL004 fractional splines", Defaults.with("n_splines", floatVal(6.5)), []string{"CPL004"}},
		{"CPL004 even float splines ok", Defaults.with("n_splines", floatVal(6.0)), []string{}},
		{"CPL004 major_d", Defaults.with("major_d", intVal(40)), []string{"CPL004"}},
		{"CPL005 choice", Defaults.with("set_screw", strVal("M8")), []string{"CPL005"}},
		{"CPL005 number", Defaults.with("set_screw", intVal(5)), []string{"CPL005"}},
		{"CPL013 short preset", Presets[1].Params, []string{"CPL013"}},
		{"CPL013 boundary does not fire", Defaults.with("engage_len", floatVal(11.5)), []string{}},
		{"CPL014 thin wall", Defaults.with("sleeve_wall", intVal(5)).with("set_screw", strVal("M4")), []string{"CPL014"}},
		{"CPL015 few threads", Defaults.with("sleeve_wall", floatVal(5.8)).with("set_screw", strVal("M6")), []string{"CPL015"}},
		{"CPL015 equal does not fire", Defaults.with("sleeve_wall", intVal(6)).with("set_screw", strVal("M6")), []string{}},
		{"errors stop geometry rules", Defaults.with("engage_len", intVal(10)).with("extra", intVal(1)), []string{"CPL001"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ids(Validate(c.p)); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestSampleFilesFireTheirRule(t *testing.T) {
	cases := []struct {
		file string
		want []string
	}{
		{"cpl010.json", []string{"CPL010"}},
		{"cpl011.json", []string{"CPL011"}},
		{"cpl012.json", []string{"CPL012"}},
		{"cpl014_warning.json", []string{"CPL014"}},
		{"cpl015.json", []string{"CPL015"}},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("samples", "invalid", c.file))
			if err != nil {
				t.Fatal(err)
			}
			p, err := ParseParams(data)
			if err != nil {
				t.Fatal(err)
			}
			if got := ids(Validate(p)); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestValidateMessages(t *testing.T) {
	cases := []struct {
		p    Params
		want string
	}{
		{Defaults.with("engage_len", intVal(200)), "'engage_len' 200 is outside 8..80"},
		{Defaults.with("chamfer", floatVal(1.5)), "'chamfer' 1.5 is outside 0..1.0"},
		{Defaults.with("sleeve_wall", floatVal(13)), "'sleeve_wall' 13.0 is outside 3..12"},
		{Defaults.with("major_d", intVal(40)), "'major_d' 40 is outside minor_d+1..minor_d+12"},
		{Defaults.with("set_screw", strVal("M8")), "set_screw must be one of ['M4', 'M5', 'M6']"},
		{Defaults.with("zz", intVal(1)), "unknown key 'zz'"},
		{without(Defaults, "sleeve_wall"), "missing key 'sleeve_wall'"},
	}
	for _, c := range cases {
		t.Run(c.want, func(t *testing.T) {
			fs := Validate(c.p)
			if len(fs) != 1 || fs[0].Message != c.want {
				t.Errorf("got %+v", fs)
			}
		})
	}
}

func TestUnknownKeysKeepFileOrder(t *testing.T) {
	p := mustParse(t, `{"zeta": 1, "n_splines": 6, "alpha": 2, "minor_d": 23, "major_d": 26,
		"spline_width": 6, "chamfer": 0.3, "engage_len": 20, "fit_clearance": 0.2,
		"sleeve_wall": 6, "set_screw": "M5"}`)
	fs := Validate(p)
	if len(fs) != 2 || fs[0].Message != "unknown key 'zeta'" || fs[1].Message != "unknown key 'alpha'" {
		t.Errorf("got %+v", fs)
	}
}

func TestParseParamsDuplicateKeyTakesLastValue(t *testing.T) {
	p := mustParse(t, `{"a": 1, "b": 2, "a": 3.5}`)
	if len(p) != 2 || p[0].Key != "a" || p[0].Val.Num != 3.5 || !p[0].Val.Float {
		t.Errorf("got %+v", p)
	}
}

func TestAllPresetsValid(t *testing.T) {
	if len(Presets) != 5 {
		t.Fatalf("want 5 presets, got %d", len(Presets))
	}
	for _, p := range Presets {
		if hasError(Validate(p.Params)) {
			t.Errorf("%s has an error", p.Name)
		}
	}
}

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func TestDerivedGeometry(t *testing.T) {
	g := Derive(Defaults)
	cases := []struct {
		name      string
		got, want float64
	}{
		{"d_s", g.DS, 24.5}, {"h", g.H, 1.5}, {"h_st", g.HSt, 0.9},
		{"sleeve_od", g.SleeveOD, 26 + 0.4 + 12}, {"sleeve_len", g.SleeveLen, 30},
		{"stub_len", g.StubLen, 25}, {"hole_d", g.HoleD, 4.2},
	}
	for _, c := range cases {
		if !near(c.got, c.want, 1e-9) {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	f := Derive(Defaults.with("fit_clearance", floatVal(0.3)))
	if !near(f.FemaleMinor, 23.6, 1e-9) || !near(f.FemaleMajor, 26.6, 1e-9) || !near(f.FemaleSlot, 6.6, 1e-9) {
		t.Errorf("female clearances: %+v", f)
	}
}

func TestStressReferenceCase(t *testing.T) {
	r := Stress(Defaults, DefaultLoad(100), nil)
	cases := []struct {
		name      string
		got, want float64
		tol       float64
	}{
		{"T_Nm", r.TNm, 53.0, 1e-12},
		{"p_MPa", r.PMPa, 80.12, 0.01},
		{"tau_tooth", r.TauTooth, 12.02, 0.01},
		{"tau_shaft", r.TauShaft, 16 * 53000 / (math.Pi * 23 * 23 * 23), 1e-9},
		{"F_t_N", r.FtN, 4326.53, 0.01},
		{"torque back from F_t", r.FtN * r.DS / 2, 53000, 1e-6},
	}
	for _, c := range cases {
		if !near(c.got, c.want, c.tol) {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	if r.Ratios != nil {
		t.Error("ratios must be nil without a material")
	}
}

func TestStressHalfKDoublesBearing(t *testing.T) {
	a := Stress(Defaults, LoadCase{100, 265, 2, 0.5}, nil).PMPa
	b := Stress(Defaults, LoadCase{100, 265, 2, 0.25}, nil).PMPa
	if !near(b/a, 2.0, 1e-12) {
		t.Errorf("ratio %v", b/a)
	}
}

func TestStressRatios(t *testing.T) {
	q := Stress(Defaults, DefaultLoad(100), &Material{20, 15}).Ratios
	if !near(q.Bearing, 4.006, 0.001) || !near(q.ToothShear, 0.801, 0.001) || !near(q.ShaftShear, 1.479, 0.001) {
		t.Errorf("got %+v", q)
	}
}

func TestCPL101(t *testing.T) {
	cases := []struct {
		args []string
		fire bool
	}{
		{[]string{"--push-n", "100", "--material", "DEMO-PRINT-A"}, true},
		{[]string{"--push-n", "10", "--material", "DEMO-METAL-B"}, false},
		{[]string{"--push-n", "100"}, false},
	}
	for _, c := range cases {
		out, _, code := runApp(".", append([]string{"stress", "REF-6x23"}, c.args...)...)
		if code != 0 || strings.Contains(out, "CPL101") != c.fire {
			t.Errorf("%v: exit %d, output %q", c.args, code, out)
		}
	}
}

func TestCPL102(t *testing.T) {
	cases := []struct {
		k    float64
		fire bool
	}{{0.9, true}, {0.75, false}, {0.5, false}}
	for _, c := range cases {
		fs := InputFindings(LoadCase{100, 265, 2, c.k})
		if got := len(fs) == 1 && fs[0].ID == "CPL102"; got != c.fire {
			t.Errorf("k %v: %+v", c.k, fs)
		}
	}
}

func TestCPL103(t *testing.T) {
	cases := [][]string{
		{"--push-n", "0"},
		{"--push-n", "5", "--k", "1.5"},
		{"--push-n", "5", "--rim-mm", "-1"},
		{"--push-n", "5", "--peak", "0"},
		{"--push-n", "5", "--k", "0"},
	}
	for _, extra := range cases {
		out, _, code := runApp(".", append([]string{"stress", "REF-6x23"}, extra...)...)
		if code != 1 || !strings.Contains(out, "CPL103") {
			t.Errorf("%v: exit %d, output %q", extra, code, out)
		}
	}
	if fs := InputFindings(LoadCase{5, 265, 2, 1}); hasError(fs) {
		t.Errorf("k = 1 must be accepted: %+v", fs)
	}
}

func TestPyRepr(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{53.0, "53.0"}, {0.9, "0.9"}, {100, "100.0"}, {-0.0, "0.0"},
		{4326.530612244898, "4326.530612244898"}, {1e16, "1e+16"}, {1.5e-5, "1.5e-05"},
		{0.0001, "0.0001"}, {123456789012345680, "1.2345678901234568e+17"},
		{1e15, "1000000000000000.0"}, {-2.5, "-2.5"}, {math.Inf(1), "inf"},
	}
	for _, c := range cases {
		if got := pyRepr(c.in); got != c.want {
			t.Errorf("pyRepr(%v) = %s, want %s", c.in, got, c.want)
		}
	}
	if got := pyRepr(math.Copysign(0, -1)); got != "-0.0" {
		t.Errorf("negative zero: %s", got)
	}
}

func TestJSONString(t *testing.T) {
	const bs = `\` // a backslash, kept apart so editors do not fold the escapes
	cases := []struct{ in, want string }{
		{"plain", `"plain"`}, {`a"b\c`, `"a\"b\\c"`}, {"tab\there", `"tab\there"`},
		{"<&>", `"<&>"`},
		{string(rune(0xe9)), `"` + bs + "u00e9" + `"`},
		{string(rune(0x1f600)), `"` + bs + "ud83d" + bs + "ude00" + `"`},
	}
	for _, c := range cases {
		if got := jsonString(c.in); got != c.want {
			t.Errorf("jsonString(%q) = %s, want %s", c.in, got, c.want)
		}
	}
}
