#!/usr/bin/env bash
# Opt-in evaluation of the built-in AI chat: sends 10 fixed requests through the Fast and Smart tiers of YOUR signed-in
# account (billed), and records which tools and run_program calls each reply made and whether they would succeed.
# Nothing is changed: only the capability index runs; every other call is recorded and refused. Never runs in CI.
# usage: scripts/ai-eval.sh --bill-my-account -token-file ~/nevermind-token [-tiers fast,smart] [-out results.json]
#   Go is not installed locally; on the shared test box:
#   scripts/boxgo.sh eval 'scripts/ai-eval.sh --bill-my-account -token-file /root/nevermind-token -out /root/ai-eval.json'
set -euo pipefail
if [ -n "${CI:-}" ]; then
  echo "ai-eval.sh sends billed requests to a real account and never runs in CI" >&2
  exit 2
fi
if [ "${1:-}" != "--bill-my-account" ]; then
  sed -n '2,7p' "$0" >&2
  exit 2
fi
shift
cd "$(dirname "$0")/.."
exec go run ./cmd/aieval -bill-my-account "$@"
