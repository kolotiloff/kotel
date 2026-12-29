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
if [[ -n "${KOTEL_TEST_SUMMARY:-}" ]]; then
  # pipefail keeps failures from either the test suite or the reporter fatal.
  CGO_ENABLED=1 "$go_bin" test -json "${test_args[@]}" ./... | python3 scripts/test-timings.py "$KOTEL_TEST_SUMMARY"
else
  CGO_ENABLED=1 "$go_bin" test "${test_args[@]}" ./...
fi
