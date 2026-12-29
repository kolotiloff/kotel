#!/usr/bin/env bash
# The same synthetic browser scenarios run locally and in CI. Native speech
# playback needs a separately launched desktop bridge and has its own job.
set -euo pipefail
cd "$(dirname "$0")/.."
failures=()
# Balanced by observed engine times. Local runs still cover both groups.
first=(
  frame controls composer-commands update-watch switch benchmarks preferences agent-lifecycle team-chat storage
)
second=(
  statistics-period api-sources team-status server-transfer message-queue computer-switch project-split chat-work
  stability pictures task-files dictation desktop-dictation
  speech-races task-sounds task-panes workspace polling task-metadata shared-chat archive-list archive-scroll
)
case "${KOTEL_WINDOW_GROUP:-all}" in
  all) checks=("${first[@]}" "${second[@]}") ;;
  first) checks=("${first[@]}") ;;
  second) checks=("${second[@]}") ;;
  *) echo "Invalid KOTEL_WINDOW_GROUP" >&2; exit 2 ;;
esac
if (( $# == 0 )); then set -- chromium webkit; fi
for engine in "$@"; do
  case "$engine" in
    chromium|webkit) ;;
    *) printf 'Unsupported browser %s\n' "$engine" >&2; exit 2 ;;
  esac
  for check in "${checks[@]}"; do
    printf 'Checking %s / %s\n' "$engine" "$check"
    started=$SECONDS
    if ! BROWSER_ENGINE="$engine" node "scripts/check-window-$check.cjs"; then
      failures+=("$engine/$check")
    fi
    printf 'Elapsed %s / %s: %ss\n' "$engine" "$check" "$((SECONDS-started))"
  done
done
if (( ${#failures[@]} )); then
  printf 'Failed window checks: %s\n' "${failures[*]}"
  exit 1
fi
