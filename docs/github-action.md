# GitHub Action

The action builds `unnoise`, runs `unnoise gate` on your base and head results, writes the markdown report to the job summary, and keeps one pull request comment up to date. The job fails exactly when the gate fails.

It needs a policy file (`.unnoise.yaml` by default; see the [policy file](cli.md#policy-file)). Without one, `gate` refuses to run rather than gating on defaults.

## Same-job mode (recommended)

Run the eval suite on the merge base and on head in the same job, then gate. Both runs see the same provider-side model version, so API drift cannot show up as a regression.

```yaml
on: pull_request
permissions:
  contents: read
  pull-requests: write   # for the comment
jobs:
  evals:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0
      - name: Evals on the merge base
        run: |
          git checkout "$(git merge-base origin/${{ github.base_ref }} HEAD)"
          ./run-evals --out base.jsonl     # your runner, emitting unnoise/v1 JSONL
          git checkout -
      - name: Evals on head
        run: ./run-evals --out head.jsonl
      - uses: unnoise-dev/unnoise@v0.2.0
        with:
          base: base.jsonl
          head: head.jsonl
```

## Cached-base mode

Upload the base results from the default branch, and gate pull requests against the latest upload. This is cheaper than same-job mode, but the base may be older and may have run against a different model version. unnoise shows the base's age and warns when it is older than `gate.max_base_age` (default `7d`) or when the `model` values differ.

```yaml
# .github/workflows/eval-base.yml
on:
  push:
    branches: [main]
jobs:
  base:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - run: ./run-evals --out base.jsonl
      - uses: actions/upload-artifact@v4
        with:
          name: unnoise-base
          path: base.jsonl
```

```yaml
# .github/workflows/evals.yml
on: pull_request
permissions:
  contents: read
  actions: read          # to find and download the base artifact
  pull-requests: write
jobs:
  evals:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - run: ./run-evals --out head.jsonl
      - uses: unnoise-dev/unnoise@v0.2.0
        with:
          mode: cached-base
          base-workflow: eval-base.yml
          head: head.jsonl
```

Only base runs that this repository started itself are used: `push`, `schedule` or `workflow_dispatch` events whose head repository is this repository. A fork's pull request can never supply the base, even from a branch named like the default branch.

If no such run or artifact exists, the action fails with instructions instead of passing.

## Inputs

| Input | Default | Meaning |
|---|---|---|
| `mode` | `same-job` | `same-job` or `cached-base` |
| `base` | `base.jsonl` | Same-job: base file(s), comma-separated. Cached-base: file path inside the artifact |
| `head` | (required) | Head file(s), comma-separated |
| `policy` | `.unnoise.yaml` | Policy file |
| `base-workflow` | | Cached-base: workflow file that uploads the base |
| `base-artifact` | `unnoise-base` | Cached-base: artifact name |
| `base-branch` | default branch | Cached-base: branch the base comes from |
| `comment` | `true` | Post or update the pull request comment |
| `comment-author` | `github-actions[bot]` | Login that owns the comment; only that author's earlier comment is updated |
| `args` | | Extra `unnoise gate` arguments |
| `go-version` | `1.26` | Go used to build unnoise |
| `token` | `github.token` | Token for the artifact download and the comment |

## Outputs

| Output | Meaning |
|---|---|
| `exit-code` | `0` pass, `1` fail, `2` usage or input error |
| `result` | `pass`, `fail` or `error` |

To run more than one gate in a job, set `comment: "false"` on all but one: they share the comment marker.
