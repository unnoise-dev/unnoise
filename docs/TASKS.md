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

## M1: `compare`

- [x] T12. `internal/policy`: `Policy` struct, PRD §6.4 defaults, `Validate`. Check: defaults test; invalid confidence/min_effect/errors rejected.
- [x] T13. `internal/ingest`: read one side from files, merge, run selection (`--base-run`), clear errors for zero or multiple run ids. Check: tests for single run, multi-run without selection (error lists run ids), selection, decode error carries file and line.
- [x] T14. `internal/pair`: grouping by (suite, scorer), judgment-then-trial averaging, `as_zero`/`exclude`, unpaired lists both ways, error counts, slices from tags (`key:value`, bare tag, union). Check: one table test per rule; output deterministically sorted.
- [x] T15. `internal/compare`: per-scorer overall and per-slice rows, Bonferroni family confidence, verdicts, `below_min_effect`, resolution hint formula, McNemar for binary single-trial, cost/latency/token means, exit decision. Check: tests for family-size math, hint (`n=60, hw=0.04, m=0.03` gives about 218), exit decision per rule, exploratory rows unadjusted.
- [x] T16. `internal/report`: text and JSON renderers, 6-significant-digit rounding, `--explain` paragraphs per verdict, `compare.schema.json` + parity test. Check: golden text and JSON for a fixed small report; schema parity test.
- [x] T17. `cmd/unnoise`: `compare` and `ingest`, stdlib flags, exit codes 0/1/2, errors to stderr. Check: tests run the CLI's `run(args, stdout, stderr) int` for each exit code; the binary builds; `go run ./cmd/unnoise compare` works end to end on demo data.
- [x] T18. `examples/demo/gen.go` + `testdata/demo/` + golden tests. Check: scenario 1 gives `inconclusive`, delta ≈ −0.03, interval ≈ [−0.07, +0.01], about 220 cases needed, exit 0; scenario 2 gives `regressed` on `category=refunds` in the gating family with overall average ≥ 0.80, exit 1. Regeneration is byte-identical.
- [x] T19. Determinism and speed: running the same compare twice gives byte-identical output; 5,000 records compare in < 2 s (test, skipped under `-short`). Check: both tests pass.
- [x] T20. PRD updates (Bonferroni, planning formula, tags, compare exit codes) + review gate: vet, staticcheck, Codex adversarial review, techdebt. Check: all clean; findings fixed or recorded.

## M2: `gate`, policy file, CI

- [x] T21. `internal/policy`: load `.unnoise.yaml` (strict, `go.yaml.in/yaml/v3`), `--policy`, discovery, flag precedence via `flag.Visit`, `report_slices` filtering in compare, `gate.max_base_age`. Check: tests for full file, unknown key rejected, precedence (file vs flag), discovery, report_slices filter.
- [x] T22. Run metadata: Report gets per-run model/commit/config_hash sets, `model_changed` warning, `--base-created` + max age gives `stale_base` warning and the base age. Check: unit tests for each warning and its absence.
- [x] T23. Renderers: `compact` and `markdown`, `--format`, JSON schema updated for new fields. Check: goldens for both demo scenarios in all four formats; compact is one line when clean; markdown starts with `<!-- unnoise -->`; schema parity test passes.
- [x] T24. `gate` command: requires a policy file (exit 2 with how-to), compact by default, `--markdown-out`. Check: CLI tests for missing policy, a pass, a fail, and the markdown file being written.
- [x] T25. `action.yml` (composite) + `docs/github-action.md`. Check: `actionlint` clean (if installable) and a local dry run of the shell steps with `act` or by script where feasible.
- [x] T26. `.github/workflows/{ci,demo-base,demo-gate}.yml`; push, then open a throwaway PR. Check: CI green; demo-gate same-job: scenario 1 exit 0, scenario 2 exit 1; cached-base: downloads the main artifact and gates; PR comment appears once and is updated (not duplicated) on a second push; missing base exits 2. PR closed afterwards.
- [x] T27. Review gate: vet, staticcheck, Codex adversarial review, techdebt, PRD/PLAN updates, commit and push. Check: all clean.

## M3: Emitters

- [x] T28. Run directories: an input dir expands to its sorted `*.jsonl`/`*.ndjson` files. Check: ingest test with a dir of two files; empty dir is exit 2.
- [x] T29. Intended adapter in `internal/ingest`: format detection, mapping per PLAN (pass scorer, `score.*`, resources, errors for timeout/crashed, skip skipped/todo/blocked, run boundaries). Check: unit tests per rule using hand-written event streams; out-of-range `score.*` is exit 2 naming the intent.
- [x] T30. `emit` Go package. Check: tests for defaults from test names, `$UNNOISE_OUT` unset is a no-op, parallel subtests produce valid non-interleaved JSONL, invalid record fails the test, output validates with `schema`.
- [x] T31. `packages/unnoise` (`@unnoise/unnoise`). Check: `node --test` covers no-op, append, validation; output validates with `unnoise ingest`.
- [x] T32. `examples/goeval` + `examples/intended` (deps installed by me; lockfile committed) and an Intended golden stream under `testdata/intended/`. Check: both examples gate locally with the expected exit codes; golden ingest test passes.
- [x] T33. `e2e` CI job; push and confirm green. Check: CI run shows both examples gating with asserted exit codes.
- [x] T34. Review gate: vet, staticcheck, Codex review, PRD §6.7/OQ1 and docs (`docs/emit.md`), commit and push. Check: all clean.

## M4: `flaky` and `judge-check`

- [x] T35. `stats.KrippendorffInterval` + fixtures from the `krippendorff` Python package in `gen.py`. Check: reference tests match within 1e-9; edge cases (no pairable units, zero variance, unequal unit sizes).
- [x] T36. `internal/reliability`: unit model, `Flaky`, `JudgeCheck` (bootstrap CI on alpha, agreement, statuses). Check: unit tests for each rule; simulated-ground-truth tests (alpha within tolerance of the true value over several seeds; planted flaky cases recovered, at most a few false flags).
- [x] T37. CLI `flaky` and `judge-check` with text and JSON output, schemas, exit codes. Check: CLI tests for the exit-2 explanations, `--run`, `--top`, `--min-sd`, gated unreliable scorer gives exit 1; goldens; schema parity.
- [x] T38. Real run: `examples/realrun/gen.sh` (claude CLI), committed JSONL, golden outputs of both commands. Check: script runs end to end; golden test passes; results reviewed for plausibility.
- [x] T39. Docs (`docs/reliability.md`: what each measures, consistency is not accuracy, thresholds), review gate (vet, staticcheck, Codex review), PLAN results, commit and push. Check: all clean, CI green.

## M5: `plan`, docs, launch

- [x] T40. `stats.PassAtK`/`PassHatK` + fixtures; `flaky` summary columns and `--k`. Check: reference tests exact; edge cases (k > n, c = 0, c = n); goldens updated.
- [x] T41. `unnoise plan`: variance split, T table, single-trial note, text/JSON + schema. Check: unit tests against hand-computed values; T=1 equals the compare hint for the same rows; CLI goldens on the demo and realrun data.
- [x] T42. Planning calibration simulation (`-tags calibration`). Check: rates within simulation error of 80% and at most 5% (+MC error), recorded in PLAN.
- [x] T43. CI matrix (ubuntu/macos/windows) + `.gitattributes`; `nightly.yml` calibration; `.goreleaser.yaml` + `release.yml`. Check: matrix green on GitHub; nightly run green via workflow_dispatch; `goreleaser check` and a snapshot build pass locally.
- [x] T44. Docs set: README (demo, golden-tested), tutorial + `examples/quickstart/`, how-tos, `docs/cli.md`, `docs/explanation.md` (incl. evalstats comparison, OQ3), `docs/agents.md`, `site/index.html` (go-import meta). Check: README test passes; tutorial commands run verbatim; links resolve; no em dashes.
- [x] T45. `docs/launch.md` draft. Check: numbers match goldens.
- [x] T46. Review gate: Codex review of M5, full calibration rerun, techdebt sweep, PRD status update. Check: all clean, CI green.
- [x] T47. v0.1.0: after your go-ahead, push the tag and watch the release workflow. Check: release has 6 binaries + checksums; `unnoise --version` (via ldflags) reports v0.1.0.

## Site

- [x] S1. Logo E as `site/favicon.svg` and the header mark. Check: renders at 16 and 32 px in light and dark.
- [x] S2. `tools/sitegen` (own module) renders docs into `/docs/<name>/` with a sidebar and outline, rewrites `.md` links, fails on a broken link. Check: unit test plus a full build.
- [x] S3. Landing `site/index.html` + `styles.css` + `theme.js`; demo blocks injected from goldens. Check: the demo text equals `testdata/demo` output.
- [x] S4. `go-import` stubs per public package plus the 404 page. Check: each stub page has the meta (sitegen test). `go install unnoise.dev/cmd/unnoise@latest` can only be verified once DNS points at the site.
- [x] S5. `pages.yml`, `site/CNAME`. Check: actionlint.
- [x] S6. Browser pass in light and dark at 1440 and 390 px on landing and two docs pages; fix every visual defect. Then commit and push with CI green.

## Promptfoo import

- [x] P1. `examples/promptfoo` (offline provider) and real output in `testdata/promptfoo`, with `config.basePath` set to `.`. Check: `grep -rE "/Users|/private|/home" testdata/promptfoo` finds nothing.
- [x] P2. promptfoo decoder in `internal/ingest`. Check: a test per rule in PLAN, on real output and hand-edited rows.
- [x] P3. Warnings reach stderr from every command. Check: CLI test; stdout stays valid JSON with `--json`.
- [x] P4. Docs: `docs/promptfoo.md` with a CI example, README, site; correct the "Almost none" and "No Go tool" claims. Check: site build passes and the documented commands run.
