package main

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type goldenCase struct {
	Name string   `json:"name"`
	Args []string `json:"args"`
	Exit int      `json:"exit"`
}

// readText reads a file in text mode: CRLF becomes LF.
func readText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

// runApp runs one command line in dir and returns stdout, stderr and the exit code.
func runApp(dir string, args ...string) (string, string, int) {
	var out, errw bytes.Buffer
	code := App{Out: &out, Err: &errw, Dir: dir}.Run(args)
	return out.String(), errw.String(), code
}

func loadCases(t *testing.T) []goldenCase {
	t.Helper()
	var idx struct {
		Cases []goldenCase `json:"cases"`
	}
	if err := json.Unmarshal([]byte(readText(t, filepath.Join("golden", "cases.json"))), &idx); err != nil {
		t.Fatal(err)
	}
	return idx.Cases
}

// TestGolden compares every command output with the output of the original.
func TestGolden(t *testing.T) {
	cases := loadCases(t)
	if len(cases) < 3 {
		t.Fatalf("want 3 or more golden cases, got %d", len(cases))
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			dir := "."
			if c.Args[0] == "presets" {
				dir = t.TempDir() // presets writes a file
			}
			out, _, code := runApp(dir, c.Args...)
			if code != c.Exit {
				t.Errorf("exit %d, want %d", code, c.Exit)
			}
			want := readText(t, filepath.Join("golden", c.Name+".out"))
			if out != want {
				t.Errorf("output differs\n got: %q\nwant: %q", out, want)
			}
			if c.Args[0] == "presets" {
				got := readText(t, filepath.Join(dir, "presets", "coupler_presets.json"))
				if got != readText(t, filepath.Join("golden", "coupler_presets.json")) {
					t.Errorf("preset file differs from the golden file:\n%s", got)
				}
			}
		})
	}
}

// TestGoldenJSONNumbers checks the JSON cases value by value, after rounding to 9 places.
func TestGoldenJSONNumbers(t *testing.T) {
	for _, c := range loadCases(t) {
		if !strings.HasSuffix(c.Name, "_json") {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			out, _, _ := runApp(".", c.Args...)
			var got, want map[string]any
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatalf("port output is not JSON: %v", err)
			}
			if err := json.Unmarshal([]byte(readText(t, filepath.Join("golden", c.Name+".out"))), &want); err != nil {
				t.Fatal(err)
			}
			for k, w := range want {
				wf, ok := w.(float64)
				if !ok {
					continue
				}
				gf, _ := got[k].(float64)
				if round9(gf) != round9(wf) {
					t.Errorf("%s = %v, want %v", k, gf, wf)
				}
			}
			if len(got) != len(want) {
				t.Errorf("got %d keys, want %d", len(got), len(want))
			}
		})
	}
}

func round9(f float64) float64 { return math.Round(f*1e9) / 1e9 }

// TestGoldenKeyOrder checks the key order of the JSON report.
func TestGoldenKeyOrder(t *testing.T) {
	out, _, _ := runApp(".", "stress", "REF-6x23", "--push-n", "100", "--format", "json")
	order := []string{"preset", "inputs", "T_Nm", "d_s", "h_st", "F_t_N", "p_MPa",
		"tau_tooth_MPa", "tau_shaft_MPa", "ratios", "findings", "notice"}
	last := -1
	for _, k := range order {
		i := strings.Index(out, `"`+k+`":`)
		if i <= last {
			t.Fatalf("key %s is missing or out of order in %s", k, out)
		}
		last = i
	}
}
