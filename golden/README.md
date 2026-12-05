# Golden files

The original Python program `wheelchair-one-hand-coupler` (`coupler.py`) made every `.out` file in this
folder. It ran on the synthetic sample data in `samples/` with the arguments in `cases.json`. `cases.json`
also holds the exit code of each run.

- `stress_ref_clean_json`: clean case, no findings.
- `stress_ref_print_a_json`, `stress_file_cpl010_json`, `check_cpl010` .. `check_cpl015`: planted defects.
- `stress_short_zero_push_json`, `stress_eight32_text`, `check_cpl014_warning`: edge cases.
- `presets.out` and `coupler_presets.json`: the stdout and the file that `presets` writes.

`go test ./...` runs each case through the port and compares the output text and the exit code.
No expected value was written by hand.
