# unnoise — Product Requirements Document

**Name:** unnoise (unnoise.dev; GitHub, npm and pkg.go.dev names confirmed available, registration pending)
**Status:** Draft v0.3
**License:** MIT
**Language:** Go (CLI and library), with a thin TypeScript emitter package
**Companions:** [unsuite](https://unsuite.dev) (Go test migration), [Intended](https://intendedjs.com) (TypeScript given/when/then tests)

---

## 1. Summary

unnoise answers one question: **"Did my change make this LLM or agent system better, or is that noise?"**

A moved average does not tell you whether a change is real. unnoise is a runner-agnostic CLI and Go library that ingests results from any eval runner, compares two runs with paired statistics, flags flaky cases and noisy judges, and gates CI on *statistically meaningful* regressions instead of fixed thresholds.

It is deliberately **not** another eval runner. It sits after the runner, the way unsuite sits after your existing test suite.

## 2. Problem

LLM outputs are stochastic, and so are LLM judges. Teams currently gate CI with rules like "average score must stay above 0.8." That rule fails in three ways:

1. **False alarms.** A 0.82 → 0.79 drop on 40 cases is usually noise. Teams learn to ignore the red build, or re-run until green.
2. **Missed regressions.** A real drop on a small slice (one category, one tool call) is averaged away.
3. **No honesty about power.** Nobody tells you the suite is too small or too noisy to detect the change you care about, so a "pass" means nothing.

The existing landscape is crowded with runners and scorers. In Go: llmtest, Eval-Go, gaugo, goeval, maragu.dev/llm, pydantic-evals-go and Evalaf. In JS/TS: Evalite, vitest-evals, autoevals and promptfoo. The statistical interpretation layer is the thin part in the mainstream tools, but no longer empty (see 2.1).

### 2.1 Competitive landscape (checked 2026-12-17)

**Mainstream platforms do not test paired differences.**

| Tool | What it does today |
|---|---|
| promptfoo | `--repeat` plus a per-group Wilson interval on the pass rate. No paired test between two runs |
| Braintrust | Per-case deltas against a baseline, improvement/regression counts and trial grouping. No interval or significance test found in the docs |
| LangSmith, Langfuse, Weave | Means and standard deviations. Langfuse has an open feature request (Discussion #14850) for paired intervals and clustered standard errors |
| DeepEval | Third-party guides disagree on whether the hosted Confident AI backend computes significance; nothing local found. Recommends running your own paired test |
| Inspect AI | Clustered standard errors and epochs for a *single* run. No built-in paired comparison between runs |

**Small open-source tools already do the core of what unnoise proposes.** All are Python. Star counts and dates are from the GitHub API on the date above.

| Tool | Stars | Overlap with unnoise | Difference |
|---|---|---|---|
| [evalstats](https://github.com/ianarawjo/evalstats) | 134 | Paired comparisons, Holm, BCa, small-sample methods chosen by Monte Carlo simulation, a published methods paper (arXiv 2609.35815), CLI over CSV | Analysis library for researchers and notebooks. No CI gate, policy file, exit codes or result schema. Adds PPI correction of judge bias using human labels |
| [agent-eval](https://github.com/cryer/agent-eval) | 23 | Case-clustered bootstrap, margin-based `pass / regression / inconclusive` verdict, GitHub Action running baseline and candidate in the same job, cost/latency gates | A full agent runner (tracing, simulated users, judge calibration). Not runner-agnostic |
| [evalproof](https://github.com/technobasant/evalproof) | 1 | Exact McNemar, paired bootstrap, permutation test for repeated trials, gate on "above tolerance and significant", distinct exit codes, imports results from promptfoo, Inspect, DeepEval and lm-eval, GitHub Action, npm package | A full runner and judge-calibration tool. No `inconclusive` verdict. Large surface |
| holdout, llm-eval-guard, assaygate, evalkit, evalprobe, EVALOPS, evalbench | 0-1 each | Paired bootstrap / McNemar / permutation with a CI gate; llm-eval-guard uses a non-inferiority margin; evalkit uses Holm | Mostly recent single-author projects |

**Update, 2026-12-24.** The check above missed or predates:

- **MLflow** `genai.compare_evaluations` (experimental in 3.18): McNemar or Wilcoxon, BCa intervals and a CI assertion.
- **NVIDIA NeMo Evaluator** `nel compare`: McNemar, PASS / WARN / BLOCK / INCONCLUSIVE, exit codes and a category breakdown.
- **[evalsig](https://github.com/HZDF-2026/evalsig)** (1 star): paired compare and sample-size planning, in Python with Go and C++ ports.
- **[OSEL](https://github.com/orridian/osel)** (2 stars): paired tests on promptfoo and lm-eval output.

**What is still open:**

- **Go.** No longer open: evalsig has a Go port. unnoise adds a CI gate, a policy file and per-category correction.
- **A single static binary** that only interprets results: no runner, no model calls, no Python. Every competitor above is either a runner with stats attached or a Python library.
- **A shared, versioned result schema** that runners emit to. No competitor publishes one as a standard; each has its own run-file format.
- **Judge self-consistency** (repeated judgments of the same output). Competitors measure judge *accuracy* against human labels instead (calibration, PPI). The two are complementary: consistency needs no labels but cannot detect a consistently biased judge.

**Consequences for this PRD:**

- The pitch is not "nobody does this." It is: *the Go-native, runner-agnostic interpretation layer. One binary, one schema, a CI gate that doesn't cry wolf.*
- The verdict rule in 6.3 matches what agent-eval and llm-eval-guard ship, which is reassuring. Use evalstats' simulation-backed method choices and paper as a second methodological reference next to Miller (2024), and as a cross-check in section 9.
- `judge-check` documentation must say plainly that it measures consistency, not accuracy. Label-based correction (PPI, as in evalstats and evalproof) is a candidate for "Later."

## 3. Goals and non-goals

### Goals

- G1. Compare two result sets and return a verdict with an effect size and confidence interval, not just a delta.
- G2. Work with any runner through a small, versioned, documented result schema plus adapters.
- G3. Make CI gating principled: fail on significant regression, warn when the data cannot resolve the change (`inconclusive`), stay quiet on noise.
- G4. Detect flaky eval cases and unreliable judges.
- G5. Be correct, and prove it. Validate against reference implementations and simulations.
- G6. Be agent-friendly: stable JSON, compact output, stable IDs, an AGENTS.md snippet. This matches Intended and unsuite.
- G7. Be a polished portfolio piece and a useful community tool: great docs, a convincing demo, a clean small codebase.

### Non-goals

- Running models or calling LLM APIs. unnoise never needs an API key.
- Providing scorers, rubrics or judge prompts.
- A hosted dashboard or SaaS.
- Dataset management or synthetic data generation.
- Replacing Braintrust, promptfoo or Evalite. It consumes their output.

## 4. Users

| User | Need |
|---|---|
| Go or TS developer with evals in CI | A gate that doesn't cry wolf and doesn't miss real regressions |
| Developer iterating on prompts or agents | "Is variant B actually better than A?" in one command |
| Coding agent in a loop | Compact, stable, machine-readable verdicts and rerun hints |
| Eval-framework author | A shared schema and stats engine they can emit to instead of rebuilding |

## 5. Core concepts

- **Record.** One scored observation: `(suite, case_id, trial, scorer) → score`.
- **Trial vs. judgment.** A *trial* is a fresh generation of the output for a case (model noise). A *judgment* is one scoring of a given output (judge noise). The schema keeps them separate through `output_id`, so flakiness and judge reliability are not conflated.
- **Run.** A set of records from one execution of a suite against one configuration (model, prompt, commit).
- **Comparison.** A paired analysis of a *base* run and a *head* run, paired by `(suite, case_id, scorer)`.
- **Verdict.** One of `improved`, `regressed`, `no_meaningful_change`, `inconclusive`, decided by where the confidence interval of the paired delta sits relative to `±min_effect` (see 6.3). `inconclusive` means the data cannot tell a meaningful change from no meaningful change. This is the verdict most tools lack.
- **Policy.** Config declaring the confidence level, the smallest effect worth caring about (`min_effect`), and which scorers and slices gate.

## 6. Functional requirements

### 6.1 Result schema (`unnoise/v1`)

Newline-delimited JSON, one record per line.

| Field | Type | Required | Notes |
|---|---|---|---|
| `schema` | string | yes | `"unnoise/v1"` |
| `run_id` | string | yes | Groups records into a run |
| `suite` | string | yes | |
| `case_id` | string | yes | Stable across runs. This is what makes pairing possible |
| `trial` | int | no | Defaults to 0. Repeated generations of the same case |
| `judgment` | int | no | Defaults to 0. Repeated scorings of the same output by the same scorer (judge noise), the counterpart of `trial` |
| `output_id` | string | no | Identifies the generated output being scored. Records sharing an `output_id` and scorer are repeated judgments of the same output (used by `judge-check`). Defaults to `case_id/trial` |
| `scorer` | string | yes | |
| `score` | float | yes, unless `error` is set | Normalized to [0, 1], higher is better. Scorers where lower is better (toxicity, latency) are inverted by the emitter |
| `pass` | bool | no | Derived from the policy's `pass_threshold` if omitted. If only `pass` is given, `score` may be omitted and is taken as 1 or 0 |
| `tags` | []string | no | Slices. `key:value` (such as `category:refunds`) puts the case in slice dimension `key` with value `value`; a bare tag `x` means dimension `tag`, value `x` |
| `cost_usd`, `latency_ms`, `tokens` | number | no | Aggregated alongside quality |
| `model`, `config_hash`, `commit` | string | no | Run metadata |
| `error` | string | no | Errored cases are reported, never silently dropped. Their statistical treatment is set by the policy's `errors` field |

Validation rules:

- Unknown fields are accepted and preserved, so emitters can add metadata without a version bump.
- Two records with the same `(run_id, suite, case_id, trial, judgment, output_id, scorer)` are a validation error (exit 2), not silently averaged.
- A `score` outside [0, 1] is a validation error.

The schema is published as JSON Schema in `docs/schema.md`, versioned, and changes only with a version bump.

### 6.2 Commands

| Command | What it does |
|---|---|
| `unnoise ingest <file…>` | Validate and normalize results from a supported format into `unnoise/v1` |
| `unnoise compare base head` | Paired comparison with per-scorer and per-tag verdicts |
| `unnoise gate base head` | Same analysis, exit code driven by policy (for CI) |
| `unnoise flaky <run…>` | Cases whose scores or pass rates are unstable across trials |
| `unnoise judge-check <run…>` | Judge reliability across repeated judge runs |
| `unnoise plan` | Cases or trials needed to resolve a given `min_effect`, from a pilot run's variance |

`base` and `head` are each one or more files in any supported format. If the files contain more than one `run_id`, `--base-run` / `--head-run` selects one; otherwise it is an error (exit 2).

`compare` and `gate` accept `--explain`, which adds a plain-language explanation of each verdict and a link to the matching docs page (mirrors unsuite's "why it works this way"). There is no separate `explain` command, because nothing is persisted to look a verdict up by.

Flags go before arguments. Nothing is written to disk unless asked. Both mirror unsuite.

### 6.3 Statistics

Methodological anchors: Miller, "Adding Error Bars to Evals: A Statistical Approach to Language Model Evaluations" (2024), and Arawjo, "How to Run Statistics over LLM Judges and Trust the Results" (evalstats, arXiv 2609.35815), whose simulation-backed method selection for small samples informs the `stats.SmallN` cutoff and interval choices. Paired differences, case-level clustering and up-front power analysis follow its recommendations. The analytical clustered-SE interval it describes is also computed in tests as a cross-check on the bootstrap.

- **Pairing.** Records pair on `(suite, case_id, scorer)`. Unpaired cases (present in only one run) are listed, never silently ignored. Cases missing from head are gateable through the policy's `on_missing_cases`.
- **Errors.** Errored records are counted and reported per run. With `errors: as_zero` (default) they score 0, so a head run that crashes on hard cases cannot look better. With `errors: exclude` they are dropped from the statistics, and an increase in error count is reported as its own finding. Errored is not missing: a case is missing from head only when head has no record for it at all.
- **Continuous scores.** Paired bootstrap on per-case mean deltas. Resample *cases* only: each case contributes its mean over trials, so repeated trials can't inflate confidence. Trials are not resampled again within a case. That would count within-case variance twice: in M0 calibration, a two-stage bootstrap with 3 trials per case had a 1% false-positive rate at a nominal 5%, so intervals were far too wide. Default 10,000 resamples with a fixed, reported seed. Percentile intervals by default, BCa as an option.
- **Small samples.** Below 60 paired cases (constant `stats.SmallN`, set from the M0 calibration: the percentile bootstrap's null false-positive rate is about 7% at n=30 and 5.6% at n=60), the interval comes from inverting an exact paired sign-flip permutation test instead of the bootstrap, and the output says so.
- **Binary outcomes.** With one trial per case, exact McNemar test plus a bootstrap interval on the paired pass-rate difference. With more than one trial, per-case pass rates are treated as continuous scores and go through the bootstrap.
- **Verdict rule.** For each gated delta, with interval `[lo, hi]` at the policy's confidence and `m = min_effect`:
  - `regressed` if `hi < 0` (the interval excludes zero on the bad side).
  - `improved` if `lo > 0`.
  - `no_meaningful_change` if `-m < lo` and `hi < m` (the interval sits entirely inside the indifference zone; this is an equivalence test).
  - `inconclusive` otherwise (the interval straddles `±m` and includes zero).
  
  A regression smaller than `m` is still reported as `regressed`, with a `below_min_effect` flag. The flag is set only when the whole interval lies inside `(-m, 0)`: if the interval reaches past `-m`, the regression may be large and is treated as a full regression. When the data are too few for any interval (for example 4 cases, where no sign-flip outcome is rare enough), the bounds are infinite and the verdict is `inconclusive`. `gate.on_small_regression` decides whether it gates (default `warn`). There is no post-hoc power calculation: power computed from the observed variance is a restatement of the p-value and adds no information.
- **Multiple comparisons.** Bonferroni-adjusted intervals across the *gating family*: `gate.scorers` × (overall + each value of `gate.slices`). With k members, each member's interval uses confidence `1 - (1 - confidence)/k`, and the verdict rule is applied to that interval. Holm was the first choice, but it adjusts p-values while verdicts come from intervals, so a Holm verdict could contradict the displayed interval. For families of 2 to 10 the power difference is small. All other scorer and slice results are reported at the unadjusted confidence and labeled exploratory. The output lists the family. Keeping the family small is deliberate: correcting across every tag would wipe out the power to catch slice regressions, which is the point of Problem 2.
- **Effect size.** Report the mean delta, the interval and Cohen's d_z (mean paired delta divided by the SD of paired deltas). Never a bare p-value.
- **Planning.** `unnoise plan`, and the hint attached to every `inconclusive` verdict, use the observed variance to compute how many cases are needed for the standard error to fall to `min_effect / (z + 1.28)`: `cases_needed = ceil(n · (SE / (min_effect/(z+1.28)))²)`. At that size there is 80% power to reach `no_meaningful_change` when the true change is 0 (both interval ends must fit inside ±`min_effect`, which needs 1.28 = z₀.₉₀, not 0.84) and about 90% power to detect a true change of `min_effect`. The M5 planning calibration confirms it: 81% at zero, at most 3.5% `no_meaningful_change` at ±`min_effect`. Gating-family rows use their Bonferroni-adjusted z. `plan` also splits the variance into between-case and within-case trial parts to show cases needed for 1, 2, 3 and 5 trials. This uses the observed variance, not the observed effect. Power belongs here, before the run, not in the verdict.
- **Agentic metrics.** `pass@k` uses the unbiased estimator from Chen et al. (2021) when n trials ≥ k. `pass^k` (all k trials pass) uses the analogous unbiased estimator `C(c, k) / C(n, k)`.
- **Flakiness.** Per-case between-trial variance and pass-rate instability across *trials* (generations), with judge noise averaged out per output first. Cases are ranked, with a configurable cutoff.
- **Judge reliability.** Krippendorff's alpha (interval metric) across repeated judgments of the same `output_id`, plus self-consistency of ordinal scores. Report which scorers are too noisy to gate on. Requires runs with more than one judgment per output; otherwise `judge-check` exits 2 with an explanation.
- **Determinism.** On a given platform, the same inputs, policy and seed always produce byte-identical output. Across platforms, output is identical after the documented rounding (6 significant digits in JSON; text, which is for people, shows 3 decimals for score-unit numbers and 2 for d_z). Bootstrap workers use per-worker seeded streams and reduce in a fixed order, and no output depends on map iteration order. Floating-point paths that matter for reproducibility avoid compiler-fused multiply-add (FMA) differences between amd64 and arm64 by using explicit conversions.

### 6.4 Policy file (`.unnoise.yaml`)

```yaml
confidence: 0.95
min_effect: 0.03            # smallest change worth caring about, in score units
pass_threshold: 0.5         # derives `pass` when a record omits it
errors: as_zero             # as_zero | exclude
gate:
  scorers: [correctness, tool_use]
  slices: [category]        # slices in the Holm-corrected gating family
  on_regression: fail       # fail | warn
  on_small_regression: warn # regression below min_effect: fail | warn | ignore
  on_inconclusive: warn     # fail | warn | ignore
  on_missing_cases: fail    # cases in base but absent from head: fail | warn | ignore
  max_cost_increase: 0.20   # optional; relative (+20%) increase in mean cost_usd per case, point estimate
report_slices: [category, difficulty]  # all slices shown, exploratory unless also in gate.slices
```

### 6.5 Exit codes

Same contract as unsuite.

| Code | Meaning |
|---|---|
| 0 | Clean: nothing the policy marks as `fail` |
| 1 | Look at this: a gated finding whose policy is `fail` (regression, small regression, inconclusive, missing cases, cost increase) |
| 2 | The command itself failed (bad input, schema error, missing files) |

A gated scorer or slice dimension that appears nowhere in the input is a usage error (exit 2, listing the available names), so a typo cannot silently gate nothing. `compare` applies the default policy: it exits 1 when a gating-family member is `regressed` (and not `below_min_effect`) or cases are missing from head. `gate` makes every rule configurable through the policy file.

### 6.6 Output formats

- Text (default), readable and compact.
- Stable JSON with a published schema (`unnoise compare --json`).
- Compact summary for agents: one line on green, only the failing scorer, slice, delta and interval on red. For `inconclusive`, the hint says how many more trials or cases to *add* and to re-analyze together with the existing records. It never suggests a fresh re-run: re-running until green inflates the false-positive rate, which is the habit this tool exists to break.
- Markdown for PR comments.
- GitHub Action that posts the markdown and sets the status (see 6.9).

### 6.7 Adapters and emitters

| Source | Approach | Priority |
|---|---|---|
| Native `unnoise/v1` JSONL | Direct | P0 |
| Go (`go test`) | `unnoise/emit` Go package: `emit.Record(t, …)` writes JSONL. Works under any Go eval library | P0 |
| Intended | Reads Intended's `ndjson` event stream (`intended --reporter ndjson=FILE`) directly; no Intended changes. Each intent gets a pass-only `pass` scorer, and `t.metric('score.<name>', v)` becomes scorer `<name>` (see `docs/emit.md`) | P0 |
| Evalite / vitest-evals | TS emitter package `@unnoise/unnoise`, plus an adapter for exported results | P1 |
| promptfoo JSON output | Adapter | P1 |
| Generic CSV | Column mapping in config | P2 |

A runner that can emit one JSON line per score is supported on day one. The adapters are conveniences, not requirements.

### 6.8 Agent support

- `docs/agents.md`: a snippet to paste into `AGENTS.md` (same pattern as unsuite).
- Stable IDs for comparisons, scorers and slices, so a failure can be rerun or inspected exactly.
- MCP server (P2): `compare`, `get_verdict`, `list_flaky`.

### 6.9 CI workflow and the base run

`gate` needs a base run, and where it comes from changes what the comparison means. The GitHub Action supports two modes:

- **Same-job (recommended when budget allows).** The workflow runs the eval suite on the merge base and on head in the same job, then gates. Both runs see the same provider-side model version, so API drift cannot show up as a regression.
- **Cached base.** The Action downloads the latest base-branch results artifact (uploaded by a workflow on the default branch) and gates against it. The output shows the base run's age and `model` / `commit` metadata, and warns when the base is older than a configurable limit (default 7 days) or its `model` differs from head's.

If no base run is found, the Action exits 2 with instructions, rather than passing.

## 7. Non-functional requirements

- **Correctness over features.** Stats code is the product. See section 9.
- **Speed.** Comparing two runs of 5,000 records finishes in under 2 seconds on a laptop.
- **Zero runtime dependencies beyond the Go standard library** for the core `stats` package. CLI dependencies are minimal.
- **Offline.** No network access, no telemetry.
- **Portable.** Linux, macOS, Windows. A single static binary. `go install` works.
- **Stable.** Semantic versioning for the CLI, the schema and the JSON output, each versioned separately.

## 8. Architecture

```
cmd/unnoise/          CLI entry point
internal/ingest/       parsers and adapters → normalized records
internal/pair/         pairing, unpaired reporting
stats/                 public package: bootstrap, McNemar, Holm, power,
                       alpha, pass@k. Importable without the CLI
internal/policy/       .unnoise.yaml loading and verdict logic
internal/report/       text, JSON, compact, markdown renderers
emit/                  public Go package for emitting records from tests
packages/unnoise/      @unnoise/unnoise (TypeScript)
testdata/              golden inputs and outputs, reference-stat fixtures
docs/                  tutorial, how-to, CLI reference, explanation, schema
```

The pipeline is **ingest → validate → pair → analyze → verdict → render.** Each stage is a pure function over typed data, so it can be golden-tested, as in unsuite's analyze → plan → migrate.

## 9. Validation plan

Correctness is the credibility of the project.

1. **Reference tests.** For fixed inputs, results match SciPy and R (`boot`, `exact2x2`, `irr`) within stated tolerance, and paired intervals agree with evalstats on the same data where methods coincide. Fixtures are committed with the script that generated them.
2. **Calibration simulations.** On null data (no true difference), the `regressed` + `improved` rate stays at or below the nominal level at several sample sizes, including below and above `stats.SmallN`. Interval coverage is checked directly. The simulation lives in the repo and runs in CI nightly.
3. **Equivalence and planning simulations.** With a true delta of 0, `no_meaningful_change` is reached at the case count `unnoise plan` predicts, at the predicted rate. With a true delta of ±`min_effect`, `no_meaningful_change` is returned at or below the nominal error rate.
4. **Property tests.** Pairing is symmetric under base/head swap with negated deltas. Results are invariant to record order. Seeds fully determine output. Errored records never make a run look better under `errors: as_zero`.
5. **Cross-platform determinism.** CI runs the golden comparisons on linux/amd64 and darwin/arm64 and diffs the rounded output.
6. **Golden-file tests** for every renderer and exit code.

## 10. Launch demo (the README centerpiece)

Two scenarios, each run through a fixed-threshold gate (average ≥ 0.80) and through unnoise with the example policy (`min_effect: 0.03`):

> **Scenario 1: noise.** A prompt tweak changes the average score from 0.816 to 0.786 on 60 cases. The fixed-threshold gate fails the build. unnoise reports "inconclusive, delta −0.030, 95% CI [−0.071, +0.010]: this suite cannot tell a 0.03 change from noise; need about 308 cases total," and the build passes with a warning. The fixed gate's red build was noise, and unnoise says honestly that a green build would have meant nothing either.
>
> **Scenario 2: a hidden regression.** On a 200-case suite, a change drops the 12-case `refunds` category from 0.915 to 0.595. The overall average moves from 0.841 to 0.822, so the fixed-threshold gate passes. unnoise calls the overall change inconclusive, reports a regression of −0.32 in the `refunds` slice (interval [−0.363, −0.278], Bonferroni-adjusted across the 5-member gating family), and fails the build.

Same data, both gates, both outputs side by side. This is what gets shared.

Both datasets are generated by a committed script (`examples/demo/gen.go`) with a fixed seed. The README numbers are produced by running unnoise on that output and are golden-tested, so the demo can never drift from what the tool actually says.

## 11. Milestones

| Milestone | Scope | Done when |
|---|---|---|
| M0 — Schema and stats core | `unnoise/v1` schema (including `output_id` and error rules), `stats` package (bootstrap, sign-flip permutation, McNemar, Holm, equivalence verdict rule), reference tests | Matches SciPy/R fixtures; null calibration passes |
| M1 — `compare` | Ingest, pairing, error and missing-case handling, verdicts, `--explain`, text and JSON output, exit codes | Both demo scenarios reproduce from `examples/demo/gen.go` |
| M2 — `gate` and policy | `.unnoise.yaml`, gating family, markdown output, GitHub Action with same-job and cached-base modes | Works in a real CI pipeline in both modes |
| M3 — Emitters | Go `emit` package, Intended reporter, `@unnoise/unnoise` | End-to-end from Intended and a Go eval suite |
| M4 — `flaky` and `judge-check` | Instability ranking, Krippendorff's alpha over `output_id` | Validated on simulated and real runs |
| M5 — `plan`, docs, launch | Sample-size planning, full docs set, sample data for the tutorial, calibration and cross-platform CI, launch post | v0.1.0 tagged |
| Later | evalite and promptfoo adapters, MCP server, BCa intervals, cost/latency Pareto view | |

## 12. Success metrics

Honest targets for a niche open-source tool:

- Calibration holds: false-positive rate within nominal at all tested sizes (hard requirement, not a stretch).
- Docs: a new user goes from install to first verdict in under 5 minutes, using sample base/head files shipped in `examples/`.
- Integrations: at least two real runner integrations working end to end by v0.1.
- Adoption signals within 3 months of launch: at least one external project using it in CI, and at least one external issue or PR.
- Visibility: the launch demo posted to Go, TypeScript and LLM-engineering communities, tracked by traffic to the docs site.

Stars are a lagging, partly luck-driven metric, so they are not a goal.

## 13. Risks and mitigations

| Risk | Mitigation |
|---|---|
| Incumbents add the same feature (Braintrust, promptfoo, Langfuse has an open request) | Stay runner-agnostic and local-first. Ship the rigorous version of the stats and the shared schema |
| Python tools already cover the core stats (evalstats, evalproof, agent-eval; see 2.1) | Don't compete on breadth. Compete on Go-native, single binary, interpretation-only, shared schema. Credit and cross-check against evalstats rather than claiming novelty |
| Stats bugs destroy trust | Section 9 validation is a release gate. Publish the methodology |
| Needs emitters before it's useful | Native JSONL is trivial to emit. Ship the Go and TS emitters at M3, not later |
| Small-sample bootstrap is unreliable | Below `stats.SmallN`, use the exact sign-flip permutation interval (6.3) and say so in the output. Calibration simulations cover both sides of the cutoff |
| Users don't understand `inconclusive` | `--explain` flag and a docs page built around it. The README demo leads with it |
| Users re-run until green | Compact output suggests adding trials, not re-running. The Explanation docs cover why re-running inflates false positives |
| Base run is stale or from a different model version | Same-job mode in the GitHub Action; age and metadata warnings in cached-base mode (6.9) |
| Schema fragmentation | Version it, document it, accept unknown fields, keep it small |
| Name claimed by someone else before launch | Register unnoise.dev, the GitHub org and the npm scope now |

## 14. Open questions

1. **Intended integration surface.** Resolved in M3: Intended has no custom-reporter hook, so unnoise reads its versioned `ndjson` event stream. Scores attach through `t.metric('score.<name>', value)`.
2. **Evalite and vitest-evals result formats.** Verify what each exports before committing to adapters.
3. **Competitive check.** Resolved 2026-12-17, see 2.1. Remaining sub-question: before launch, reread the evalstats paper's decision trees and align defaults with them, or document why unnoise differs.
4. **Score normalization.** Some judges emit ordinal (1–5) or pairwise scores. Decide whether v1 accepts only normalized [0, 1] or supports ordinal natively.
5. **Pairwise-preference evals.** Common for judge-based comparison. Probably a v2 feature (Bradley-Terry), but check demand.
6. **Default tolerance.** What `min_effect` ships by default? Too tight makes everything `inconclusive`. Too loose hides regressions. Tune from real suites during M2.
7. **Name.** Resolved: unnoise. Still to do: register the domain, GitHub org and npm scope before M0 starts.
8. **`stats.SmallN` cutoff.** Resolved in M0: 60. Revisit if BCa intervals (Later) close the bootstrap's small-n undercoverage.

## 15. Documentation plan (Diátaxis, as in unsuite)

- **Tutorial:** one suite, two runs, first verdict.
- **How-to:** gate a PR (same-job and cached-base), compare prompt variants, find flaky cases, check judge reliability, plan case and trial counts, emit from Go and from Intended.
- **CLI reference:** flags, policy file, exit codes, JSON fields.
- **Explanation:** why fixed thresholds mislead, how the bootstrap pairs cases, how the verdict rule works and what `inconclusive` means, why only the gating family is corrected for multiple comparisons, why re-running until green is a trap, how errors are counted, what the tool refuses to conclude.
- **Schema docs:** `unnoise/v1` and the output schemas.
- **Agent snippet:** paste-in section for `AGENTS.md`.
