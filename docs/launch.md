# Launch post (draft, not posted)

**Title:** Your eval gate is crying wolf. unnoise tells you when a score change is real.

---

Most teams gate LLM changes with a rule like "the average eval score must stay at or above 0.80". I built unnoise because that rule kept failing in two opposite ways.

**It fails builds on noise.** LLM outputs are random and so are LLM judges. On a 60-case suite, a prompt tweak moved the average from 0.816 to 0.786, and the gate went red. unnoise looks at the same data and says:

```text
demo/correctness/overall  60  bootstrap  -0.030  [-0.071, +0.010]  -0.19  inconclusive  family  60 cases can detect changes of about 0.069 or more; detecting 0.03 (min_effect) needs about 308 in total
```

The change could be anything from a 0.071 drop to a 0.010 gain. These 60 cases cannot tell a real 0.03 drop from noise. The tool says so, along with the smallest drop they can detect and how many cases 0.03 would take.

**It passes real regressions.** On a 200-case suite, a change broke refund handling: that 12-case category fell from 0.915 to 0.595. The overall average moved from 0.841 to 0.822, so the threshold gate passed. unnoise checks the categories you choose to gate on:

```text
fail: demo/correctness/category=refunds regression n=12 delta=-0.320 interval=[-0.363, -0.278]
```

## What it is

- A single Go binary that reads one JSON line per score from any eval runner, Go and Intended integrations included.
- Paired statistics: each case is compared with itself, using a bootstrap, or a sign-flip permutation interval below 60 cases.
- Four verdicts: `improved`, `regressed`, `no_meaningful_change` (an equivalence test, so "nothing changed" is an actual finding) and `inconclusive`, which comes with the number of cases that would settle it.
- A GitHub Action that comments on the PR and fails only on findings your policy marks as failures.
- `flaky` ranks unstable cases, and `judge-check` measures whether your LLM judge agrees with itself (Krippendorff's alpha).
- `plan` tells you how many cases and trials you need before you run anything.

It never suggests re-running until green. Re-running gives noise more chances to look like a pass, so unnoise asks for more cases instead.

## Why trust the statistics

The methods are checked against SciPy, statsmodels and the `krippendorff` package. Null calibration simulations run nightly: on data with no true difference, the false-positive rate measured between 0.4% and 5.9% across every tested sample size and score type, against a nominal 5% (the excess is within simulation error). The README's numbers are produced by the CLI in the test suite, so they cannot drift.

unnoise owes a lot to Evan Miller's "Adding Error Bars to Evals" and to the [evalstats](https://github.com/ianarawjo/evalstats) project. [How unnoise differs from evalstats](explanation.md#how-unnoise-differs-from-evalstats) explains where its defaults differ, and why.

**Try it:** `go install unnoise.dev/cmd/unnoise@latest`, then follow the five-minute [tutorial](tutorial.md).

---

Where to post: r/golang, r/LocalLLaMA, Hacker News (Show HN), the Go and LLM-engineering Discords and Slacks, and the Intended community.
