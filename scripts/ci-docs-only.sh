#!/usr/bin/env bash
# Decides whether a CI run can skip the slow jobs (docs/architecture/devsecops.md §4).
# Prints docs_only=true|false (and writes it to $GITHUB_OUTPUT when set).
#
# docs_only=true only for a pull_request whose changes (against the merge base) are all
# documentation: files under docs/ or any *.md file. Pushes to qa/main, schedules and manual runs
# always run everything: the qa push builds the image that PROD later promotes.
#
# Inputs (environment): EVENT_NAME, BASE_SHA, HEAD_SHA.
set -euo pipefail

result=false

if [[ "${EVENT_NAME:-}" == "pull_request" && -n "${BASE_SHA:-}" && -n "${HEAD_SHA:-}" ]]; then
  files=$(git diff --name-only "${BASE_SHA}...${HEAD_SHA}")
  if [[ -n "$files" ]] && ! grep -Ev '^docs/|\.md$' <<<"$files" >/dev/null; then
    result=true
  fi
  echo "changed files:"
  while IFS= read -r f; do echo "  $f"; done <<<"$files"
fi

echo "docs_only=$result"
if [[ -n "${GITHUB_OUTPUT:-}" ]]; then echo "docs_only=$result" >>"$GITHUB_OUTPUT"; fi
