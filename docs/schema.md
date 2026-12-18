# unnoise/v1 result schema

Command output contracts are published separately:
[`unnoise/compare-v1`](../internal/report/compare.schema.json),
[`unnoise/flaky-v1`](../internal/report/flaky.schema.json),
[`unnoise/plan-v1`](../internal/report/plan.schema.json), and
[`unnoise/judge-check-v1`](../internal/report/judge-check.schema.json).
JSON numbers use 6 significant digits. Judge alpha is null when all pairable
judgments are identical; interval endpoints are null when a bootstrap sample
has no variation and cannot supply a defined alpha.

The flaky summary's `pass_at_1` averages over cases with at least two scored
trials. `k` is the requested trial budget, or the smallest trial count of those
cases in that suite and scorer. `pass_at_k` and `pass_hat_k` average over the
`k_cases` cases with at least k trials; both are null when `k_cases` is zero.
Judgments are averaged before deriving each trial's pass outcome.

Planning rows share compare's IDs, family membership, and adjusted confidence.
`base_trials` and `head_trials` count scored pilot generations across the row;
`repeated_cases` counts cases with at least two generations on both sides.
`sigma2_b` and `sigma2_w` are estimated between-case and single-trial delta
variances. Required counts use `ceil((z + 1.2815515655446004)^2 *
(sigma2_b + sigma2_w/T) / min_effect^2)`, targeting 80% equivalence at zero
delta. The original plan's 0.8416 targets 60% equivalence; the two-sided 80%
target requires the standard normal 0.90 quantile. Compare hints use the same
sample variance and formula, so single-trial pilots agree exactly.
Matching trial labels allow paired trial deltas; otherwise the two
sides' sample variances are added. Unequal trial counts use each side's sample
variance divided by its own count when subtracting pilot mean noise.
Cases without replication on both sides use the row's estimated within-case
noise, assuming equal noise on the two sides; the row's `note` says so.
Without repeated cases, only T=1 is available and `sigma2_w` is null. With
fewer than two paired cases, `sigma2_b` and required counts are null. Required
counts also become null when no finite budget can be calculated, including a
zero `min_effect`. These limitations appear in the row's `note` where applicable.

Emit newline-delimited JSON (JSONL), one scored observation per line. Scores are
normalized to [0, 1], with higher always better. Emitters invert metrics where
lower is better before writing them.

For example, a minimal scored record is:

```jsonl
{"schema":"unnoise/v1","run_id":"head","suite":"support","case_id":"refund-1","scorer":"correctness","score":0.9}
```

## Fields

| Field | JSON type | Required | Meaning |
| --- | --- | --- | --- |
| `schema` | string | yes | Exactly `"unnoise/v1"`. |
| `run_id` | string | yes | Groups observations into one execution. |
| `suite` | string | yes | Namespace for cases. |
| `case_id` | string | yes | Stable across runs, allowing paired comparisons. |
| `trial` | integer | no | Fresh generation number, 0 or greater; defaults to 0. |
| `judgment` | integer | no | Repeated scoring of the same output by the same scorer, 0 or greater; defaults to 0. Used by `judge-check`. |
| `output_id` | string | no | Identifies the output being judged; defaults to `case_id/trial`. |
| `scorer` | string | yes | Scoring criterion. |
| `score` | number | conditional | In [0, 1]; required unless a nonempty `error` or a `pass` is supplied. |
| `pass` | boolean | no | If `score` is omitted, supplies score 1 for true or 0 for false. |
| `tags` | array of strings | no | Slice labels, such as category, tool, or difficulty. |
| `cost_usd` | number | no | Cost in US dollars. |
| `latency_ms` | number | no | Latency in milliseconds. |
| `tokens` | number | no | Token usage. |
| `model` | string | no | Evaluated model identifier. |
| `config_hash` | string | no | Evaluated configuration identifier. |
| `commit` | string | no | Evaluated code revision. |
| `error` | string | no | Failure description; keeps errored observations visible. |

Required strings must be nonempty. Known fields use the listed types and do not
accept JSON null. Field names are case-sensitive. Unknown fields accept any JSON
value and are preserved across
decoding and re-encoding, including numbers without conversion to floating point.
Changes to this contract require a schema version bump.

## Validation and normalization

`schema.Decode(io.Reader)` reads JSONL and returns validated, normalized records.
It ignores blank lines, accepts CRLF and a final line without a newline, and
reports errors with the physical line number and offending field. Malformed JSON
or a non-object line is identified as a `record` error. There is no fixed line
size limit.

`schema.Validate([]schema.Record)` applies the same validation to records built
in Go. It fills defaults in the supplied slice and reports errors with a
one-based record number. Normalization can modify records before a later error;
callers should use the results only after validation succeeds.

- An omitted `trial` is 0. An omitted or empty `output_id` becomes the case ID,
  a slash, and the decimal trial number, such as `refund-1/0`.
- An omitted score is filled from `pass` when present. An explicit score is
  retained even if `pass` disagrees. Every supplied score must be finite and in
  [0, 1], including scores accompanying an error.
- A nonempty `error` permits an omitted score. Errors remain in the data;
  statistical treatment (`as_zero` or `exclude`) belongs to policy.
- Repeated `(run_id, suite, case_id, trial, output_id, scorer)` tuples are errors
  after defaults are applied. They are never silently averaged. This check spans
  all records passed to one call; validate combined records when merging files.
- Missing `pass` stays missing. Deriving it from a policy's `pass_threshold` is
  deferred to M2.

In Go, optional numeric fields and `Pass` are pointers so that omission is
distinct from zero or false. `Extra` holds unknown fields as
`map[string]json.RawMessage`. Known fields always take precedence over matching
keys manually added to `Extra`.

Pairing across runs uses `(suite, case_id, scorer)`. The duplicate key is more
specific because it distinguishes observations within a run. Repeated judgments
share an output identity and scorer and are told apart by `judgment`, so the
duplicate key is `(run_id, suite, case_id, trial, judgment, output_id, scorer)`.

## JSON Schema

The following Draft 2020-12 schema is also available in
[`schema/schema.json`](../schema/schema.json) and embedded in Go as
`schema.JSONSchema`. It describes one record, rather than the JSONL container.
Cross-record duplicate detection and normalization are performed by the Go
package; JSON Schema defaults are annotations and do not fill values.

```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://unnoise.dev/schema/unnoise-v1.json",
  "title": "unnoise/v1 record",
  "type": "object",
  "additionalProperties": true,
  "required": ["schema", "run_id", "suite", "case_id", "scorer"],
  "properties": {
    "schema": {"type": "string", "const": "unnoise/v1"},
    "run_id": {"type": "string", "minLength": 1},
    "suite": {"type": "string", "minLength": 1},
    "case_id": {"type": "string", "minLength": 1},
    "trial": {"type": "integer", "minimum": 0, "default": 0},
    "judgment": {"type": "integer", "minimum": 0, "default": 0, "description": "Distinguishes repeated judgments of the same output_id by the same scorer."},
    "output_id": {"type": "string", "description": "Defaults to case_id/trial when omitted or empty."},
    "scorer": {"type": "string", "minLength": 1},
    "score": {"type": "number", "minimum": 0, "maximum": 1},
    "pass": {"type": "boolean"},
    "tags": {"type": "array", "items": {"type": "string"}},
    "cost_usd": {"type": "number"},
    "latency_ms": {"type": "number"},
    "tokens": {"type": "number"},
    "model": {"type": "string"},
    "config_hash": {"type": "string"},
    "commit": {"type": "string"},
    "error": {"type": "string"}
  },
  "anyOf": [
    {"required": ["score"]},
    {"required": ["pass"]},
    {"required": ["error"], "properties": {"error": {"minLength": 1}}}
  ]
}
```
