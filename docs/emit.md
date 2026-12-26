# Emit eval results

Emit `unnoise/v1` JSONL with the Go or JavaScript emitter, or read Intended's
NDJSON events directly. No model calls or network access are needed.

## Go tests

```go
func TestTickets(t *testing.T) {
    t.Run("refund-01", func(t *testing.T) {
        emit.Record(t, emit.Result{
            Scorer: "correctness", Score: 1,
            Tags: []string{"category:refunds"},
        })
    })
}
```

Import `unnoise.dev/emit`. Run with:

```sh
UNNOISE_OUT=out/base UNNOISE_RUN_ID=base go test -count=1 ./...
unnoise ingest out/base
```

`Record` does nothing when `UNNOISE_OUT` is unset. When enabled, invalid records
call `t.Errorf`. The suite defaults to the top-level test name and the case ID
to the remaining subtest path. A top-level test without subtests uses its full
name for both. Explicit `Suite` and `CaseID` override these defaults.

The run ID defaults to `go-test`. Trial defaults to 0 and output ID to
`case_id/trial`. `Result` also accepts `Pass`, `OutputID`, `CostUSD`, `LatencyMS`,
`Tokens`, `Model`, `ConfigHash`, `Commit`, and `Error`. Resources use `*float64`,
matching the schema; `Pass` uses `*bool`. An error omits the score.

Each process creates its output directory and lazily opens
`<binary>-<pid>.jsonl` once, appending one complete line per synchronized write.
The binary basename loses its `.test` suffix; characters outside ASCII letters,
digits, dot, underscore, and hyphen become underscores. Set environment
variables before tests start. Use a fresh directory for each run and
`-count=1` to avoid cached tests. Multiple packages can write concurrently.

## JavaScript

`packages/unnoise` is the zero dependency ESM package `@unnoise/unnoise` for Node 22+.
It has no build step. Install it with `npm i -D @unnoise/unnoise`.

```js
import { record } from '@unnoise/unnoise';

record({
  suite: 'tickets', caseId: 'refund-01', scorer: 'correctness', score: 1,
  tags: ['category:refunds'], costUsd: 0.0001,
});
```

Set `UNNOISE_OUT` and `UNNOISE_RUN_ID` before starting the runner. The same run,
trial, and output ID defaults apply as in Go. Suite and case ID are required.
The script basename is sanitized with the same rule as Go. Each process opens
`<script>-<pid>.jsonl` once and appends synchronously. Unset output is a no-op;
invalid enabled records throw. `pass` alone may supply a binary score; an
`error` omits score.

The API uses camelCase: `caseId`, `outputId`, `costUsd`, `latencyMs`, and
`configHash` map to `case_id`, `output_id`, `cost_usd`, `latency_ms`, and
`config_hash`. Other fields are `suite`, `trial`, `scorer`, `score`, `pass`,
`tags`, `tokens`, `model`, `commit`, and `error`.

## Intended

```sh
cd examples/intended
VARIANT=base npx intended --reporter ndjson=out/base.ndjson
VARIANT=head npx intended --reporter ndjson=out/head.ndjson
```

`ingest`, `compare`, and `gate` detect each file from its first non-empty line:
`{"v":1,"type":"run:start",...}` with no `schema` field selects the Intended v1
adapter. Every run must end with `run:end`, and every started intent must reach a
final `intent:end`: a stream cut off mid-run is exit 2, not a comparison that
silently lacks cases.

| Intended value | unnoise value |
| --- | --- |
| `run:start.runId` | `run_id`; each start begins a new run |
| `intent:end.id` | `case_id`, with suite `intended` |
| Each attempt under `--repeat` | Its own `trial`, from 0, with its own status and metrics |
| `tags` | `tags`, including `category:refunds` slices |
| Status `passed` or `flaky` | Pass-only scorer `pass`, passing |
| Status `failed` | Pass-only scorer `pass`, failing, unless a `given` or `when` step failed |
| Metric `score.<name>` | Scorer `<name>`, score in [0, 1]; `score.pass` is reserved (exit 2) |
| Metric `cost_usd` | `cost_usd` on each emitted scorer record |
| Metric `tokens` | `tokens` on each emitted scorer record |
| `durationMs` | `latency_ms` on each emitted scorer record |
| Status `timeout` or `crashed`, or a failed `given` or `when` step | Error for `pass` and every `score.*` scorer seen in that run |
| Status `skipped`, `todo`, or `blocked` | No records |
| Other metrics, other steps, logs, attempts replaced by a retry | Ignored |

Use `t.metric('score.correctness', value)` for quality. Metrics such as
`t.metric('latencyMs', value)` stay measurements and do not become scorers.
With `--repeat 5` each case gets five trials, which `flaky` and `plan` can use.
With `--retries` only the final attempt counts, as trial 0. A failed `given` or
`when` step means the setup or the action under test broke (an API error, say),
so there is no output to score: it is an error, not a failing score. Put quality
checks in `then`. Errors still score 0 by default; set `errors: exclude` to leave
them out ([policy file](cli.md#policy-file)).
Multiple recorded runs require `--base-run` or `--head-run` for comparison. Keep
paths and intent titles stable across runs so case IDs pair. Invalid scores name
the file and intent. Run-level errors fail ingestion.

## Run directories and examples

An input directory expands to its immediate `*.jsonl` and `*.ndjson` files in
filename order. Other files and subdirectories are ignored. Empty directories
are input errors (exit 2). Files may use different supported formats; merged
records still undergo duplicate validation.

```sh
unnoise gate --policy examples/tickets/policy.yaml out/base out/head
bash examples/e2e.sh
```

The shared example has 80 support tickets, 20 per category. Both deterministic
routers score 90% per category in base. Head changes rule order, reducing
refunds to 10% while the other categories stay at 90%. Both examples must exit
1 for base versus head with a refunds regression, and 0 for two base runs.
The script uses temporary output directories and the installed Intended 0.1.3;
it installs no dependencies. Real Intended streams are checked into
`testdata/intended/` for Go tests that run without Node.
