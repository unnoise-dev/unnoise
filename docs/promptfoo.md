# Compare promptfoo runs

unnoise reads [promptfoo](https://www.promptfoo.dev) output directly. Save two runs, then compare them:

```sh
npx promptfoo eval --no-cache -o old.json
# change a prompt, model or provider setting
npx promptfoo eval --no-cache -o new.json
unnoise compare old.json new.json
```

Both `.json` and `.jsonl` output work, and so does the summary that promptfoo's Node API returns, saved as JSON. Use `--no-cache`: a cached answer is the same answer again, not a second sample.

The importer is newer than v0.1.0. Until the next release, install it with `go install unnoise.dev/cmd/unnoise@main`.

## An example

[`examples/promptfoo`](../examples/promptfoo) routes 36 support tickets with an offline provider, so it needs no API key. The second run breaks refunds. From `examples/quickstart`, on the saved output:

```sh
unnoise gate --policy ../promptfoo/policy.yaml ../../testdata/promptfoo/base.json ../../testdata/promptfoo/head.json
```
<!-- output (exit 1) -->
```text
unnoise: fail (8 rows, family 4, 2 failures, 2 warnings); base: model=[ticket-router] config_hash=[1cda458dfe79]; head: model=[ticket-router] config_hash=[1cda458dfe79]
fail: promptfoo/pass/overall regression n=36 delta=-0.278 interval=[-0.474, -0.071]
warn: promptfoo/pass/category=account inconclusive n=12 delta=+0.000 interval=[+0.000, +0.000]; 12 cases can detect changes of about 0.6 or more; detecting 0.05 (min_effect) needs about 272 in total
fail: promptfoo/pass/category=refunds regression n=12 delta=-0.833 interval=[-1.000, -0.500]
warn: promptfoo/pass/category=shipping inconclusive n=12 delta=+0.000 interval=[+0.000, +0.000]; 12 cases can detect changes of about 0.6 or more; detecting 0.05 (min_effect) needs about 272 in total
```

## Gate on a category

Give each test a `metadata` category:

```yaml
tests:
  - description: refund for a late order
    vars: {question: "My order never arrived. Can I get my money back?"}
    metadata: {category: refunds}
    assert:
      - {type: llm-rubric, value: Offers a refund, metric: correctness}
```

Then name the scorers and the dimension in `.unnoise.yaml`:

```yaml
min_effect: 0.05
gate:
  scorers: [pass]
  slices: [category]
```

`pass` is the test's overall result. Each named `metric` is a scorer too. Without a `scorers` list every one of them is gated, which widens the intervals.

## Compare two prompts in one run

Each prompt and provider pair is its own run, named `<provider>#<column>` after its column in promptfoo's table. With several, unnoise lists the names and asks you to choose. To compare the first two prompts of one eval:

```sh
unnoise compare --base-run 'openai:gpt-5.4#1' --head-run 'openai:gpt-5.4#2' out.json out.json
```

## In CI

promptfoo exits with code 100 when any test fails. Accept that code so unnoise can decide, and let every other failure stop the job:

```yaml
- name: Evals on the merge base
  run: |
    git checkout "$(git merge-base origin/${{ github.base_ref }} HEAD)"
    npx promptfoo eval --no-cache -o base.json || [ $? -eq 100 ]
    git checkout -
- name: Evals on head
  run: npx promptfoo eval --no-cache -o head.json || [ $? -eq 100 ]
- uses: unnoise-dev/unnoise@main   # v0.1.0 does not read promptfoo output
  with:
    base: base.json
    head: head.json
```

The checkout needs `fetch-depth: 0`. [Gate pull requests](github-action.md) has the full workflow, its permissions and a cheaper cached-base mode.

## How results map

| promptfoo | unnoise |
| --- | --- |
| Test description and variables | `case_id`, with suite `promptfoo` |
| Prompt and provider pair | `run_id`, `<provider>#<column>` |
| `--repeat` | `trial` |
| Test passed or failed | Scorer `pass` |
| Named metric | Scorer of that name, score in [0, 1]; `pass` is reserved (exit 2) |
| Provider error | Error on `pass` and on the test's metrics |
| `metadata` strings, numbers, booleans and lists | `tags`, as `key:value`; keys starting with `_` are ignored |
| Provider label, or ID | `model` |
| Cost, latency, tokens | `cost_usd`, `latency_ms`, `tokens` |
| Combined `score` | Ignored: it mixes metrics and can exceed 1 |

## Limits

- **Changing a description or variable makes a new case.** unnoise reports it as unpaired. Reordering or adding tests is safe.
- **Two tests with the same description and variables are an error** (exit 2). Give each its own description.
- **`file://` variables hold an absolute path**, so runs from different folders do not pair. Run both from the same folder.
- **A metric outside 0 to 1 is left out**, with a warning on stderr.
- **A grader that crashes counts as a failure.** promptfoo records a thrown JavaScript assertion like any failed one, so unnoise cannot treat it as an error.
