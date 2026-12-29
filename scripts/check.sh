#!/usr/bin/env bash
set -euo pipefail

# Keep interactive Macs responsive during the SQLite and race suites.
# CI and explicit parallelism settings keep their usual scheduling.
if [[ "$OSTYPE" == darwin* && -z "${CI:-}" && -z "${GOMAXPROCS:-}" ]]; then
  exec env GOMAXPROCS=1 /usr/sbin/taskpolicy -b nice -n 15 bash "$0" "$@"
fi

go_bin="${GO_BIN:-go}"
goroot="$("$go_bin" env GOROOT)"
ci_tmp="$(mktemp -d /tmp/a.XXXXXX)"
trap 'rm -rf "$ci_tmp"' EXIT
export TMPDIR="$ci_tmp"

"$go_bin" version
unformatted="$("$goroot/bin/gofmt" -l cmd internal)"
if [[ -n "$unformatted" ]]; then
  printf 'Go files need formatting:\n%s\n' "$unformatted" >&2
  exit 1
fi
sh -n scripts/install-server.sh
"$go_bin" mod verify
"$go_bin" vet ./...
# Hosted Go race runners need up to 35 minutes for the complete SQLite suite.
test_timeout="${GO_TEST_TIMEOUT:-35m}"
test_args=(-race -count=1 -timeout="$test_timeout")
case "$("$go_bin" env GOOS)" in
  darwin) test_args+=(-ldflags=-linkmode=external) ;;
  linux) ;;
  *) printf 'Native race checks are currently accepted only on macOS/Linux.\n' >&2; exit 1 ;;
esac
if [[ "${KOTEL_SPLIT_RACE:-}" == 1 ]]; then
  # The two longest packages mutate process-global settings and cannot use
  # t.Parallel. Split ONLY these packages in separate test processes. Run
  # and skip are exact complements, including future tests and subtests.
  : "${KOTEL_TEST_SUMMARY:?split runs need a timing summary}"
  export CGO_ENABLED=1
  heavy=(./internal/core ./internal/supervisor)
  split='^Test([A-O]|Split)'
  "$go_bin" list ./... > "$ci_tmp/all"
  "$go_bin" list ./cmd/messenger "${heavy[@]}" > "$ci_tmp/heavy"
  grep -Fvx -f "$ci_tmp/heavy" "$ci_tmp/all" > "$ci_tmp/rest"
  other=()
  while IFS= read -r pkg; do other+=("$pkg"); done < "$ci_tmp/rest"
  part() {
    local group=$1
    shift
    "$go_bin" test -json "${test_args[@]}" "$@" |
      python3 -u scripts/test-timings.py "$ci_tmp/$group.md"
  }
  # Preserve real first-launch deadlines. This cold start also warms the
  # shared race build cache before running concurrent SQLite suites.
  result=0
  part startup ./cmd/messenger || result=1
  part first -run="$split" "${heavy[@]}" &
  first=$!
  part second -skip="$split" "${heavy[@]}" &
  second=$!
  part other -p=1 "${other[@]}" || result=1
  wait "$first" || result=1
  wait "$second" || result=1
  for group in startup first second other; do
    echo "## Race checks / $group" >> "$KOTEL_TEST_SUMMARY"
    cat "$ci_tmp/$group.md" >> "$KOTEL_TEST_SUMMARY"
  done
  exit "$result"
elif [[ -n "${KOTEL_TEST_SUMMARY:-}" ]]; then
  # pipefail keeps failures from either the test suite or the reporter fatal.
  CGO_ENABLED=1 "$go_bin" test -json "${test_args[@]}" ./... | python3 scripts/test-timings.py "$KOTEL_TEST_SUMMARY"
else
  CGO_ENABLED=1 "$go_bin" test "${test_args[@]}" ./...
fi
