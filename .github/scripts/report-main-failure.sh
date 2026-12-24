#!/usr/bin/env bash
set -euo pipefail

NOTIFY_URL="${NOTIFY_URL:-https://notify.gauchoracing.com/api}"
SENTINEL_URL="${SENTINEL_URL:-https://sso.gauchoracing.com/api}"

workflow=$(basename "$WORKFLOW_PATH" .yml)
short_sha="${HEAD_SHA:0:7}"
commit_url="https://github.com/${REPO}/commit/${HEAD_SHA}"
title="${COMMIT_TITLE%%$'\n'*}"

failed="[${workflow}](<${RUN_URL}>)"
if [ "$workflow" = "build" ]; then
  modules=$(
    gh api "repos/${REPO}/actions/runs?head_sha=${HEAD_SHA}&per_page=100" \
      --jq '[.workflow_runs[]
        | (.path | split("/") | last | rtrimstr(".yml")) as $workflow
        | select($workflow != "build" and (.conclusion == "failure" or .conclusion == "timed_out" or .conclusion == "startup_failure"))
        | "[\($workflow)](<\(.html_url)>)"] | unique | join(", ")'
  ) || modules=""
  if [ -n "$modules" ]; then
    failed="$modules"
  fi
fi

discord_id=$(
  curl -fsS --max-time 10 "${SENTINEL_URL%/}/core/entity/external/GITHUB/${ACTOR_ID}" \
    -H "Authorization: Bearer ${NOTIFY_TOKEN}" \
    | jq -r '[.external_auths[]? | select(.provider == "DISCORD") | .external_id][0] // empty'
) || {
  echo "::warning::Could not look up a Discord account for GitHub user ${ACTOR_LOGIN}."
  discord_id=""
}
if [ -n "$discord_id" ]; then
  who="<@${discord_id}>"
else
  who="**${ACTOR_LOGIN}**"
fi

content="🚨 Mapache **main** is failing: ${failed}
[\`${short_sha}\`](<${commit_url}>) ${title} · ${who}"

jq -n --arg channel "$DISCORD_CHANNEL_ID" --arg bot "$DISCORD_BOT_ID" --arg content "$content" '{
  channel: "DISCORD",
  category: "ci",
  recipients: { entity_ids: [], group_ids: [], discord_channel_ids: [$channel] },
  discord: {
    bot_id: $bot,
    content: $content,
    webhook: { username: "GitHub", avatar_url: "https://notify.gauchoracing.com/logo/github.png" }
  }
}' | curl -fsS --max-time 15 -X POST "${NOTIFY_URL%/}/messages" \
  -H "Authorization: Bearer ${NOTIFY_TOKEN}" \
  -H "Content-Type: application/json" \
  --data @-
echo
