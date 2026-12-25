# Plan case and trial counts

`unnoise plan` answers "how big does my eval suite need to be?" before you rely on it. Feed it a pilot comparison:

- a real base and head, if you have them, or
- the same configuration run twice (an A/A pilot), which measures pure noise. This is usually the better pilot: it is cheap and tells you what the suite can resolve.

```sh
unnoise plan noise/base.jsonl noise/head.jsonl
```
<!-- output (exit 0) -->
```text
plan: base=scenario1-base head=scenario1-head errors=as_zero min_effect=0.03 confidence=0.95
family: size=1 members=[demo/correctness/overall]
id                        n   trials/case  repeated_cases  confidence  scope   detects  cases@T=1  cases@T=2  cases@T=3  cases@T=5
demo/correctness/overall  60  1/1          0               0.95        family  0.069    308        -          -          -
demo/correctness/overall: no case has repeated trials on both sides; within-case variance is unknown, so only T=1 is available.
```

`detects` is the smallest true change the pilot's own cases detect about 90% of the time (less often with fewer than about 20 cases, which also misjudge their own noise). Here 60 cases can miss a drop of 0.05. `none` means not even a change from 0 to 1, and `-` means there are too few cases, or graded scores with no variance, to say.

`cases@T=1` is the number of cases needed, at one trial each, for an interval tight enough to settle the question at your `min_effect`. At that size:

- when nothing changed, the verdict is `no_meaningful_change` about 80% of the time, or more for pass/fail scores;
- when the true change is `min_effect`, it is detected about 90% of the time.

Pass/fail scores need more cases than graded scores with the same spread, because a pass rate only moves by flipping cases, and flips add noise. That is why a pilot where every case passes both times can still ask for hundreds of cases.

This is the same number as the hint on an `inconclusive` row. Gating-family rows use their corrected confidence, so gating on more slices needs more cases.

## Trials versus cases

A case's score varies for two reasons: cases differ from each other, and the same case scores differently from one trial (generation) to the next. Extra trials only reduce the second part. When the pilot has repeated trials on both sides (`trial` 0, 1, 2, ...), `plan` splits the variance and fills `cases@T=2`, `T=3` and `T=5`. Compare the columns:

- If more trials barely lower the case count, cases differ much more than trials do. Add cases.
- If they lower it a lot, the system is noisy from one generation to the next, and trials are a cheap way to tighten the comparison.

Without repeated trials, only `T=1` is shown, as in the example above.

## Then

Grow the suite to the planned size, and keep it: compare future changes against it with `unnoise gate`. If a later result is still `inconclusive`, its row says how many cases in total would settle it. Add cases up to that total and analyze everything together; never re-run until green. See [the explanation](explanation.md#why-re-running-until-green-is-a-trap).
