# @unnoise/unnoise

Zero dependency ESM emitter for Node 22+. No build step.

```sh
npm i -D @unnoise/unnoise
```

```js
import { record } from '@unnoise/unnoise';

record({
  suite: 'tickets', caseId: 'refund-01', scorer: 'correctness', score: 1,
  tags: ['category:refunds'], costUsd: 0.0001,
});
```

Run with `UNNOISE_OUT=out/base UNNOISE_RUN_ID=base node eval.js`.
The directory is created as needed. Each process opens its own
`<script>-<pid>.jsonl` once and appends synchronously. Configure the environment
before the first call. With `UNNOISE_OUT` unset, calls do nothing, including
validation. Run ID defaults to `js` (set `UNNOISE_RUN_ID` to name runs).

`suite`, `caseId`, and `scorer` are required. Supply a score in [0, 1], a boolean
`pass`, or an `error` string. Errors omit score. `trial` defaults to 0 and
`outputId` to `caseId/trial`. Optional fields are `tags`, `costUsd`, `latencyMs`,
`tokens`, `model`, `configHash`, and `commit`. Invalid enabled records throw.
CamelCase fields are written as snake_case `unnoise/v1` fields.

Validate output with `unnoise ingest out/base`. Compare run directories with
`unnoise gate --policy policy.yaml out/base out/head`.

Run tests with `npm test` (Intended) in this directory.
