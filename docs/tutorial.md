# Tutorial: your first verdict

You will compare two eval runs, read an `inconclusive` verdict, find a regression hidden in one category, and gate on it the way CI would. It takes about five minutes.

## 1. Install and get the sample runs

```sh
go install unnoise.dev/cmd/unnoise@latest
git clone https://github.com/unnoise-dev/unnoise
cd unnoise/examples/quickstart
```

`noise/` and `regression/` each hold a base run and a head run of a support-ticket eval: one line per score, in the `unnoise/v1` format.

```sh
head -n 1 noise/base.jsonl
```

Each record names the suite, the case, the scorer and the score, plus tags such as `category:refunds` that unnoise can slice by.

## 2. Compare two runs

The head run's average is 0.03 lower than the base run's. Is that real?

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

Read the row from left to right:

- `n` is the number of cases present in both runs. unnoise compares each case with itself (a paired comparison), which removes the difference between easy and hard cases from the noise.
- `delta` is the mean change per case, and `interval` is the 95% confidence interval for it.
- The verdict is `inconclusive`: the interval contains zero, but it also reaches past -0.03, the smallest change worth caring about (`min_effect`). These 60 cases cannot tell a real 0.03 drop from noise.
- The note says what these cases can detect (a change of about 0.069), and how many it takes to detect 0.03. Add cases and analyze them together with these. Do not re-run the same cases until the result looks better: that turns noise into false conclusions.

`inconclusive` warns but does not fail, so the exit code is 0.

## 3. Find a regression the average hides

```sh
unnoise compare regression/base.jsonl regression/head.jsonl
```
<!-- output (exit 1) -->
```text
compare: base=scenario2-base head=scenario2-head seed=0 confidence=0.95 min_effect=0.03
gating family: size=1 members=[demo/correctness/overall] adjusted confidence=0.95
id                                 n    method     delta   interval          d_z    verdict               scope  notes
demo/correctness/overall           200  bootstrap  -0.019  [-0.035, -0.004]  -0.17  regressed             family
demo/correctness/category=billing  63   bootstrap  -0.007  [-0.029, +0.015]  -0.08  no_meaningful_change  exploratory
demo/correctness/category=orders   63   bootstrap  -0.005  [-0.027, +0.017]  -0.06  no_meaningful_change  exploratory
demo/correctness/category=refunds  12   sign_flip  -0.320  [-0.350, -0.290]  -6.91  regressed             exploratory
demo/correctness/category=support  62   bootstrap  +0.014  [-0.006, +0.033]  +0.17  inconclusive          exploratory  62 cases can detect changes of about 0.034 or more; detecting 0.03 (min_effect) needs about 76 in total

exit reasons:
  fail: regression demo/correctness/overall

result: fail (1 regression)
```

Without a policy, only the overall row gates, at plain 95% confidence. It regressed: the average case lost 0.019, and the interval reaches -0.035, so the drop may be bigger than the 0.03 you care about. The category rows show where it came from: `category=refunds` dropped by about 0.32 while the other categories barely moved. Those rows are *exploratory*: they explain, but never fail a build.

To gate on categories, name them:

```sh
unnoise compare --slices category regression/base.jsonl regression/head.jsonl
```
<!-- output (exit 1) -->
```text
compare: base=scenario2-base head=scenario2-head seed=0 confidence=0.95 min_effect=0.03
gating family: size=5 members=[demo/correctness/overall, demo/correctness/category=billing, demo/correctness/category=orders, demo/correctness/category=refunds, demo/correctness/category=support] adjusted confidence=0.99
id                                 n    method     delta   interval          d_z    verdict       scope   notes
demo/correctness/overall           200  bootstrap  -0.019  [-0.041, +0.001]  -0.17  inconclusive  family  200 cases can detect changes of about 0.031 or more; detecting 0.03 (min_effect) needs about 216 in total
demo/correctness/category=billing  63   bootstrap  -0.007  [-0.035, +0.022]  -0.08  inconclusive  family  63 cases can detect changes of about 0.044 or more; detecting 0.03 (min_effect) needs about 131 in total
demo/correctness/category=orders   63   bootstrap  -0.005  [-0.034, +0.024]  -0.06  inconclusive  family  63 cases can detect changes of about 0.045 or more; detecting 0.03 (min_effect) needs about 136 in total
demo/correctness/category=refunds  12   sign_flip  -0.320  [-0.363, -0.278]  -6.91  regressed     family
demo/correctness/category=support  62   bootstrap  +0.014  [-0.012, +0.040]  +0.17  inconclusive  family  62 cases can detect changes of about 0.04 or more; detecting 0.03 (min_effect) needs about 108 in total

exit reasons:
  warn: inconclusive demo/correctness/overall
  warn: inconclusive demo/correctness/category=billing
  warn: inconclusive demo/correctness/category=orders
  fail: regression demo/correctness/category=refunds
  warn: inconclusive demo/correctness/category=support

result: fail (1 regression, 4 warnings)
```

Now the overall row and each category form the *gating family*. Checking five things at once makes a false alarm about five times as likely, so each row's interval is widened to 99% confidence. That costs precision: the overall row is now `inconclusive`. But the refunds regression is still far from zero, so the result is `fail`, the exit code is 1, and the finding names the category to look at.

## 4. Gate like CI does

In CI, the policy lives in a file, so every run uses the same rules. `policy.yaml` gates on the `correctness` scorer and the `category` slices, and does not warn on `inconclusive` rows:

```sh
unnoise gate --policy policy.yaml regression/base.jsonl regression/head.jsonl
```
<!-- output (exit 1) -->
```text
unnoise: fail (5 rows, family 5, 1 failure)
fail: demo/correctness/category=refunds regression n=12 delta=-0.320 interval=[-0.363, -0.278]
```

`gate` prints compact output: one line when everything is fine, otherwise one line per finding. Call your file `.unnoise.yaml` and unnoise finds it without `--policy`.

## Next

- Gate pull requests with the [GitHub Action](github-action.md).
- Emit results from your own runner: [Go, Intended or JavaScript](emit.md), or write the [JSONL](schema.md) yourself.
- Find out how many cases you need with [`unnoise plan`](planning.md).
- Understand the [verdict rule](explanation.md#the-verdict-rule).
