#!/usr/bin/env bash
# Run in CI with sibling base and head checkouts. Use the same fixture on both revisions.
set -euo pipefail

fixture=src/native/internal/app/root_query_bench_test.go
cp "head/$fixture" "base/$fixture"
for revision in base head; do
  (cd "$revision/src/native" && go test -c -o "$RUNNER_TEMP/$revision.test" ./internal/app)
done

# Reverse the order each pair so gradual changes in runner speed affect both sides.
for round in {1..5}; do
  for revision in base head head base; do
    (cd "$revision/src/native/internal/app" && "$RUNNER_TEMP/$revision.test" \
      -test.run '^$' -test.bench '^Benchmark(TypedRootQuery|CaptureRoot)$' \
      -test.benchmem -test.benchtime 200ms) | tee -a "$revision.txt"
  done
done
for revision in base head; do
  grep -q '^BenchmarkTypedRootQuery/' "$revision.txt"
  grep -q '^BenchmarkCaptureRoot/' "$revision.txt"
done
go run golang.org/x/perf/cmd/benchstat@v0.0.0-20261209194708-331cfee220ce base.txt head.txt | tee comparison.txt
{
  echo '### Root search on Linux'
  echo
  echo "Base $(git -C base rev-parse HEAD) and head $(git -C head rev-parse HEAD)"
  echo
  echo 'Ten samples per revision. Lower is better. A ~ means the timing difference is inconclusive.'
  echo 'These benchmarks measure Go search work, excluding rendering and keyboard event delivery.'
  echo '~~~'
  cat comparison.txt
  echo '~~~'
} >> "$GITHUB_STEP_SUMMARY"
