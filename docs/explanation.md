# How unnoise decides

This page explains the reasoning behind unnoise's output: why it refuses to answer some questions, and why its answers can be trusted when it does.

## Why fixed thresholds mislead

A rule like "the average score must stay at or above 0.80" fails in three ways:

1. **It mistakes noise for change.** LLM outputs and LLM judges are random. Score the same system twice and the average moves. On a 60-case suite, a 0.03 swing is routine, and a fixed threshold turns it into a red build.
2. **It hides real regressions.** A change can break one category badly while the overall average barely moves. The [README's scenario 2](../README.md#scenario-2-a-hidden-regression) drops refunds by 0.32 while the average moves by 0.019, and the threshold passes.
3. **It cannot say "I don't know".** A passing threshold looks like evidence that nothing changed, even when the suite is far too small to tell.

## Pairing

unnoise compares each case with itself: the delta for a case is its head score minus its base score. Easy cases score high in both runs and hard cases score low in both, so pairing removes that case-to-case spread from the noise. The same data gives a much narrower interval than comparing two averages.

Each case contributes one number: its mean over trials (fresh generations), after averaging repeated judgments of each output. Repeating trials makes a case's mean more precise, but it does not create new cases, so 3 trials of 60 cases still count as 60 cases. Counting them as 180 would make unnoise overconfident.

## Intervals

- **60 or more cases:** a paired bootstrap. Resample cases with replacement 10,000 times (fixed seed) and take the middle 95% of the resampled mean deltas.
- **Fewer than 60:** a sign-flip permutation interval, exact up to 16 cases (every one of the 2^n sign patterns) and from 10,000 random sign flips above that. If the change made no difference, each case's delta is as likely to be positive as negative. The interval collects every shift that this test does not reject. The output says `sign_flip` when this method is used.

The cutoff of 60 comes from simulation. On data with no true difference, the bootstrap's false-positive rate was about 7% at 30 cases (nominal 5%) and 5.6% at 60, while the sign-flip interval holds its level at every size. These calibration simulations run nightly.

## The verdict rule

With interval `[lo, hi]` and `m = min_effect`, the smallest change worth caring about:

| Verdict | When | Meaning |
|---|---|---|
| `regressed` | `hi < 0` | Head is worse, beyond reasonable doubt |
| `improved` | `lo > 0` | Head is better |
| `no_meaningful_change` | `-m < lo` and `hi < m`, with enough cases (below) | Any change is smaller than `m` in both directions. This is an equivalence test: it is evidence of no meaningful change, not just a lack of evidence of change |
| `inconclusive` | otherwise | The data cannot tell a meaningful change from no meaningful change |

A regression whose whole interval lies between `-m` and 0 is real but small. It is reported as `regressed` with `below_min_effect`, and the policy's `on_small_regression` decides whether it gates (by default it warns).

### Why a few passing cases are not an all-clear

When every case passes in both runs, the interval is `[0, 0]`: there is no noise to see. But if a change broke 3% of cases, 6 cases would miss it 83% of the time. So for pass/fail scores, `no_meaningful_change` also needs enough cases that a change of `min_effect` would have shown: at least as much noise is assumed as that change would cause by flipping cases. When nothing changed at all, that takes 125 cases at a `min_effect` of 0.03, or 35 at 0.1. Repeated trials lower it, and gating on more slices raises it. With fewer, the verdict is `inconclusive`.

Graded scores have no such check: a judge that gives every case the same score in both runs still gets `no_meaningful_change`.

### What `inconclusive` means

`inconclusive` is the verdict most tools lack, and the most useful one. It says the suite is too small or too noisy to answer the question at the `min_effect` you chose. Every `inconclusive` row says the smallest change the suite can detect (about 90% of the time), and how many cases in total would settle the question at your `min_effect`: enough for about 90% power to detect a true change of `min_effect`, and at least 80% power to reach `no_meaningful_change` when nothing changed (checked by a calibration simulation). Both numbers come from how noisy the cases are, never from the observed delta: a lead that is not yet conclusive is usually exaggerated, so planning around it would ask for too few cases. If your `min_effect` is smaller than any change you care about, set a larger one. [`unnoise plan`](planning.md) computes the same thing up front, and shows how extra trials trade off against extra cases.

## Why re-running until green is a trap

When a result is `inconclusive` or `regressed`, it is tempting to run the eval again and keep the run that passes. Each run is another chance for noise to look like a pass: run five times and keep the best, and a 5% false-alarm rate becomes a much higher false-pass rate. unnoise never suggests re-running. It suggests **adding cases and analyzing them together with the existing ones**, which makes the interval narrower without giving noise extra chances.

## The gating family

Checking several things at once makes false alarms more likely: with five independent checks at 95% confidence, a false alarm somewhere happens about 23% of the time. So the rows that can fail a build (the *gating family*: `gate.scorers` × the overall row and each value of `gate.slices`) each use a wider interval, at confidence `1 - (1 - confidence)/k` for `k` rows (Bonferroni). With five rows at 95%, each row uses 99%.

Every other row is reported at plain 95% confidence and labeled exploratory. Exploratory rows never fail a build. Correcting across every tag in the suite would wipe out the power to catch the category regressions that gating on slices exists to catch, so keep the family small and name only the slices you would block a release on.

## Errors

An errored record (a crash, a timeout, a judge that did not answer) is never silently dropped. With `errors: as_zero` (the default) it scores 0, so a head run that crashes on hard cases cannot look better than one that tries and fails. With `errors: exclude` errored records are left out of the statistics, and an increase in errors is reported as its own finding. Errored is not missing: a case is missing only when head has no record for it at all, which `on_missing_cases` gates.

`judge-check` is the exception: an errored judgment is always left out, because it is a missing value, not a disagreement. See [reliability](reliability.md).

## What unnoise refuses to conclude

- **No bare p-values.** Every result is an effect size with an interval: the mean delta, its confidence interval and Cohen's d_z.
- **No post-hoc power.** Power computed from the observed result just restates the p-value. unnoise computes sample sizes from variance, before the decision, not to explain a result away.
- **No "nothing changed" from a small suite.** A passing gate with an `inconclusive` row is labeled as such.
- **No judge accuracy.** `judge-check` measures consistency. A judge that is consistently wrong passes it.
- **No causal claims about why.** unnoise says *whether* scores changed and *where*, not why.

## How unnoise differs from evalstats

[evalstats](https://github.com/ianarawjo/evalstats) (Arawjo, arXiv 2609.35815) chooses methods from a Monte Carlo study of small-sample eval data. We compared its decision trees with unnoise's defaults:

| Situation | evalstats default | unnoise | Why |
|---|---|---|---|
| Paired continuous deltas | Logit-t interval (conservative: smooth bootstrap) | Percentile bootstrap from 60 cases; sign-flip permutation interval below | Both are calibrated in unnoise's own null simulations: the false-positive rate measured 0.4% to 5.9% against a nominal 5%, within simulation error, for continuous and discrete scores. The sign-flip interval makes no distributional assumption, which suits small suites. Logit-t is a candidate for a later release |
| Paired binary outcomes | Bonett-Price adjusted Wald interval | Exact McNemar test with a bootstrap or sign-flip interval | Same calibration result. unnoise keeps one interval machinery for every score type, so binary and continuous rows behave the same |
| Likert or discrete scores | Bayesian NIG | The same as continuous scores | Discrete data was part of the calibration grid; the intervals were conservative (false-positive rate 0.4% to 4.1%) |
| Simultaneous intervals for a family | Šidák | Bonferroni | Šidák is marginally narrower (per-row confidence 98.98% instead of 99.0% for five rows at 95%) but assumes independence or positive dependence. Bonferroni holds under any dependence, and the overall row and its slices are built from the same cases |
| Single binary test | McNemar mid-p | Exact McNemar | Exact is conservative; unnoise's verdicts come from intervals, not this p-value |

evalstats also offers PPI correction of judge bias using human labels. unnoise does not: it measures judge consistency, which needs no labels but cannot detect a consistently biased judge. The two tools are complementary.
