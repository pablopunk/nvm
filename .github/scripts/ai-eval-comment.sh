#!/usr/bin/env bash
# Posts the AI eval's results on the pull request as one comment, edited in place on every run.
# usage: ai-eval-comment.sh TOOL_CHOICE_JSON CONVERSATION_TXT
set -euo pipefail
results="$1"
conversation="$2"
marker='<!-- ai-eval -->'
run_url="${GITHUB_SERVER_URL}/${GITHUB_REPOSITORY}/actions/runs/${GITHUB_RUN_ID}"

body="$(mktemp)"
{
  echo "$marker"
  echo '## AI eval'
  if [ -f "$results" ]; then
    jq -r '
      def bar($ok; $all): ($ok * 10 / $all | floor) as $n | ("🟩" * $n) + ("⬜" * (10 - $n));
      def cell: if .succeeds then "✅" else
        "❌ " + (.unmet // ([(.calls // [])[] | .tool + (if .tool == "run_program" and (.sourceValid | not) then " (invalid)" else "" end)]
          | if length == 0 then "no tool" else join(", ") end) | "<sub>" + (gsub("[<>|\r\n]"; " ") | .[:160]) + "</sub>")
        + (if .failure then " <sub>⚠️ " + (.failure.code // .failure.kind // "error") + "</sub>" else "" end) end;
      (.routes // {}) as $routes
      | .results as $r
      | ($r | map(.tier) | unique) as $tiers
      | ($tiers | map(. as $t | $routes[$t] as $route | $r | map(select(.tier == $t))
          | "**\($t)** \(bar(map(select(.succeeds)) | length; length)) \(map(select(.succeeds)) | length)/\(length)"
            + (if $route.model then " · \($route.model)\(if $route.thinking then " (\($route.thinking))" else "" end)" else "" end))
          | join("<br>")),
        "",
        "| Request | " + ($tiers | join(" | ")) + " |",
        "| --- | " + ($tiers | map(":-:") | join(" | ")) + " |",
        ($r | map(.prompt) | reduce .[] as $p ([]; if index([$p]) then . else . + [$p] end) | .[] as $p
          | "| " + ($p | gsub("\\|"; "\\|") | if length > 70 then .[:70] + "…" else . end) + " | "
            + ($tiers | map(. as $t | $r | map(select(.prompt == $p and .tier == $t))
                | if length == 0 then "—" else .[0] | cell end) | join(" | "))
            + " |")
    ' "$results"
  else
    echo '_The tool choice eval left no results._'
  fi
  if [ -f "$conversation" ]; then
    echo
    echo '<details><summary>Conversation eval</summary>'
    echo
    echo '```'
    cat "$conversation"
    echo '```'
    echo '</details>'
  fi
  echo
  echo "<sub>One pass per request and tier, so single failures can be noise. Reports only; it does not gate the merge. [Run](${run_url})</sub>"
} > "$body"

existing="$(gh api "repos/${GITHUB_REPOSITORY}/issues/${PR_NUMBER}/comments" --paginate \
  --jq "[.[] | select(.body | startswith(\"${marker}\"))][0].id // empty")"
if [ -n "$existing" ]; then
  gh api -X PATCH "repos/${GITHUB_REPOSITORY}/issues/comments/${existing}" -F body=@"$body" > /dev/null
else
  gh api -X POST "repos/${GITHUB_REPOSITORY}/issues/${PR_NUMBER}/comments" -F body=@"$body" > /dev/null
fi
