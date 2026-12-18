# unnoise for coding agents

Paste this section into your project's `AGENTS.md` (or `CLAUDE.md`) so coding agents read eval results the way unnoise means them.

````markdown
## Evals: read results with unnoise

Eval scores are noisy. Do not judge a change by comparing two averages.

- Compare runs with `unnoise compare --format compact BASE HEAD` (or `unnoise gate BASE HEAD`, which reads `.unnoise.yaml`). Exit 0 pass, 1 a gated finding failed, 2 usage or input error.
- Verdicts: `regressed`, `improved`, `no_meaningful_change`, `inconclusive`. Treat `inconclusive` as "not enough data", never as a pass or a fail.
- Never re-run an eval to get a better result. To resolve `inconclusive`, add cases (the output says how many) and analyze them together with the existing ones.
- A `regressed` row names the scorer and slice (for example `support/correctness/category=refunds`). Investigate that slice, not the overall average.
- For machine-readable results use `--json` (schema `unnoise/compare-v1`). Row `id`s are stable across runs.
- Before trusting an LLM-judge scorer, run `unnoise judge-check RUN`. Do not gate on a scorer marked `unreliable`.
- To size a suite, run `unnoise plan BASE HEAD` on a pilot pair of runs.
````

The rules mirror unnoise's own output: compact output never suggests re-running, and row ids are stable so an agent can track one finding across runs.
