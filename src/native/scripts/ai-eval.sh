#!/usr/bin/env bash
# Opt-in native-loop eval of the built-in AI chat: sends 11 fixed requests through the app's own agent loop on the Fast
# and Smart tiers of YOUR signed-in account (billed), and records which tools and run_program calls each reply attempted
# and whether its programs pass source validation. The Pi engine is not covered, and the AI rig journeys cover the app
# integration. Nothing is changed: only the capability index runs; every other call is recorded and refused.
# -conversation runs whole turns through the chat service instead: a tool runs over fake sources, its question is
# allowed, and the reply must use the result; -engines native,pi also drives the pi host (-pi-script, after npm ci).
# Run it only on your own machine, with your token in a file you choose, never on the shared test box or in CI.
# usage: scripts/ai-eval.sh --bill-my-account -token-file ~/.config/nevermind/eval-token [-tiers fast,smart] [-out results.json]
set -euo pipefail
if [ -n "${CI:-}" ]; then
  echo "ai-eval.sh sends billed requests to a real account and never runs in CI" >&2
  exit 2
fi
if [ "${1:-}" != "--bill-my-account" ]; then
  sed -n '2,9p' "$0" >&2
  exit 2
fi
shift
cd "$(dirname "$0")/.."
exec go run ./cmd/aieval -bill-my-account "$@"
