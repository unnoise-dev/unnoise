#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
export GOCACHE="$PWD/.cache/go-build"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
go build -buildvcs=false -o "$tmp/unnoise" ./cmd/unnoise

for run in base head base2; do
  variant=base
  if [[ "$run" == head ]]; then variant=head; fi
  VARIANT="$variant" UNNOISE_RUN_ID="$run" UNNOISE_OUT="$tmp/go/$run" \
    go test -count=1 ./examples/goeval
  (
    cd examples/intended
    VARIANT="$variant" npx --no-install intended --reporter "ndjson=$tmp/intended/$run.ndjson"
  )
done

check_gate() {
  local expected=$1 base=$2 head=$3 output status
  status=0
  output=$("$tmp/unnoise" gate --policy examples/tickets/policy.yaml "$base" "$head") || status=$?
  printf '%s\n' "$output"
  if [[ "$status" -ne "$expected" ]]; then
    printf 'Expected exit %s, got %s\n' "$expected" "$status" >&2
    exit 1
  fi
  if [[ "$expected" -eq 1 ]] && ! [[ "$output" == *"category=refunds regression"* ]]; then
    printf 'Missing refunds regression\n' >&2
    exit 1
  fi
}

check_gate 1 "$tmp/go/base" "$tmp/go/head"
check_gate 0 "$tmp/go/base" "$tmp/go/base2"
check_gate 1 "$tmp/intended/base.ndjson" "$tmp/intended/head.ndjson"
check_gate 0 "$tmp/intended/base.ndjson" "$tmp/intended/base2.ndjson"
printf 'Both examples passed regression and unchanged-base checks.\n'
