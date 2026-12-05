> **WARNING:** This is a design concept for study. It is not load rated and not a medical device. A failed coupler can let a wheel turn free or lock without warning and the user can fall. Do not fit it to a wheelchair in use. A qualified engineer and wheelchair tests decide what is fit to use.

# wheelchair-one-hand-coupler-go

[![ci](https://github.com/andrew-myers-collab/wheelchair-one-hand-coupler-go/actions/workflows/ci.yml/badge.svg)](https://github.com/andrew-myers-collab/wheelchair-one-hand-coupler-go/actions/workflows/ci.yml)

A Go port of `wheelchair-one-hand-coupler` (Python). Same rules, same rule IDs, same rounding, same exit codes,
and the same results on the same synthetic data. Standard library only.

## Problem
A person who can push with one arm only needs both drive wheels to turn together, and the link between the
wheels is a torque-carrying joint. The original project models a straight-sided splined axle coupler concept
in OpenSCAD and gives a calculator for spline bearing stress, tooth shear, and shaft torsion. This port gives
the parameter checks, the preset file, and the stress calculator in Go. It is a teaching demonstration and is
not load rated.

## Quick start
```
go run . demo
go run . presets
go run . stress REF-6x23 --push-n 100 --material DEMO-PRINT-A
go run . stress REF-6x23 --push-n 100 --format json
go run . check samples/my.json
go test ./...
```
Go 1.22 or newer.

Exit codes: 0 OK (warnings allowed); 1 any CPL error; 2 usage error, unknown preset, or file error.

## Sample of real output
`go run . demo` runs `presets`, then the reference stress case:
```
Wrote presets/coupler_presets.json (5 synthetic presets, all valid; 1 warning: SHORT-6x23 CPL013)
REF-6x23: T 53.0 N*m | p 80.1 MPa | tau_tooth 12.0 MPa | tau_shaft 22.2 MPa
  ratios vs DEMO-PRINT-A (example numbers): bearing 4.01, tooth shear 0.80, shaft shear 1.48
  CPL101 warning: calculated stress is above the entered allowable
Demonstration only. Not load rated. Not a medical device.
```
`go run . check samples/invalid/cpl014_warning.json`:
```
OK
  d_s = 24.5
  h = 1.5
  h_st = 0.9
  female_minor = 23.4
  female_major = 26.4
  female_slot = 6.4
  sleeve_od = 36.4
  sleeve_len = 30
  stub_len = 25
  hole_d = 3.3
CPL014: sleeve wall is thin compared with the minor diameter
```
These lines are equal to the output of the original (see `golden/`).

## Parameters
Lengths in mm, forces in N, torque in N*m (N*mm inside), stress in MPa. The spline axis runs along Z.

| Parameter | Range | Default | Meaning |
|---|---|---|---|
| n_splines | 4..10, even | 6 | number of splines N |
| minor_d | 10..60 | 23 | minor diameter d |
| major_d | minor_d+1..minor_d+12 | 26 | major (outside) diameter D |
| spline_width | 2..12 | 6 | spline width B |
| chamfer | 0..1.0 | 0.3 | chamfer s on each spline edge |
| engage_len | 8..80 | 20 | engaged length L |
| fit_clearance | 0..0.6 | 0.2 | radial and side clearance on the female part (print fit) |
| sleeve_wall | 3..12 | 6 | female sleeve wall outside D |
| set_screw | M4, M5, M6 | M5 | set-screw hole size (tap drill 3.3 / 4.2 / 5.0) |

Presets: REF-6x23 (ISO 14 light series 6 x 23 x 26, B 6), SHORT-6x23, SIX-16, EIGHT-32, FOUR-12. Only
REF-6x23 is an ISO 14 size. The others are synthetic sizes, not from ISO 14.

## Stress method
One stated method. Defaults: R 265 mm, P 2.0, K 0.5.
- Mean diameter `d_s = (D + d) / 2` (mm). Spline height `h = (D - d) / 2`. Bearing height `h_st = h - 2 s`.
- Torque `T = F * R * P` (N*mm). F is the push force on the handrim, R the handrim radius, P a peak factor.
- Tangential force at the mean radius `F_t = 2 * T / d_s` (N).
- K is the fraction of splines that carry load.
- Bearing stress `p = F_t / (N * K * h_st * L)` (MPa).
- Spline root shear `tau_tooth = F_t / (N * K * B * L)` (MPa).
- Shaft torsion at the minor diameter `tau_shaft = 16 * T / (pi * d^3)` (MPa).
- With `--material`, the ratios are `p / allow_bearing`, `tau_tooth / allow_shear`, `tau_shaft / allow_shear`.

The program prints no pass or fail word, by design. Every `stress` output ends with the notice line.
In `--format json` the notice is the `notice` key, so the output stays valid JSON.

The reference case gives p 80.1 MPa against an example printed-plastic bearing allowable of 20 MPa
(ratio 4.01) and shaft shear 22.2 MPa against 15 MPa (ratio 1.48). The material file holds example
numbers only, not design data. The metal row (120 and 90 MPa) is also an example. Enter your own values.

## Check table
| ID | Level | Meaning |
|---|---|---|
| CPL001-CPL005 | error | unknown key, missing, not a number, out of range, bad choice |
| CPL010 | error | `N * B >= pi * d` (splines do not fit around the minor circle) |
| CPL011 | error | `h_st <= 0` (chamfers remove the bearing face) |
| CPL012 | error | `D - d < 2` (spline too shallow to print) |
| CPL013 | warning | `engage_len < 0.5 * d` |
| CPL014 | warning | `sleeve_wall < 0.25 * d` |
| CPL015 | error | `sleeve_wall <` set-screw nominal size |
| CPL101 | warning | any ratio above 1.0 |
| CPL102 | warning | `K > 0.75` |
| CPL103 | error | F, R, or P <= 0, or K outside (0, 1] |

The geometry rules (CPL010 and up) run only when CPL001-CPL005 give no error, as in the original.

## Design notes
- `params.go` reads a parameter file into an ordered list of fields. The order matters: CPL001 findings come in
  file order. Each number keeps the int or float form of its JSON literal, because the original prints `20`
  and `20.0` differently in messages and in the preset file.
- `coupler.go` holds the rules (`Validate`), the geometry (`Derive`) and the stress method (`Stress`) as plain
  functions on plain types. `cli.go` holds the commands. `pyfmt.go` prints floats with the shortest
  round-trip digits, the same as Python `repr`, so the JSON report is equal to the original byte for byte.
- Explicit `float64()` conversions in `Derive` stop the compiler from fusing a multiply and an add (FMA), so
  the results are equal to the original to the last bit on every CPU.
- The JSON report is written by hand in the key order of the original. `encoding/json` is not used for output
  because it escapes `<`, `>` and `&` and prints floats in a different form.
- Tests are table-driven. `golden_test.go` runs every case of `golden/cases.json` and compares the output text
  and the exit code with the output of the original.

## Differences from the original
- `render` is not ported. It calls OpenSCAD to make STL and PNG files and checks their bounding boxes. The
  OpenSCAD model `coupler.scad`, the STL reader, and the expected bounding box calculation are out of scope.
  In this port `render` is an unknown command (exit 2).
- The material file `samples/materials.json` is built into the program (`go:embed`). The original reads it at
  run time. Edit the file and build again to change it.
- `presets` writes `presets/coupler_presets.json` below the current folder. The original writes it next to
  the script.
- Python reads the JSON literals `NaN` and `Infinity` and reports CPL003. Go rejects them as bad JSON (exit 2).
- A list or object as `set_screw` stops the original with a Python error. This port reports CPL005.
- Usage messages on stderr have a different text. The exit code (2) is the same.
- The `tests` of the original for `coupler.scad` (no minkowski, part names) do not apply.

## Limits
No fatigue life, no involute splines, no load rating. K is an assumed value. No cross shaft, hub, handrim,
brake, or release joint. No fit to any wheelchair model. ISO 7176-8:2014 is named only to say that this
project does not test to it. For a non-whole `minor_d`, `d^3` uses `math.Pow`, which can differ from Python
in the last bit.

## Human verification status
Not done. No person has hand-checked the numbers against a mechanical design textbook, printed a coupon, or
measured a printed spline profile.

All data is synthetic.

Presets, materials, and samples are synthetic example values.

## License
MIT. See `LICENSE`.

## References
1. ISO 14:1982, straight-sided splines for cylindrical shafts, internal centering (designation N x d x D).
2. ISO 7176-8:2014, wheelchairs, static, impact and fatigue strengths (not tested to here).
3. Torsion of a solid round shaft `tau = 16T / (pi d^3)`: any mechanics of materials textbook.
