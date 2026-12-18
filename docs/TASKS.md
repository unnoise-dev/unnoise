# Tasks

Each task lists its check. Tick it only after the check passes. See `docs/PLAN.md`.

## M0: Schema and stats core

- [x] T0. `git init`, `go mod init unnoise.dev`, `.gitignore`. Check: `go build ./...` succeeds.
- [x] T1. `schema`: `Record` type, `Decode` JSONL with line-numbered errors, unknown fields round-trip. Check: tests for valid file, malformed line (error names line), unknown field survives decode→encode.
- [x] T2. `schema`: `Validate` rules (required fields, schema tag, score range, score/error/pass rules, duplicates, `output_id` default). Check: one table-driven test case per rule, each failing before the rule exists.
- [x] T3. `schema/schema.json` (embedded) + `docs/schema.md`. Check: test that every `Record` JSON tag appears in the JSON Schema and vice versa.
- [x] T4. `testdata/reference/gen.py` + committed fixtures. Check: `uv run testdata/reference/gen.py` (pinned deps) regenerates byte-identical files.
- [x] T5. `stats.McNemarExact` + `stats.Holm` + `stats.CohenDz`. Check: match fixtures (1e-12); Holm monotone and capped.
- [x] T6. `stats.Classify`. Check: table test covering every branch of the PRD §6.3 rule, including boundaries (lo or hi exactly at 0 and ±m).
- [x] T7. `stats.Bootstrap` (case resampling, percentile, seeded; was two-stage, changed in T10). Check: determinism test; agreement with the analytic paired interval on n=500; swap/order property tests.
- [x] T8. `stats.SignFlip` (exact n ≤ 16, Monte Carlo above; interval by test inversion). Check: p-values match SciPy fixtures; interval contains the mean delta; property tests.
- [x] T9. `stats.Compare` (method switch at `SmallN`, d_z, method name in result). Check: n=SmallN-1 uses sign-flip and n=SmallN uses bootstrap; result fields filled.
- [x] T10. Null calibration simulation behind `-tags calibration`. Check: passes on the full grid; table printed; `SmallN` confirmed or raised (update PRD open question 8).
- [x] T11. Review gate: `go vet`, `gofmt -l` empty, `staticcheck` if available, code review, techdebt sweep. Check: all clean; M0 done-when met.
