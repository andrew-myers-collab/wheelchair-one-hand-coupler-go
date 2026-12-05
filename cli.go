package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

//go:embed samples/materials.json
var materialsJSON []byte

const usage = `usage: coupler <command> [options]

Splined axle coupler concept: parameter checks, presets, stress calculator.

commands:
  check FILE        validate a parameter file
  presets           validate presets and write the parameter set file
  stress TARGET --push-n F [--rim-mm R] [--peak P] [--k K]
                    [--material NAME] [--format text|json]
                    stress calculator (TARGET is a preset name or a file)
  demo              run presets and the reference stress case
`

// errUsage marks a command-line error (exit 2).
var errUsage = errors.New("usage")

// App runs the commands. Dir is the folder for relative paths and the presets output.
type App struct {
	Out, Err io.Writer
	Dir      string
}

// Run runs one command line and returns the exit code:
// 0 OK (warnings allowed), 1 any CPL error, 2 usage, unknown preset or file error.
func (a App) Run(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(a.Err, usage)
		return 2
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "-h", "--help":
		fmt.Fprint(a.Out, usage)
		return 0
	case "check":
		return a.withArgs(rest, nil, 1, func(pos []string, _ map[string]string) int { return a.check(pos[0]) })
	case "presets":
		return a.withArgs(rest, nil, 0, func([]string, map[string]string) int { return a.presets() })
	case "stress":
		return a.withArgs(rest, stressOptions, 1, a.stress)
	case "demo":
		return a.withArgs(rest, nil, 0, func([]string, map[string]string) int { return a.demo() })
	}
	fmt.Fprintf(a.Err, "%serror: unknown command '%s'\n", usage, cmd)
	return 2
}

// withArgs parses the arguments of a command and calls fn, or reports a usage error.
func (a App) withArgs(args, options []string, npos int, fn func([]string, map[string]string) int) int {
	pos, opts, err := parseArgs(args, options)
	if err == nil && len(pos) != npos {
		err = fmt.Errorf("expected %d argument(s), got %d", npos, len(pos))
	}
	if errors.Is(err, errHelp) {
		fmt.Fprint(a.Out, usage)
		return 0
	}
	if err != nil {
		fmt.Fprintf(a.Err, "%serror: %v\n", usage, err)
		return 2
	}
	return fn(pos, opts)
}

var errHelp = errors.New("help")

// parseArgs splits positionals and --name value / --name=value options.
// A unique prefix of an option name is accepted, as argparse does.
func parseArgs(args, options []string) ([]string, map[string]string, error) {
	var pos []string
	opts := map[string]string{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "-h" || arg == "--help" {
			return nil, nil, errHelp
		}
		if !strings.HasPrefix(arg, "--") || len(arg) == 2 {
			if strings.HasPrefix(arg, "-") && len(arg) > 1 && !isNumber(arg) {
				return nil, nil, fmt.Errorf("unrecognized argument %s", arg)
			}
			pos = append(pos, arg)
			continue
		}
		name, val, hasVal := strings.Cut(arg[2:], "=")
		full, err := matchOption(name, options)
		if err != nil {
			return nil, nil, err
		}
		if !hasVal {
			if i+1 >= len(args) {
				return nil, nil, fmt.Errorf("argument --%s: expected one argument", full)
			}
			i++
			val = args[i]
		}
		opts[full] = val
	}
	return pos, opts, nil
}

func matchOption(name string, options []string) (string, error) {
	var hits []string
	for _, o := range options {
		if o == name {
			return o, nil
		}
		if strings.HasPrefix(o, name) {
			hits = append(hits, o)
		}
	}
	if len(hits) == 1 {
		return hits[0], nil
	}
	if len(hits) > 1 {
		return "", fmt.Errorf("ambiguous option --%s", name)
	}
	return "", fmt.Errorf("unrecognized argument --%s", name)
}

func isNumber(s string) bool {
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}

func (a App) path(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(a.Dir, p)
}

// readParams loads a parameter file. It reports a file error and returns false on failure.
func (a App) readParams(file string) (Params, bool) {
	data, err := os.ReadFile(a.path(file))
	if err == nil {
		var p Params
		if p, err = ParseParams(data); err == nil {
			return p, true
		}
	}
	if errors.Is(err, errNotObject) {
		fmt.Fprintln(a.Err, "error: file must hold a JSON object")
	} else {
		fmt.Fprintf(a.Err, "error: cannot read %s: %v\n", file, err)
	}
	return nil, false
}

func (a App) check(file string) int {
	p, ok := a.readParams(file)
	if !ok {
		return 2
	}
	fs := Validate(p)
	if hasError(fs) {
		for _, f := range fs {
			fmt.Fprintf(a.Out, "%s: %s\n", f.ID, f.Message)
		}
		return 1
	}
	fmt.Fprintln(a.Out, "OK")
	for _, row := range Derive(p).Rows() {
		fmt.Fprintf(a.Out, "  %s = %s\n", row.Name, pyG(row.Value))
	}
	for _, f := range fs {
		fmt.Fprintf(a.Out, "%s: %s\n", f.ID, f.Message)
	}
	return 0
}

const presetsFile = "presets/coupler_presets.json"

// presetFile renders the parameter set file: every value as a string, two-space indent.
func presetFile() string {
	var b strings.Builder
	b.WriteString("{\n  \"parameterSets\": {\n")
	for i, p := range Presets {
		fmt.Fprintf(&b, "    %s: {\n", jsonString(p.Name))
		for j, f := range p.Params {
			comma := ","
			if j == len(p.Params)-1 {
				comma = ""
			}
			fmt.Fprintf(&b, "      %s: %s%s\n", jsonString(f.Key), jsonString(f.Val.String()), comma)
		}
		if i == len(Presets)-1 {
			b.WriteString("    }\n")
		} else {
			b.WriteString("    },\n")
		}
	}
	b.WriteString("  },\n  \"fileFormatVersion\": \"1\"\n}\n")
	return b.String()
}

func (a App) presets() int {
	var warns []string
	for _, p := range Presets {
		for _, f := range Validate(p.Params) {
			if f.Severity == SevError {
				fmt.Fprintf(a.Out, "%s %s: %s\n", p.Name, f.ID, f.Message)
				return 1
			}
			warns = append(warns, p.Name+" "+f.ID)
		}
	}
	out := a.path(filepath.FromSlash(presetsFile))
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		fmt.Fprintf(a.Err, "error: %v\n", err)
		return 2
	}
	if err := os.WriteFile(out, []byte(presetFile()), 0o644); err != nil {
		fmt.Fprintf(a.Err, "error: %v\n", err)
		return 2
	}
	w := fmt.Sprintf("%d warning", len(warns))
	if len(warns) != 1 {
		w += "s"
	}
	if len(warns) > 0 {
		w += ": " + strings.Join(warns, ", ")
	}
	fmt.Fprintf(a.Out, "Wrote %s (%d synthetic presets, all valid; %s)\n", presetsFile, len(Presets), w)
	return 0
}

var stressOptions = []string{"push-n", "rim-mm", "peak", "k", "material", "format"}

// stressLabel strips the extension from a file name, as Python os.path.splitext does.
func stressLabel(file string) string {
	base := filepath.Base(file)
	if strings.Contains(strings.TrimLeft(base, "."), ".") {
		return strings.TrimSuffix(base, filepath.Ext(base))
	}
	return base
}

func (a App) stress(pos []string, opts map[string]string) int {
	lc := DefaultLoad(0)
	targets := []struct {
		name string
		dst  *float64
	}{{"push-n", &lc.PushN}, {"rim-mm", &lc.RimMM}, {"peak", &lc.Peak}, {"k", &lc.K}}
	for _, t := range targets {
		s, ok := opts[t.name]
		if !ok {
			if t.name == "push-n" {
				return a.usageError("the following arguments are required: --push-n")
			}
			continue
		}
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return a.usageError(fmt.Sprintf("argument --%s: invalid float value: '%s'", t.name, s))
		}
		*t.dst = v
	}
	format := "text"
	if f, ok := opts["format"]; ok {
		if f != "text" && f != "json" {
			return a.usageError(fmt.Sprintf("argument --format: invalid choice: '%s' (choose from 'text', 'json')", f))
		}
		format = f
	}

	key := pos[0]
	p, label := Params(nil), key
	if preset, ok := findPreset(key); ok {
		p = preset
	} else if st, err := os.Stat(a.path(key)); err == nil && st.Mode().IsRegular() {
		if p, ok = a.readParams(key); !ok {
			return 2
		}
		label = stressLabel(key)
	} else {
		fmt.Fprintf(a.Err, "error: '%s' is not a preset or a file\n", key)
		return 2
	}

	matName, hasMat := opts["material"]
	var mat *Material
	if matName != "" { // an empty name means no material, as in the original
		mats := map[string]Material{}
		if err := json.Unmarshal(materialsJSON, &mats); err != nil {
			fmt.Fprintf(a.Err, "error: cannot read materials file: %v\n", err)
			return 2
		}
		m, ok := mats[matName]
		if !ok {
			known := make([]string, 0, len(mats))
			for n := range mats {
				known = append(known, n)
			}
			sort.Strings(known)
			fmt.Fprintf(a.Err, "error: unknown material '%s' (known: %s)\n", matName, strings.Join(known, ", "))
			return 2
		}
		mat = &m
	}

	fs := append(Validate(p), InputFindings(lc)...)
	var res *StressResult
	if !hasError(fs) {
		r := Stress(p, lc, mat)
		res = &r
		if r.Ratios.over() {
			fs = append(fs, Finding{"CPL101", SevWarning, "calculated stress is above the entered allowable"})
		}
	}
	code := 0
	if hasError(fs) {
		code = 1
	}
	if format == "json" {
		fmt.Fprintln(a.Out, stressJSON(label, lc, matName, hasMat, res, fs))
		return code
	}
	if res != nil {
		fmt.Fprintf(a.Out, "%s: T %.1f N*m | p %.1f MPa | tau_tooth %.1f MPa | tau_shaft %.1f MPa\n",
			label, res.TNm, res.PMPa, res.TauTooth, res.TauShaft)
		if q := res.Ratios; q != nil {
			fmt.Fprintf(a.Out, "  ratios vs %s (example numbers): bearing %.2f, tooth shear %.2f, shaft shear %.2f\n",
				matName, q.Bearing, q.ToothShear, q.ShaftShear)
		}
	}
	for _, f := range fs {
		fmt.Fprintf(a.Out, "  %s %s: %s\n", f.ID, f.Severity, f.Message)
	}
	fmt.Fprintln(a.Out, Notice)
	return code
}

func (a App) usageError(msg string) int {
	fmt.Fprintf(a.Err, "%serror: %s\n", usage, msg)
	return 2
}

// stressJSON writes the report with the key order and number format of the original.
func stressJSON(label string, lc LoadCase, matName string, hasMat bool, r *StressResult, fs []Finding) string {
	var b strings.Builder
	mat := "null"
	if hasMat {
		mat = jsonString(matName)
	}
	fmt.Fprintf(&b, `{"preset": %s, "inputs": {"push_n": %s, "rim_mm": %s, "peak": %s, "k": %s, "material": %s}`,
		jsonString(label), jsonFloat(lc.PushN), jsonFloat(lc.RimMM), jsonFloat(lc.Peak), jsonFloat(lc.K), mat)
	if r != nil {
		nums := []struct {
			key string
			val float64
		}{{"T_Nm", r.TNm}, {"d_s", r.DS}, {"h_st", r.HSt}, {"F_t_N", r.FtN},
			{"p_MPa", r.PMPa}, {"tau_tooth_MPa", r.TauTooth}, {"tau_shaft_MPa", r.TauShaft}}
		for _, n := range nums {
			fmt.Fprintf(&b, `, "%s": %s`, n.key, jsonFloat(n.val))
		}
		if q := r.Ratios; q != nil {
			fmt.Fprintf(&b, `, "ratios": {"bearing": %s, "tooth_shear": %s, "shaft_shear": %s}`,
				jsonFloat(q.Bearing), jsonFloat(q.ToothShear), jsonFloat(q.ShaftShear))
		} else {
			b.WriteString(`, "ratios": null`)
		}
	}
	b.WriteString(`, "findings": [`)
	for i, f := range fs {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, `{"id": %s, "severity": %s, "message": %s}`,
			jsonString(f.ID), jsonString(f.Severity), jsonString(f.Message))
	}
	fmt.Fprintf(&b, `], "notice": %s}`, jsonString(Notice))
	return b.String()
}

// demo runs the two commands of the original CI demo on the synthetic presets.
func (a App) demo() int {
	if code := a.presets(); code != 0 {
		return code
	}
	return a.Run([]string{"stress", "REF-6x23", "--push-n", "100", "--material", "DEMO-PRINT-A"})
}
