#!/usr/bin/env bash
# Idempotently create the labels referenced by Dependabot and the issue forms.
# GitHub silently ignores labels that do not exist, so a fresh fork would lose
# all Dependabot/issue-form labels until these are present.
#
# Requires: gh CLI, authenticated with `repo` scope.
# Usage:    bash .github/scripts/bootstrap-labels.sh [owner/repo]
set -euo pipefail

REPO="${1:-yuxuebao/filebrowser}"

# name|color|description
LABELS=(
  "dependencies|0366d6|Dependency updates"
  "go|00ADD8|Go backend"
  "frontend|42b883|Vue frontend"
  "ci|205081|CI and workflow"
  "docker|0db7ed|Docker images"
  "waiting: triage|fbca04|Awaiting maintainer triage"
)

existing="$(gh api "repos/${REPO}/labels" --paginate --jq '.[].name' 2>/dev/null || true)"

created=0
for entry in "${LABELS[@]}"; do
  IFS='|' read -r name color description <<<"$entry"
  if grep -Fqx "$name" <<<"$existing"; then
    printf 'skip   %s (exists)\n' "$name"
    continue
  fi
  gh api "repos/${REPO}/labels" \
    -f name="$name" -f color="$color" -f description="$description" >/dev/null
  printf 'create %s\n' "$name"
  created=$((created + 1))
done

printf 'Done: %d label(s) created.\n' "$created"
