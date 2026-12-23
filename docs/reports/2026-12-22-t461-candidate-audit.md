# Pre-release audit for desktop dictation, photo input and the pending fixes

## Scope

The published baseline is [1.0.48](https://github.com/kolotiloff/kotel/releases/tag/v1.0.48) at `33509ae1`. The [desktop draft](https://github.com/kolotiloff/kotel/pull/427) at `bc5a93bb` already contains [the Harness checkpoint](https://github.com/kolotiloff/kotel/pull/425) at `a413593d`. It does not contain [API telemetry](https://github.com/kolotiloff/kotel/pull/424) at `1ceac2ef` or [archive reconciliation](https://github.com/kolotiloff/kotel/pull/426) at `134b916e`.

In a detached copy of `bc5a93bb`, apply the non-documentation changes from those last two revisions in that order relative to the published baseline. Both applied cleanly. The resulting local tree is `30f185efac33e23ec82721ce14512dd3bebee5ea`. The comparison contains 92 non-documentation paths. No branches were merged. A trial integration of the documentation also found overlapping edits to DECISIONS, HANDOFF, LOG and TASKS. Preserve the entries from all three branches during integration. The separate hosted builds do not certify the combined tree.

## Findings

- **Archive.** Owner conversations remain eligible beyond the seven-day cutoff. The recent network list still has a 50-task limit. Status revisions protect against stale updates. The legacy repair requires the same task, project, state and timestamps. Both the executor and the other personal computer passed the old-task archive tests. Newer status and older history were exercised. No real conversations were modified.
- **OpenAI API.** In both browser engines a saved, previously archived acceptance record showed the API host, provider and selected model on the project computer's row. The displayed value was 69.9 tok/s. This reused saved data with no new API request. The regression test corrected buffered rates using output tokens divided by full request duration and omitted a rate when duration was missing. The number describes request throughput, including waiting and reasoning.
- **Harness.** The combined tree passed 74 focused Go tests overall, including archive, API routing, telemetry and review protections. The checks include ignored discovery commands, failed checks, preservation of correct drafts and reply format. The [last experiment](2026-12-22-t538-exact-count.md) remains excluded. These checks do not establish that the model solves every task correctly. No new five-way comparison was run.
- **Dictation.** The [desktop acceptance report](2026-12-22-t461-desktop-dictation.md) separates the file-backed device from real microphones. Model downloads use pinned digests. The recording path uses the local authenticated handler and per-request temporary audio. The tests do not establish microphone access on a particular desktop session.
- **Dust.** See the [real photograph](2026-12-22-t519-dust-photos.md#real-photograph). Paired and direct output matched. Real scale, surface appearance and an importable mesh remain unverified.
- **Upgrade.** The Windows and Linux fixture checks exercised both updater generations with disposable keys. The macOS stable job included a fresh install and recovery. No release signing key was used here. Production signing, a combined signed upgrade, and inspection of shortcuts on physical desktops remain open.

## Validation

The original Windows check for the API branch timed out in coordinator shutdown. The same split-layout test passed three isolated local race runs on the combined tree. The first combined browser pass completed all 27 Chromium scenarios. Four WebKit scenarios reached the five-second deadline on controls, composer commands, update watch and switching. The repeat uses the same scripts and deadlines.

All 27 WebKit scenarios passed on the full WebKit repeat. The combined tree passed module verification, vet and the full race suite with both Go 1.27.5 and Go 1.25.0 on macOS arm64. The Go 1.25.0 linker emitted warnings but all tests passed. The separate Windows check on #424 also passed on rerun. Binaries and tests cross-compiled for macOS arm64 and amd64, Linux amd64 and Windows amd64. These are local results. The separate desktop branch passed a second full macOS check. The new opt-in acceptance test also cross-compiled for Windows and Linux with a placeholder recognizer. Native execution is tracked on [#427](https://github.com/kolotiloff/kotel/pull/427).

The earlier [audit](2026-12-21-t538-audit.md) remains the basis for the stage scores. Keep the desktop and update areas at 7/10 until device and combined upgrade verification. Do not treat this report as approval to release.

## Integrated candidate

The earlier audit used a detached tree. The subsequent integration on `integration/t-461-t-519-t-537-t-538-t-539` preserves the history of all four source heads. At `935b9ef775eaf47d47754a482954f73c12db5506` the ancestors are #424 at `1ceac2ef`, #425 at `a413593d`, #426 at `134b916e` and #427 at `48d3c389`. The diff against the audited tree consists of documentation, CI and two dictation test files. Product sources match. The documentation includes D-571 and D-580 in sequence with the Harness decisions. The integrated branch leaves 1.0.48 on main.

### Hosted Mac queue

In the [last desktop run](https://github.com/kolotiloff/kotel/actions/runs/51128128825), 14 checks succeeded. GitHub cancelled both macOS 15 jobs before setup. Neither was assigned a runner or recorded any steps. The [minimum Go job](https://api.github.com/repos/kolotiloff/kotel/check-runs/157891500566/annotations) waited 902 seconds and the [stable Go job](https://api.github.com/repos/kolotiloff/kotel/check-runs/157891500849/annotations) waited 903 seconds. Both annotations identify a shortage of hosted ARM64 capacity and failed assignment attempts. Extending the 45-minute execution limit would leave that queue problem in place. Keep the two Mac checks required in the workflow and distinguish a local pass from a hosted one.

### Package checks

The integrated code cross-compiled for macOS arm64 and amd64, Linux amd64 and Windows amd64, including test binaries. On Apple Silicon, the same desktop build steps as the stable Mac job produced a verified application and ZIP. The job uses test version 1.0.20 (249). A clean start, background client reuse after window closure, queue preservation on reopen, stalled child recovery, single replacement, explicit quit and parent loss passed without model calls. The two command-line preview archives passed checksum, clean install, running-client refusal, stopped-client upgrade, duplicate prevention and outbox preservation checks.

For the signed transition, rebuild 1.0.48 (349) at `33509ae1` and the candidate at `935b9ef7` as `0.0.0-preview.350` with the same disposable public key in isolated source copies. The signing tool verified the local archives and manifests. The old updater accepted the candidate. The Mac fixture replaced the full bundle, verified its signature and name, retained the queue and coordinator identity, and preserved window preferences across upgrade, edit and restart. Both versions reopened the edited profile. A separate local broker request produced the expected Mac refusal with the original device identity intact. This exercised the historical updater and bundle replacement without production signing, an actual Sparkle UI run or publishing. The temporary signing key was discarded. The owner will test physical microphones.

Both local macOS arm64 runs of `scripts/check.sh` passed on the integrated revision, including module verification, vet and the full race suite with Go 1.25.0 and 1.27.5. Go 1.25 emitted linker warnings. See the integration pull request for the separate hosted run.
