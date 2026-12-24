# CLI reference

```
unnoise compare [flags] BASE HEAD
unnoise gate [flags] BASE HEAD
unnoise plan [flags] BASE HEAD
unnoise flaky [flags] RUN...
unnoise judge-check [flags] RUN...
unnoise ingest FILE...
unnoise version
unnoise help
```

Flags go before arguments. `BASE`, `HEAD` and `RUN` are each one or more inputs: a file, a comma-separated list of files, or a directory (every `*.jsonl` and `*.ndjson` file in it, sorted). Each file is `unnoise/v1` JSONL ([schema](schema.md)), promptfoo `.json` or `.jsonl` output ([promptfoo](promptfoo.md)) or an Intended `ndjson` event stream ([emit](emit.md#intended)), detected automatically. If an input holds more than one `run_id`, pick one with `--base-run`/`--head-run` (or `--run`); otherwise it is an error. unnoise writes nothing to disk unless asked (`--markdown-out`) and never uses the network.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | Nothing the policy marks as `fail` |
| 1 | A finding the policy marks as `fail`: a gated regression, a gated small regression or `inconclusive` row when those are set to `fail`, missing cases, a cost increase beyond `max_cost_increase`, or (for `judge-check`) a gated scorer that is `unreliable` |
| 2 | Usage or input error: bad flags, invalid records, unknown scorer or slice names, a missing policy file for `gate`, no repeated trials for `flaky`, or no repeated judgments for `judge-check` |

`plan`, `flaky` and `ingest` never exit 1.

## compare and gate

Both run the same paired analysis and use the same exit rule. `compare` is for exploring: text output, and the policy file is optional. `gate` is for CI: it requires a policy file and prints compact output.

| Flag | Default | Meaning |
|---|---|---|
| `--policy PATH` | `./.unnoise.yaml` if present | Policy file. `gate` exits 2 without one |
| `--min-effect X` | `0.03` | Smallest score change worth caring about |
| `--confidence C` | `0.95` | Confidence level before the gating-family correction |
| `--scorers a,b` | all scorers | Gating scorers. Unknown names exit 2 and list the available ones |
| `--slices dim,...` | none | Gating slice dimensions, such as `category` |
| `--errors MODE` | `as_zero` | `as_zero` scores errors 0; `exclude` drops them and reports an increase |
| `--seed N` | `0` | Bootstrap seed. The same inputs and seed give identical output |
| `--format F` | `text` (`gate`: `compact`) | `text`, `json`, `compact` or `markdown` |
| `--json` | | Shorthand for `--format json` |
| `--explain` | | Add a plain-language explanation of each verdict (text and markdown) |
| `--base-run ID`, `--head-run ID` | | Choose a run when an input has several |
| `--base-created TIME` | | When the base results were made (RFC 3339). Shows the base's age |
| `--max-base-age D` | `7d` | Warn when the base is older (`36h`, `7d`) |
| `--markdown-out FILE` | | `gate` only: also write the PR-comment markdown |

Flags set on the command line override the policy file, which overrides the defaults.

## plan

`unnoise plan BASE HEAD` takes a pilot pair of runs (a real base and head, or the same config run twice) and prints, for every row, the cases needed at 1, 2, 3 and 5 trials per case. It takes the same flags as `compare` except the output, gating and base-age flags. See [plan case and trial counts](planning.md).

## flaky

| Flag | Default | Meaning |
|---|---|---|
| `--top N` | `20` | Ranked cases to show. The summary counts every case |
| `--min-sd X` | `0.1` | Between-trial SD at or above which a case is flaky |
| `--k N` | smallest trial count per scorer | k for `pass@k` and `pass^k` in the summary |
| `--errors MODE` | `as_zero` | As in `compare` |
| `--run ID`, `--policy`, `--seed`, `--json` | | As above |

See [flaky cases and judge reliability](reliability.md).

## judge-check

`--run`, `--policy`, `--seed` and `--json`, as above. Errored judgments are always left out. With a policy file, a scorer named in `gate.scorers` that is `unreliable` exits 1. See [reliability](reliability.md).

## ingest

`unnoise ingest FILE...` validates the inputs and prints them as normalized `unnoise/v1` JSONL, with defaults filled in. Use it to check an emitter or convert promptfoo or Intended output.

## Policy file

`.unnoise.yaml` in the working directory, or `--policy PATH`. Unknown keys are errors, so a typo cannot silently disable a rule.

```yaml
confidence: 0.95          # before the gating-family correction
min_effect: 0.03          # smallest change worth caring about, in score units
pass_threshold: 0.5       # derives pass from score when a record has no pass
errors: as_zero           # as_zero | exclude
seed: 0
gate:
  scorers: [correctness]  # gating scorers (empty: all)
  slices: [category]      # gating slice dimensions
  on_regression: fail          # fail | warn
  on_small_regression: warn    # regressions inside (-min_effect, 0): fail | warn | ignore
  on_inconclusive: warn        # fail | warn | ignore
  on_missing_cases: fail       # cases in base but absent from head: fail | warn | ignore
  max_cost_increase: 0.20      # optional: fail if mean cost per case rises more than 20%
  max_base_age: 7d             # cached-base warning
report_slices: [category, difficulty]  # dimensions to show (empty: all); exploratory unless gated
```

## JSON output

Every JSON document carries a `schema` field and has a published JSON Schema in [`internal/report`](../internal/report):

| Command | `schema` |
|---|---|
| `compare`, `gate` | `unnoise/compare-v1` |
| `plan` | `unnoise/plan-v1` |
| `flaky` | `unnoise/flaky-v1` |
| `judge-check` | `unnoise/judge-check-v1` |

Numbers are rounded to 6 significant digits, so output is identical across platforms. Row `id`s look like `suite/scorer/overall` or `suite/scorer/dimension=value` and are stable across runs.
