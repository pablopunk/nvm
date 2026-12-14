#!/usr/bin/env bash
# Opt-in native-loop eval of the built-in AI chat on the Fast and Smart tiers of your signed-in account (billed).
# Workflow cases run against disposable fixtures and check the resulting state. The remaining cases record tool choices.
# The Pi engine is covered through the separate conversation eval.
# -conversation runs whole turns through the chat service instead: a tool runs over fake sources, its question is
# allowed, and the reply must use the result; -engines native,pi also drives the pi host (-pi-script, after npm ci).
# Run it with your token in a file you choose; CI runs it through .github/workflows/ai-eval.yml.
# usage: scripts/ai-eval.sh --bill-my-account -token-file ~/.config/nevermind/eval-token [-tiers fast,smart] [-out results.json]
set -euo pipefail
if [ "${1:-}" != "--bill-my-account" ]; then
  sed -n '2,9p' "$0" >&2
  exit 2
fi
shift
cd "$(dirname "$0")/.."
exec go run ./cmd/aieval -bill-my-account "$@"
