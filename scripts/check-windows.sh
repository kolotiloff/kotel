#!/usr/bin/env bash
# Windows runtime checks (no real models). Runs on a Windows runner under
# Git Bash. The packages and tests listed here must pass on Windows; the rest
# of the suite still relies on POSIX shell fake CLIs and is run separately
# for information only (see .github/workflows/checks.yml).
set -euo pipefail

go_bin="${GO_BIN:-go}"
complete=(
  ./internal/platform ./internal/control ./internal/core ./internal/broker ./internal/benchmarks
  ./internal/localui ./internal/mcp ./internal/adapters ./internal/diagnostics ./internal/selfupdate
)
# Keep partially checked packages here too. Only exclude packages that
# already passed in full in the required job, never a hand-written test list.
if [[ "${1:-}" == --remaining ]]; then
  checked="$("$go_bin" list "${complete[@]}")"
  packages="$("$go_bin" list ./...)"
  remaining=()
  while IFS= read -r pkg; do
    if ! grep -Fxq "$pkg" <<<"$checked"; then remaining+=("$pkg"); fi
  done <<<"$packages"
  if (( ${#remaining[@]} )); then "$go_bin" test -count=1 -timeout=15m "${remaining[@]}"; fi
  exit 0
fi
"$go_bin" version
"$go_bin" vet ./...
# The complete core suite can exceed fifteen minutes on a hosted runner
# because each SQLite fixture flushes its own database.
"$go_bin" test -count=1 -timeout=25m \
  "${complete[@]}"
"$go_bin" test -count=1 -timeout=3m ./internal/localagent -run '^(TestScanActivity|TestWindowsShellQuotes|TestHarnessMonitor.*|TestHarnessExitWithOpenOutput|TestHarnessChildDiagnostics|TestHarnessProcessFailuresAreSpecificAndPrivate|TestPairedFailureSource|TestGatewayFailureDuringLookupAndInference|TestBenchmarkGatewayFailureStopsOnlyTheCLI)$'
"$go_bin" test -count=1 -timeout=10m ./internal/supervisor \
  -run 'TestTask|TestCancelStopsARunningTask|TestRestartInterruptsARunningTask|TestCoordinatorStartsATask|TestTasksNeed|TestConnectCoordinator'
# Exercise real anonymous pipes, including a blocked write and a multi-turn
# fixture. The hosted temporary directory keeps control socket paths short.
TMP="${RUNNER_TEMP:-${TMP:-}}" TEMP="${RUNNER_TEMP:-${TEMP:-}}" \
  "$go_bin" test -count=1 -timeout=3m ./internal/supervisor \
  -run '^(TestStreamFrameSingleWrite|TestStreamFrameBlockedPipe|TestStreamServeTwoQueuedMessagesPauseStopAndRestart|TestStreamAbruptSupervisorCrashRetainsOwnerAndDoesNotReplay|TestStreamCrashWithHeldJob)$'
"$go_bin" test -count=1 -timeout=5m ./cmd/messenger \
  -run 'TestWindows|TestWindowFile|TestWindowOpener|TestOpen|TestInstallPrefix'
