package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTemp(t *testing.T, name, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestInputErrors checks the documented exit code 2 for usage and file errors.
func TestInputErrors(t *testing.T) {
	empty := writeTemp(t, "empty.json", "")
	list := writeTemp(t, "list.json", "[1, 2]")
	broken := writeTemp(t, "broken.json", `{"n_splines": 6,`)
	cases := []struct {
		name string
		args []string
	}{
		{"no command", nil},
		{"unknown command", []string{"render"}},
		{"check missing file", []string{"check", "missing.json"}},
		{"check empty file", []string{"check", empty}},
		{"check broken JSON", []string{"check", broken}},
		{"check not an object", []string{"check", list}},
		{"check no file argument", []string{"check"}},
		{"check two files", []string{"check", "samples/my.json", "samples/my.json"}},
		{"stress unknown preset", []string{"stress", "NOPE", "--push-n", "1"}},
		{"stress unknown material", []string{"stress", "REF-6x23", "--push-n", "1", "--material", "X"}},
		{"stress bad value", []string{"stress", "REF-6x23", "--push-n", "abc"}},
		{"stress missing push", []string{"stress", "REF-6x23"}},
		{"stress wrong option", []string{"stress", "REF-6x23", "--push-n", "1", "--bogus", "2"}},
		{"stress ambiguous prefix", []string{"stress", "REF-6x23", "--p", "1"}},
		{"stress bad format", []string{"stress", "REF-6x23", "--push-n", "1", "--format", "xml"}},
		{"stress option without value", []string{"stress", "REF-6x23", "--push-n"}},
		{"stress empty file", []string{"stress", empty, "--push-n", "1"}},
		{"presets extra argument", []string{"presets", "x"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, errText, code := runApp(".", c.args...)
			if code != 2 {
				t.Errorf("exit %d, want 2", code)
			}
			if errText == "" {
				t.Error("want a message on stderr")
			}
		})
	}
}

func TestOptionForms(t *testing.T) {
	want, _, _ := runApp(".", "stress", "REF-6x23", "--push-n", "100", "--format", "json")
	for _, args := range [][]string{
		{"stress", "--push-n=100", "REF-6x23", "--format=json"},
		{"stress", "REF-6x23", "--push", "100", "--form", "json"},
	} {
		got, _, code := runApp(".", args...)
		if code != 0 || got != want {
			t.Errorf("%v: exit %d, output %q", args, code, got)
		}
	}
}

func TestHelpExitsZero(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"stress", "-h"}} {
		out, _, code := runApp(".", args...)
		if code != 0 || !strings.Contains(out, "usage:") {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}

func TestStressFileLabel(t *testing.T) {
	out, _, code := runApp(".", "stress", "samples/my.json", "--push-n", "100")
	if code != 0 || !strings.HasPrefix(out, "my: T 53.0 N*m") {
		t.Errorf("exit %d, output %q", code, out)
	}
	if got := stressLabel(".hidden"); got != ".hidden" {
		t.Errorf("stressLabel(.hidden) = %s", got)
	}
}

func TestStressTextEndsWithNotice(t *testing.T) {
	for _, args := range [][]string{
		{"stress", "REF-6x23", "--push-n", "100"},
		{"stress", "SHORT-6x23", "--push-n", "0"},
	} {
		out, _, _ := runApp(".", args...)
		lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
		if lines[len(lines)-1] != Notice {
			t.Errorf("%v: last line %q", args, lines[len(lines)-1])
		}
	}
}

func TestEmptyMaterialNameMeansNone(t *testing.T) {
	out, _, code := runApp(".", "stress", "REF-6x23", "--push-n", "100", "--material", "", "--format", "json")
	if code != 0 || !strings.Contains(out, `"material": ""`) || !strings.Contains(out, `"ratios": null`) {
		t.Errorf("exit %d, output %q", code, out)
	}
}

// TestDemo checks that the demo exits 0 and prints the golden summary lines.
func TestDemo(t *testing.T) {
	dir := t.TempDir()
	out, _, code := runApp(dir, "demo")
	if code != 0 {
		t.Fatalf("demo exit %d", code)
	}
	want := readText(t, filepath.Join("golden", "presets.out")) +
		readText(t, filepath.Join("golden", "stress_ref_print_a_text.out"))
	if out != want {
		t.Errorf("demo output\n got: %q\nwant: %q", out, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "presets", "coupler_presets.json")); err != nil {
		t.Error(err)
	}
}

// TestNoForbiddenWords keeps claims of fitness out of every report.
func TestNoForbiddenWords(t *testing.T) {
	bad := []string{"safe", "pass", "rated for", "certified", "approved"}
	runs := [][]string{
		{"stress", "REF-6x23", "--push-n", "100", "--material", "DEMO-PRINT-A"},
		{"stress", "REF-6x23", "--push-n", "100", "--format", "json"},
		{"stress", "SHORT-6x23", "--push-n", "0"},
		{"check", "samples/invalid/cpl014_warning.json"},
		{"check", "samples/invalid/cpl010.json"},
	}
	texts := []string{presetFile()}
	for _, args := range runs {
		out, _, _ := runApp(".", args...)
		texts = append(texts, out)
	}
	for _, text := range texts {
		low := strings.ToLower(strings.ReplaceAll(text, "Not load rated", ""))
		for _, w := range bad {
			if strings.Contains(low, w) {
				t.Errorf("found %q in %q", w, text)
			}
		}
	}
}

func TestReadmeStartsWithWarning(t *testing.T) {
	text := readText(t, "README.md")
	if !strings.HasPrefix(text, "> **WARNING:** This is a design concept for study.") {
		t.Error("README must start with the WARNING line")
	}
	for _, s := range []string{"## Differences from the original", "All data is synthetic."} {
		if !strings.Contains(text, s) {
			t.Errorf("README misses %q", s)
		}
	}
}

func TestCommittedPresetFileMatches(t *testing.T) {
	if got := readText(t, filepath.Join("presets", "coupler_presets.json")); got != presetFile() {
		t.Error("presets/coupler_presets.json is out of date; run: go run . presets")
	}
}
