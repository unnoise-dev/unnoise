# Flaky cases and judge reliability

Two kinds of noise hide inside an eval run:

- **Trial noise.** Ask the model the same question again and the answer changes. Record each fresh generation as a separate `trial` of the case.
- **Judge noise.** Ask the judge to score the same answer again and the score changes. Record each repeated scoring as a separate `judgment` of the same `output_id`.

The schema keeps the two apart, so neither is mistaken for the other: `flaky` averages judgments per output before it looks at trials, and `judge-check` looks only at judgments.

## `unnoise flaky RUN...`

This finds cases whose scores move between trials. For each case with at least 2 trials:

| Column | Meaning |
|---|---|
| `sd` | Sample SD of the trial scores. Each trial score is the mean of that trial's judgments |
| `pass_rate` | Share of trials that pass. A trial passes if its mean `pass` is at least 0.5, or, without `pass`, if its mean score is at least `pass_threshold` |
| `errors` | Errored records in the case. Under `errors: as_zero` an error scores 0, so a case can look flaky because of errors; this column shows when that is the cause |
| `flaky` | The trials both pass and fail, or `sd` is at least `--min-sd` (default 0.1) |

Cases are ranked by `sd`. `--top` (default 20) limits the list, and the summary always counts every case. `flaky` is informational and exits 0. It exits 2 when no case has repeated trials.

A flaky case is not necessarily a bad case. It is one where a single run says little about it, so its contribution to `compare` has wide error bars. Keep flaky cases if they matter, and add trials or cases to tighten the comparison.

## `unnoise judge-check RUN...`

This measures how **consistently** a judge scores the same output. It does not measure whether the judge is **right**: a judge that always gives the same wrong score is perfectly consistent. To check accuracy, compare the judge with human labels; unnoise does not do that.

For each scorer, the units are outputs with at least 2 non-error judgments.

| Column | Meaning |
|---|---|
| `alpha` | Krippendorff's alpha, interval metric: 1 minus within-output disagreement over total disagreement. 1 is perfect agreement, 0 is no better than chance |
| `interval` | 95% bootstrap interval for alpha, resampling outputs (10,000 resamples, fixed seed) |
| `agreement` | Share of judgment pairs on the same output with identical scores, the self-consistency of ordinal (rubric) scores |
| `mean_sd` | Mean SD of judgments within an output, in score units |
| `status` | `reliable` (α ≥ 0.8), `tentative` (0.667 ≤ α < 0.8), `unreliable` (α < 0.667), or `no_variation` (every judgment identical, so alpha is undefined). These are Krippendorff's conventional thresholds |

Errored judgments, such as a judge reply that is not a number, are always left out and counted. An error is a missing judgment, not a disagreement, so `--errors` does not apply here. In the committed real run (`testdata/realrun`), counting 2 errors out of 270 judgments as zeros would move alpha from 0.85 to 0.50.

Alpha depends on how much the outputs really differ. A judge that scores outputs which are all good (true variance near zero) gets a low alpha even when its noise is small, because there is little real signal for it to agree on. Read `mean_sd` next to `alpha`: a small `mean_sd` with a low `alpha` usually means a narrow range of outputs, not an erratic judge.

Exit codes: 0 normally. 1 when a scorer listed in the policy file's `gate.scorers` is `unreliable`, so CI can refuse to gate on a judge too noisy to trust. 2 when no output has repeated judgments.

## Recording trials and judgments

```jsonl
{"schema":"unnoise/v1","run_id":"r","suite":"qa","case_id":"q1","trial":0,"judgment":0,"scorer":"quality","score":0.8}
{"schema":"unnoise/v1","run_id":"r","suite":"qa","case_id":"q1","trial":0,"judgment":1,"scorer":"quality","score":0.7}
{"schema":"unnoise/v1","run_id":"r","suite":"qa","case_id":"q1","trial":1,"judgment":0,"scorer":"quality","score":0.4}
```

`output_id` defaults to `case_id/trial`, so judgments of one trial share it automatically. `examples/realrun` records a real run this way with the `claude` CLI: 30 prompts, 3 trials each, 3 judgments per answer.
