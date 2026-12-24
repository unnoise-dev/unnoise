# unnoise

**Did my change make this LLM or agent system better, or is that noise?**

A moved average does not tell you whether a change is real. unnoise reads results from any runner, compares two runs with paired statistics, flags flaky cases and noisy judges, and gates CI on *statistically meaningful* regressions instead of fixed thresholds.

One Go binary, one JSONL schema, no network, no telemetry.

## Why fixed thresholds fail

Two real-looking scenarios, each checked by a typical "average score must stay at or above 0.80" gate and by unnoise. The data comes from [`examples/quickstart`](examples/quickstart); the commands run from that directory of a clone, and every output below is checked against the real CLI in the test suite.

### Scenario 1: noise

A prompt tweak moves the average over 60 cases from 0.816 to 0.786. **The fixed gate fails the build.** unnoise says the suite is too small to tell:

```sh
unnoise compare noise/base.jsonl noise/head.jsonl
```
<!-- output (exit 0) -->
```text
compare: base=scenario1-base head=scenario1-head seed=0 confidence=0.95 min_effect=0.03
gating family: size=1 members=[demo/correctness/overall] adjusted confidence=0.95
id                        n   method     delta   interval          d_z    verdict       scope   notes
demo/correctness/overall  60  bootstrap  -0.030  [-0.071, +0.010]  -0.19  inconclusive  family  60 cases can detect changes of about 0.069 or more; detecting 0.03 (min_effect) needs about 308 in total

exit reasons:
  warn: inconclusive demo/correctness/overall

result: pass (1 warning)
```

The change is somewhere between -0.071 and +0.010. That includes zero and includes changes bigger than the 0.03 you care about, so the honest answer is *inconclusive*, with how many cases would settle it. The build passes with a warning instead of failing on noise. A green fixed gate would have meant just as little.

### Scenario 2: a hidden regression

On a 200-case suite, a change breaks refunds: that 12-case category drops from 0.915 to 0.595. The overall average only moves from 0.841 to 0.822, **so the fixed gate passes.** unnoise checks the categories you gate on, with the confidence level corrected for checking five things at once:

```sh
unnoise gate --policy policy.yaml regression/base.jsonl regression/head.jsonl
```
<!-- output (exit 1) -->
```text
unnoise: fail (5 rows, family 5, 1 failure)
fail: demo/correctness/category=refunds regression n=12 delta=-0.320 interval=[-0.363, -0.278]
```

Across the whole suite the change is too small to call at this confidence, but refunds regressed beyond any doubt, and the build fails.

## Install

```sh
go install unnoise.dev/cmd/unnoise@latest
```

Or download a binary from the [releases](https://github.com/unnoise-dev/unnoise/releases).

## Use it

Emit one JSON line per score from your eval runner ([schema](docs/schema.md)):

```json
{"schema":"unnoise/v1","run_id":"pr-42","suite":"support","case_id":"refund-17","scorer":"correctness","score":0.8,"tags":["category:refunds"]}
```

Then:

| Command | What it does |
|---|---|
| `unnoise compare BASE HEAD` | Paired comparison with a verdict per scorer and slice |
| `unnoise gate BASE HEAD` | The same analysis with a policy-driven exit code, for CI |
| `unnoise plan BASE HEAD` | How many cases (and trials) you need to resolve your `min_effect` |
| `unnoise flaky RUN` | Cases whose scores change from one trial to the next, plus pass@k |
| `unnoise judge-check RUN` | Whether an LLM judge scores the same output consistently |
| `unnoise ingest FILE...` | Validate and normalize results |

Every verdict is one of `improved`, `regressed`, `no_meaningful_change` or `inconclusive`, decided by where the confidence interval sits relative to your smallest change worth caring about (`min_effect`). `inconclusive` comes with the number of cases that would settle it, never advice to re-run until green.

Exit codes: 0 pass, 1 a gated finding failed, 2 usage or input error.

## Integrations

- **[promptfoo](https://www.promptfoo.dev):** `unnoise compare old.json new.json`, straight from `promptfoo eval -o` ([promptfoo](docs/promptfoo.md)). Newer than v0.1.0.
- **Any runner:** write `unnoise/v1` JSONL ([schema](docs/schema.md)).
- **Go:** `emit.Record(t, emit.Result{Scorer: "correctness", Score: s})` in your tests ([emit](docs/emit.md)).
- **[Intended](https://intendedjs.com):** `intended --reporter ndjson=run.ndjson`, then point unnoise at the file. Scores come from `t.metric('score.correctness', s)` ([emit](docs/emit.md#intended)).
- **JavaScript runners:** `@unnoise/unnoise` ([emit](docs/emit.md)).
- **GitHub Actions:** gate pull requests with a PR comment, in same-job or cached-base mode ([action](docs/github-action.md)).

## Docs

- [Tutorial](docs/tutorial.md): your first verdict in five minutes.
- How-to: [compare promptfoo runs](docs/promptfoo.md), [gate a PR](docs/github-action.md), [plan case and trial counts](docs/planning.md), [find flaky cases and check judges](docs/reliability.md), [emit results](docs/emit.md).
- Reference: [CLI and policy file](docs/cli.md), [schema](docs/schema.md).
- [Explanation](docs/explanation.md): why fixed thresholds mislead, how the verdict rule works, and what unnoise refuses to conclude.
- [For coding agents](docs/agents.md): a snippet for your `AGENTS.md`.

## Status

v0.1. The statistics are validated against SciPy, statsmodels and the `krippendorff` package, and null calibration runs nightly: on data with no true difference, the false-positive rate measured between 0.4% and 5.9% across every tested sample size and score type, against a nominal 5% (the excess is within simulation error).

MIT licensed.
