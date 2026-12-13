# Program audit and staged refactoring plan · 12 December 2026

T-464 incorporates the T-443 integration review and the first T-463 lifecycle fixes. Baseline 0264f7d, build 268. This is an engineering candidate. The signed upgrade pilot is still open.

## Coverage and limits

We inventoried 371 source and script files (104,324 lines) across 23 groups. All groups were scanned. Manual tracing concentrated on the paths below. The inventory is a size and scheduling measurement. It does not establish line-by-line review of the entire product, a complete security assessment or runtime coverage on every desktop. No working chat, paid model, live peer or installed application was used as a test target. Historical results were read in query-only mode. Published examples omit private data.

| Source group | Files / lines | Review and remaining evidence |
|---|---:|---|
| cmd/messenger | 30 / 4,610 | Startup, explicit quit, reconnect, update and native desktop callbacks. Test secondary launch and actual window buttons on each OS. |
| cmd/package-preview | 1 / 247 | Build and isolation boundary. No signed package was produced. |
| desktop/macos | 7 / 2,408 | Window delegate, input pipe, preferences, recording and update timers. Typechecked. A native permissions and relaunch run remains. |
| adapters, cliprobe, modelcatalog | 30 / 6,311 | CLI selection, effort, arguments and terminal events. Live protocol drift remains possible. |
| benchmarks | 5 / 1,929 | Participant discovery through trial execution, persistence, history, report and rendering. Second pass covers all 16 built-in exercise contracts, new grading rules and history migration. |
| broker | 19 / 7,916 | Batch receipt, quota, presence, legacy protocol and HTTP failure fixtures. Historical server logs unavailable. |
| buildinfo, distribution, selfupdate, updatefeed | 11 / 1,759 | Version selection, runtime copies, signature boundary, restart and stall timers. Existing release gates still apply. |
| control | 1 / 1,492 | Local command dispatch, startup and explicit exit. Keep existing shutdown semantics for restarts. |
| core | 84 / 25,906 | Shared card authority, readiness, task state, install ledger, endpoint reads. Deeper transaction and recovery audit remains. |
| diagnostics, journal | 7 / 725 | Checked how discovery and evidence feed the affected flows. The final pass traces CLI selection, helper cleanup, rotation and network log sharing. Review other exports and retention on target devices. |
| localagent | 12 / 3,701 | Prompt, loop control, editing, process execution, output and package resolution. Test real tool-using local models in a dedicated acceptance session. |
| localui | 29 / 23,228 | Authenticated APIs, settings, startup, notices, composer, agents, downloads, benchmarks and polling. Browser checks use synthetic data. |
| mcp | 14 / 4,165 | Coordinator visibility, command waits and relay deadlines. Exercise real project bindings during the pilot. |
| platform | 32 / 1,580 | Group observation, cancellation, lock and durable-file retries. Windows jobs require live validation. |
| speech | 7 / 622 | Device and synthesis deadlines, playback errors and browser race fixtures. No microphone or loudspeaker acceptance. |
| supervisor | 52 / 14,351 | Benchmark, launcher, installation, readiness, shutdown, proxy and window watch. Real network and GPU drain remain open. |
| scripts | 30 / 3,374 | Build paths and timer scan. Release publishing was out of scope. |

Reproduce the count with the union of tracked and unignored files under cmd, desktop, internal and scripts. Select .go, .swift, .js, .mjs, .cjs, .py, .css, .html, .sh and .ps1. Exclude Go tests and scripts named check-window-*. Count split lines. The [timer inventory](2026-12-12-timers.csv) identifies the snapshot by path, line and operation. It counts direct time.Sleep, After, AfterFunc, NewTimer, Tick, NewTicker, setTimeout, setInterval, asyncAfter, Thread.sleep and Timer.scheduledTimer occurrences, excluding comment lines. It does not count indirect waits, SQL lock contention, network latency, context deadlines, CSS transitions or time in external processes. Two occurrences may share a line.

## Findings and changes

### P0 · Integrity of benchmark results

A two-participant run stored as completed had 18 trial slots, five passes, two scored failures, eleven execution errors. One participant had no scores. A launcher relied on the shell search path instead of the executable registered for the desktop. A missing executable made every trial of that participant fail before inference. The chart omitted absent scores, allowing a misleading winner.

- Resolve enabled registered programs and their profile environments at execution. Refuse stale or duplicate selections. Construct fresh, provider-specific commands with separate model and effort. Require a terminal event and successful exit. An unconfirmed command never triggers another model invocation.
- Select the exact shared endpoint for remote participants and retain per-computer serialization to avoid competing for the same GPU. Include active benchmarks in the work-based sleep assertion. Closing a laptop can still suspend work.
- Only passed and failed trials contribute scores. A scored zero stays visible. Execution errors and missing slots do not become scores or performance samples. Suppress ranking on incomplete sets. Recalculate historical coverage on read. Preserve the original trial records.
- The old local trace recorded a loop stop in the first model turn twice. Multiple identical tool errors in a batch were counted as separate attempts before the model received feedback. Count them once per turn. A missing edit field can no longer silently empty a file. Isolate benchmark instructions from the worker report protocol.
- Query-only replay through both compact and detailed readers agreed on the two rows (5/2/2 and 0/0/9 for positive/zero/error). The original tool arguments are unavailable. There is no evidence to relabel the two scored failures as passes.

The catalog supplies small Kotel exercises. A missing summary artifact and a missing literal FIFO expression were the two negative checks in the sample. Keep the old evaluation in history. A new grader cannot reconstruct those workspaces.

#### Second pass on grading and progress

- Store a separate grader version. Existing runs migrate as version 1. New version 2 exercises require observable outputs. Compare completed runs only within the same version and set of exercises. Do not compare these percentages to public leaderboard scores.
- Verify structured outputs, explicit false fields, required keys, duplicates, trailing values, size limits and file type. Check the three source repairs with bounded behavior probes. The Go checks use parsing, type checks and a restricted evaluator. The Python check uses the [parser dependency](../licenses/gpython.txt) and a numeric token bucket evaluator. Neither launches submitted code. Unsupported constructs may remain unscored. These checks cover the stated inputs and supported language subset, with no general correctness guarantee.
- The supervisor owns the run. Closing the dialog, dismissing a notice and losing the WebView never dispatch cancellation. The main window probes active progress on load. While a job is active and the dialog is hidden it reads only the in-memory snapshot every 1.5 seconds. It reads the final record once on transition and associates it by run ID. A failed read does not cause resubmission. An idle probe creates no SQLite file.
- Keep the active count and the chat activity mark in the upper corner. Respect reduced motion and notification settings. The action opens the tracked result. Partial, interrupted, stopped and failed runs have distinct feedback. Explicit desktop quit still cancels the job. Losing power or closing the laptop can interrupt it.

### P0 · API and process lifetime

The primary close action could hide the window or leave the independent client alive. An explicit desktop command now distinguishes an owner quit from EOF, preview closure, an update or a failed second launch. Minimize uses native OS behavior. Closing one task window retains the main app. The existing explicit restart-dialog choice to leave work running remains separate.

On owner quit, prevent new dispatch, cancel benchmark work, shut down managed models and the proxy, and stop workers under verified ownership. Check identity again before escalating. Never derive success from elapsed time or a lone PID. D-021, D-108, D-120, D-147 and D-370 still govern receipts and reservations. Tests observed a real sleeper exiting, termination resistance and a stale identity refusal. A separate isolated control socket accepted desktop-quit and stopped serving. Unknown ownership, an unresponsive old client and OS-level failures still need operator-visible diagnostics. Never target a separately launched server.

### P1 · Preferences and interface

Browser storage depends on origin and can disappear when the port or web view changes. Some settings had a second native store. A dark preference was present in the examined profile, so a specific signed updater deleting that choice has not been demonstrated.

Use an authenticated, per-data-root file with atomic replacement, a key allowlist and serialized batches of changed keys. Read it before language and appearance initialization. Import existing explicit native and browser choices on first use. Keep tokens, draft contents, pending operation IDs and unrelated browser data out. Preserve project settings, installed agents, model and sleep settings in their existing stores. Lost browser data from an already inaccessible origin cannot be reconstructed. Failed reads and saves have visible errors.

A compiled desktop test caught two regressions in the candidate. The window still accepted three older layout names, but the profile endpoint expected JSON and rejected an entire import containing a legacy layout. Accept grid, stack and columns only for that key. Filter damaged legacy entries before merging, preserve the originals and keep strict request validation. The native frame load event could also arrive before the profile promise resolved and leave a ready chat behind a loading mark. Embedded panes now read the main window profile and wait for initialization before presenting their contents. A detached window loads its own profile.

General opens first, followed by supported dictation and speech controls and Notifications. Projects, Agents and Network follow a divider. The download roster shares engine-row spacing, actions, wrapping and cancellation states. Compare normal and narrow layouts in a running preview.

The composer owns message, attachment, recording and playback feedback. The upper corner owns application outcomes and durable notices. Use distinct information, success, warning, error and progress shapes. Temporary notices share eight seconds in automatic mode. Progress, required acknowledgements, copyable recovery commands and persistent form validation keep their individual completion rules. A replaced notice must survive its predecessor's timer. See [UI rules](../UI_STYLE.md).

### P1 · Harness installation and execution

The real wrapper advertised a placeholder as the entry point when package lifecycle scripts were disabled. Running it as a script failed. Resolve the matching native platform package and version in the staged installation, check executability, use the same entry for probing and execution, and retain script entry support. Keep integrity checks and disabled package scripts. Check independent installed versions concurrently. Bound output, require terminal evidence, and join the child on cancellation.

Both supported external packages were installed and exercised in a private directory with temporary package tooling and a local, deterministic streaming endpoint. Each returned the expected text and usage. The built-in path passed the same exercise. This validates plumbing, without measuring inference or comparing coding quality. The second pass parses stdout while the executable runs. The reader limits the whole stream to 16 MiB, each event to 4 MiB and answer text to 1 MiB. Keep usage across steps and discard intermediate text on a tool call. Malformed output, incomplete termination, over-limit streams and process failures cannot confirm success. External time to first token remains unavailable without provider evidence.

One external runner made two inference requests for a single synthetic answer. The first generated a title for a disposable session. Pass a fixed title at launch. All three repeats then produced a single request, the same answer and the expected input and output counts. Tool calls can still require multiple turns.

### P1 · T-463 CLI lifecycle

Stored paths and completed setup operations outlived a removed executable. Recheck availability in the roster and readiness, invalidate the authentication cache on registration, allow an explicit reinstall when a recovered file disappeared, verify a reported version and deduplicate outstanding requests. A stale remote claim becomes unknown. A timeout never grants a second attempt. Remaining matrix includes package-manager removal, custom path relocation, version rollback, remote sign-in, same-network and cross-network updates on all OSes.

The second pass rejects stale timestamped install requests after five minutes in transit. Older unversioned installation messages remain compatible. An update never switches from a missing registered executable to another installation. Verify the post-update version. A downgrade, cancellation or unconfirmed result must not appear as success. Desktop probes, installers and updaters now share the child-group runner.

### P0 release gate · T-443

T-441 and T-442 were already integrated at the baseline. Reviewed retained shared cards, archive-only local removal, launcher-disabled readiness and exclusion from idle recommendations. Keep broker acknowledgement separate from executor confirmation. The TLS batch fixture now exercises HTTP 500 before commit alongside 502 after commit and legacy 404. Verify zero confirmations and no implicit single-message fallback on 500. Preserve operation identities when testing delivery after transport recovery. Quota and unrelated-peer progress fixtures also ran.

The [signed pilot](../RELEASE_PLAN.md#task-and-network-recovery-rollout-t-443t-446) is required to close T-443. Upgrade one Windows and one Linux 1.0.31 installation in place, with macOS observing. Check one client per profile, history, identity, sign-ins, MCP, launcher-off and resource-wait reasons, connected cancellation, queued cancellation across disconnect, and archive state from each device. Capture separate broker and executor evidence. Synthetic failures cannot explain the historical outage.

## Latency and artificial waits

The CSV is a snapshot from the first pass at f618ea8, before moving declarations. Of 125 direct sites, 67 retain a concrete deadline or interaction purpose, 44 need measurement, six now share notice timing, three have less work or overlapping polling, four are candidates for event-based replacement and one belongs to a test helper. Eight are direct Go sleeps. The count describes code locations, not cumulative delay.

| Sites | Effect | Action and validation |
|---|---|---|
| 35 | CLI update status waits 1.5 s per check while waiting or running | Wake the local worker at enqueue and wait on a change signal with a three-second fallback. Only a legacy supervisor without wait support requires a 1.5 s client pause to avoid tight polling. |
| 69–70 | Successful update paths wait 1 s for the UI or response | Replace with an acknowledged handoff and bounded fallback after signed upgrade tests. Keep restart visible. |
| 113 | Command response has a 50 ms head start before shutdown | Removed the sleep. The control server writes the reply before invoking the stop callback. Tested both shutdown commands with a callback that cannot finish until the caller gets a reply. |
| 6–7, 82–84, 118 | Other direct sleeps wait for socket closure, OS locks, durable writes or group emptiness | Preserve the evidence check. Measure contention separately. |
| 52–63, 68, 123 | Main, embedded and server watchers can multiply work by pane count | Avoid overlapping polls and read only endpoint state for the 250 ms fingerprint. Measure idle panes below. Instrument query counts and coalesce work by data revision before removing recovery ticks. |
| 72–77, 86–88, 98–99, 110, 115 | Polling, wakeups and backstop timers affect queue visibility and cancellation | Measure enqueue, broker receipt, worker acknowledgement and first output separately. Retain recovery ticks until loss and reconnect fixtures pass. |

Removed an unconditional 400 ms UI startup delay and a redundant request. Avoid loading full endpoint presets and API keys on each fingerprint or reconstructing local task state for a remote-only view. The history reader replaces a per-run trial query with one compact batch in addition to the run list.

On Apple M4 Pro, darwin/arm64, Go 1.27.5, use the same BenchmarkHistory fixture at 0264f7d and the candidate. Fifty runs, two participants and nine suites each. Run compiled tests with one Go execution thread and a one-second measurement window, alternating order in pairs for six samples per version. Other tests ran concurrently. Medians below describe this query only.

| Version | ms / read | B / read | allocations / read |
|---|---:|---:|---:|
| Baseline | 5.440 | 2,177,493 | 30,628 |
| Candidate | 2.094 | 852,505 | 15,770 |

About 2.6 times faster and 61% fewer bytes allocated per history read. Reproduce with go test ./internal/benchmarks -run '^$' -bench '^BenchmarkHistory$' -cpu=1 -count=6 -benchtime=1s. Measure end-to-end p50 and p95 separately. Do not add together waits on independent goroutines.

### Local desktop observations

Compiled the client at 0264f7d, created 50 legacy runs with 900 synthetic scores and selected dark, Source Sans 3 and automatic notifications against a light OS in WebKit. Replaced the process with the candidate using the same isolated profile, then relaunched with fresh browser storage and conflicting native defaults. All IDs and scores matched, all 50 runs were graded as version 1 and the three preferences survived. Repeated with a legacy stack layout and a malformed audio value. The layout persisted and damaged data stayed out of the profile. Native preferences were simulated. This does not exercise signed installation or platform keychains.

Over 30 sequential reads in that last fixture after warmup, the full response reserialized to 56,590 UTF-8 bytes with a median of 5 ms and p95 of 13 ms. An idle progress response measured 36 bytes, 1 ms median and 2 ms p95. These are different operations. An active response also carries the current step. The closed dialog made one probe at startup and none in the following 60 seconds of idle time.

A second WebKit fixture used four cancelled local tasks in a private project and one or four visible conversations. After settling, observed each for 60 seconds. The CPU and resident memory figures cover the desktop bridge and supervisor only. Summed resident sizes can include shared pages. Request counts measure local HTTP calls, bytes are completed response bodies within the sample. Other tests ran concurrently.

| Visible panes | Local requests | Response bytes | CPU seconds | End RSS (MiB) |
|---|---:|---:|---:|---:|
| 1 | 83 | 34,115 | 0.23 | 53.7 |
| 4 | 101 | 62,996 | 0.37 | 58.0 |

The additional 18 requests were ten window change watches and eight window reads. Neither sample made a benchmark request. Both made 24 update progress reads and 20 metadata notice reads. In a separate regression test three simultaneous updater callbacks started three concurrent reads. Serialize them and merge pending callbacks into one follow-up. Measure renderer CPU, disk I/O, SQL calls and response time under sustained output before changing polling periods.

### Third pass on rapid exit and panel reads

In two isolated desktop profiles, alternate dark and light themes, fonts and notice dismissal modes. Request owner quit immediately after the three changes and read the persisted values in a fresh browser context. Before the fix, WebKit lost at least one choice in 6 of 6 trials and Chromium in 3 of 6. The theme itself survived these trials. This reproduces lost trailing changes and does not establish the cause of every theme reset during an update. After draining pending writes, all 12 matched on each of two passes.

The owner window finishes active project edits, waits for settings writers and drains the profile queue before quit. Rapid sleep mode choices now persist in order. A five-second fallback only applies if the renderer fails to finish in time. It cannot guarantee persistence in that case. An isolated AppKit window using the application's close methods and a nonpersistent WebKit view closed four times through the native close action. The three restarts retained all three choices. This covers the close path separately from a signed application update.

Repeated the WebKit fixture above for 60 seconds per case on each build. Measurements include the main window. The main window and visible embedded chats with healthy change streams now share matching recovery reads within one tick. Match the complete query including history version, copy the response for each consumer and discard it after that tick. Change events, task feeds and manual requests remain independent.

| Visible panes | Total requests before → after | Window reads | Change watches | Response bytes | Bridge and supervisor CPU seconds |
|---|---:|---:|---:|---:|---:|
| 1 | 83 → 79 | 8 → 4 | 10 → 10 | 34,067 → 19,739 | 0.22 → 0.23 |
| 4 | 101 → 89 | 16 → 4 | 20 → 20 | 62,979 → 19,731 | 0.30 → 0.30 |

The four-pane case transferred about 69% fewer response bytes. CPU time showed no measurable improvement in this sample. No benchmark probes or failed HTTP requests occurred. A separate test with four chats across two projects verified one read per project on a matching tick and only one task feed refresh for a change in that task. Both new scenarios passed three consecutive runs per engine.

### Fourth pass on update handoff, CLI lifecycle and network readiness

**Preferences and restart.** One non-string value in an otherwise valid preferences object caused the entire read to return 503. Decode recognized fields independently and retain unknown fields on disk. Whole-file syntax errors still block writes. A missing native appearance or font no longer injects a fictitious choice during the first import. A profile can recover only values still available from a saved source. This evidence does not identify the cause of every reported reset.

Wait for pending edits before the final native relaunch, including a deferred menu choice. The window and the private HTTP server have separate lifetimes on Windows and Linux. Preserve the distinction between owner shutdown and update handoff. Flush before a browser-initiated update or language reload too. Two quick update requests during a pending write produced a single installation request.

- Two pairs of local macOS updates exercised the actual Sparkle installer under a separate bundle identifier with test signatures, nonpersistent web views and the application’s preference and updater methods. The first retained dark appearance on a light web view, font and dismissal mode. In the second, changing these values at the last moment delayed the deferred handoff by 1.35 seconds for two intentionally delayed writes. The replacement displayed the new choices and its executable matched the staged file.
- The separate signed-install check used the published arm64 1.0.31 package, its verified signature and a locally signed development candidate. The test seeded all 21 profile keys plus a field unknown to this build, the first-run choice, default model and computer order. Two independent desktop bridges verified the profile, a single edit, retention of unknown data, queue contents, original events, coordinator connection and computer identity. The two-client test observed the expected refusal of a remote update on macOS and retained the device and broker identities. Local inputs came from a verified download and a source archive at its recorded revision. Production signing and the Windows/Linux pilot remain separate gates.
- A repeat fetch of an identical chat replaced the response object while leaving its cached reference behind. A later scroll could then be lost. Both engines returned to pixel 2044 instead of 120 under a forced repeat fetch. Updating the cached snapshot without redrawing restored 120 in both.

**T-463.** A registered launcher that disappeared while returning a valid version could report already installed. A probe failure could trigger a second invocation. Probe once and verify that the file is still executable with the same identity, size and modification time. Keep an uncertain result unknown. An explicit new request may rediscover or reinstall a confirmed missing launcher. An update remains tied to its registered path. Two local peers with a synthetic installer exercised initial installation, existing detection and removal followed by installation at a new path. The disabled state survived. Check a claimed update against both versions on receipt and on read. A downgrade, an unorderable pair, or different hashes on the same date cannot establish an upgrade.

**T-443.** A TLS fixture dropped the first cancellation connection before the broker committed. Withheld the executor reply to check the intermediate state. Three synthetic workers each launched once and produced 16 ordered fragments. The origin retained the queued stop, recorded broker acceptance and waited for the executor's confirmation before showing cancellation. Worker reservations cleared through normal shutdown. Run the opt-in supervisor test TestRemoteWorkerTiming with KOTEL_REMOTE_TIMING=1 and KOTEL_REMOTE_SCENARIO=offline-cancel.

**Timings.** The reporting loop could wait for the 15-second heartbeat after connection or a change to task acceptance. Wake that loop on committed changes to connectivity, readiness, project folders or agent registration and availability. Keep the existing periodic fallback. In paired local runs the observer actively refreshed the roster. Times measure completion of both client connections to the first visible accepting executor. The simulated transport delays began after readiness.

| Local scenario | Before | After |
|---|---:|---:|
| Connected cancellation | 15,203 ms | 9 ms |
| Cancellation across a lost connection | 15,244 ms | 28 ms |
| Older broker endpoints | 15,247 ms | 11 ms |
| Asymmetric delay | 15,174 ms | 8 ms |

The four samples do not include an idle observer's own refresh schedule, a wide-area link or live inference. The older broker still took about 3.1 seconds from submission to worker entry in this run. Keep legacy polling compatible until the old broker path is measured separately.

**Fourth-pass verification.** The full macOS check with the race detector passed. After the final edits, vet and 37 focused race tests passed on the local toolchain, and the same 37 tests passed on Go 1.22.2. All 21 window scenarios passed in each of Chromium and WebKit. Rechecked both cancellation cases, the signed macOS bridge, the standard build matrix and additional Linux and Windows arm64 builds. Cross-compilation does not verify native window behavior.

### Fifth pass on benchmark evidence, harnesses and model settings

**Completion.** A truncated stream could leave plausible text or half a tool call. Reject malformed events, missing terminal evidence, explicit failure, token limits and empty replies. Accept a terminal sentinel immediately, even on an open connection. A supported finish reason followed by EOF also works. A buffered reply has no observable first-token time. Keep the worker's usual summary behavior in chat. In a benchmark, exclude personal skill paths and reject an empty last turn, a repeated tool loop or an exhausted step budget without an extra summary request.

**Comparisons.** Local settings for effort reached the built-in runner. Neither external runner used them. List each installed external configuration once. Resolve older profile IDs without duplicating a participant or changing previous results. Show ties, withhold speed rankings without full sample coverage and show a dash for unknown costs. Read lightweight progress while the dialog is open and fetch history on a trial or run transition. Align interrupted detail and list status on read. Preserve the recorded run. A repeated exercise cannot stand in for a missing one. A shared model now uses the configured engine and the server's advertised model ID. A local proxy fixture went from HTTP 404 to a successful discovery and completion request with the intended effort.

Two isolated runs each scheduled two participants on nine exercises. The first kept nine unconfirmed CLI trials and two broken streams separate from seven measured zeros. The second completed all 18 grades, one pass and 17 zeros. The compact and detailed views agreed in both cases. These runs used a synthetic CLI and server, independent of the owner's earlier results.

**Installed harnesses.** In isolated directories, installed both supported packages, checked their versions and repeated a clean install. A successful exit alone could publish a mismatched executable. Check the actual version through a bounded process group before selecting a staged or existing package. The mismatch fixture retained the previous version.

- Twelve single-turn runs used the three real runners, two requested effort levels and two repetitions. Each made one model request. The fixture reported ten input tokens including four cached, plus two output tokens. One adapter previously reported only six input tokens and both external adapters lost the cache count.
- Each runner then had to read an actual fixture file with its own tool and return the result to the local server. Both external adapters had undercounted the turns. All nine runs and three more after a clean installation reported two requests, two turns, 20 input tokens including eight cached and four output tokens. These checks tested execution and accounting with synthetic responses. They do not measure inference speed or quality.

**Settings.** Renaming a model or agent could reset options absent from the form. Preserve the engine path, automatic context selection, manual unload preference, model override, effort, step and timeout limits and access settings. Honor explicit false and zero values. Drop a saved key on a server change. Ignore obsolete inspection results. A late readiness callback updates runtime fields only if the launch configuration still matches. It cannot recreate a deleted endpoint or replace concurrent edits.

**Latency and downloads.** During a transfer, the 500 ms read now gets just the active transfers from memory. Refresh the full roster on a change in the set of transfers and support older clients. A delayed roster response replaced the cancel button while the user was interacting with it. Skip the extra read when opening the cloud tab and keep the same button and keyboard focus for a matching transfer. The window check explicitly refreshes the roster before cancelling at 75%.

| Local measurement | Earlier | Revised |
|---|---:|---:|
| Response with eight endpoints, eight agents and one transfer | 5,165 bytes | 154 bytes |
| Median snapshot and JSON encoding time | 293.862 μs | 1.051 μs |
| Median allocations per snapshot | 1,426 | 12 |
| First readiness check returning 503, second returning 200 | 300.9–302.1 ms | 26.2–26.6 ms |

Snapshot results use five single-CPU samples of 500 ms each on an Apple M4 Pro with BenchmarkDownloadRefresh. The four readiness pairs use a loopback server. Probe after 25, 50, 100 and 200 ms, then every 300 ms. This increases early polling for a slow launch. For a launcher that exits successfully while its server stays up, the second probe previously fired within a millisecond and now waits about 26 ms too. These figures exclude actual model loading, file transfer and network latency outside the machine.

**Fifth-pass verification.** The full macOS check with the race detector passed during this pass. After the follow-up edits, vet and 62 focused race tests passed on Go 1.27.5 and the same tests passed on Go 1.22.2. Of 21 window scenarios per engine, Chromium initially failed the cancel target check. Reproduced with a delayed response, fixed the refresh and added the focus assertion. The affected scenario then passed three consecutive runs in each engine. The other 20 had passed in both. Verified compilation for both architectures on macOS, Linux and Windows. Native Windows and Linux behavior and live model results remain unverified.

### Sixth pass on CLI removal and remote execution

**Discovery and new tasks.** A desktop scan missed custom installation directories. A saved registration could still appear in the coordinator and accept a new task after the executable disappeared. Reproduced both failures. Shared the directory lookup and native Windows package resolution. The desktop can now list programs without opening the independent doctor status socket (up to 750 ms on a stalled socket). A generic command named `agent` on PATH is insufficient for automatic installation discovery. Local listing and task admission check the registered program on the executing computer. Keep models, profile, pause state and history for an explicit reinstall.

**Version and sign-in.** Replacing the launcher during either probe could report the old version with a valid sign-in. Compare file identity, mode, size and modification time across probes, including the script for a versioned runtime. Check that identity before reusing the two-minute authentication cache. The card uses only the result for its selected CLI and environment.

**Terminal and window.** A simulated npm returned success while leaving the CLI in place. A second Homebrew prefix received the removal command for the first one. Both cases failed before the fixes. Resolve the target independently in the terminal, compare with the selected path, ask for confirmation, verify the package location and check the result on disk. Only the matching attempt can publish an outcome. Separate installation scripts and receipts by attempt, with legacy receipt support. A successful removal refreshes the card even without a focus change. No background retry follows a missing receipt. A five-minute polling budget applies only while awaiting a result. Focus checks still pick up late responses. Removed the permanent two-second timer and a redundant refresh on focus.

**Network.** An incoming CLI request and the outgoing reply could each wait for the next three-second tick. After a successful commit, signal the appropriate worker or sender. Keep periodic recovery and drain coalesced work. Reject malformed commands and mismatched operation IDs. The paired-client test submits each operation twice, verifies a single update and confirms that an update never switches to another installation on PATH. Explicit installation can rediscover that copy.

| Remote operation | Before (ms) | After (ms) | Repeat (ms) |
|---|---:|---:|---:|
| Check existing installation | 5,839 | 312 | 274 |
| Update 1.2.3 to 1.2.4 | 5,997 | 98 | 95 |
| Reject update of missing registration | 2,983 | 46 | 33 |
| Discover replacement on explicit install | 6,012 | 262 | 265 |

Timing used two isolated clients on one Mac, a TLS broker on loopback, a synthetic POSIX CLI and the race detector. The worker ran its normal network and install loops. Time runs from the first host flush until the host sees the final status, with 10 ms between host checks. One sample per cell. Internet latency, real package downloads and background host polling are outside this measurement.

**Verification.** The full macOS race check passed during this pass. Follow-up vet and 112 tests with race detection passed on each of Go 1.27.5 and Go 1.22.2. Four Windows-specific tests were skipped on macOS. All 22 window scenarios passed separately in Chromium and WebKit, including cancellation, changed selection, failure, success, notice count and reinstallation with a paused agent. Cross-compiled executables for both architectures on all three operating systems and tests on the four standard targets. Native PowerShell, physical devices and cross-network acceptance remain open.

### Seventh pass on storage recovery and live reads

**Failed writes.** A deferred constraint failed at commit, but the next read still saw an uncommitted pause. The next write failed because the connection still had an open transaction. Pin the connection through commit or rollback and discard it if either fails. Keep the D-185 exception for a failed begin. A separate fixture committed a project and failed the machine route at commit. No launch escaped. Resubmission of the same explicit operation for the CLI task published one route for its one original intent. The two files retain the D-188 publication order.

**Startup and restore.** A rejected queue used to change its journal header. An interrupted upgrade could publish columns and model migration markers without a matching final schema version. Read the version and generation selector together. Check version 4 only for a sealed selector. Check the ordinary queue again inside the upgrade transaction. Inspect each table once per pass and apply changes in one transaction per queue or machine database. For an interrupted move of local task settings, recover matching and disjoint copies before or after the old table was dropped. Refuse conflicting copies and leave both intact. The project catalog, worker and event reader now verify the project marker, name and computer before accepting a file. A failed event read keeps the previous cursor.

**Window activity.** Six reads could request a writer lock and fail while a worker had a transaction open. Tested the window, activity, feed, task list, single run and run list with another connection holding a write and a 1 ms busy timeout. Use a direct query or a deferred read transaction. Resolve task and run history through the owning project. Use the model already present in each window row. Look up an existing computer ID without starting a write.

**Model activity.** Presence previously decoded all stored task settings once for every endpoint and read candidates individually. Read queued and running local tasks by project, then retrieve their bindings in one batch. Withhold an idle claim on missing, mismatched or unreadable active settings. Ignore corrupt completed history for this query. Load the original endpoint, model and current unload flag using the catalog that verified the run. This removes two writable database opens in the split worker path. A changed remote address cannot receive the old profile's key through the new profile. The supervisor records a managed runtime's actual port before launch, including when the editable profile already shows the new port.

**Window settings.** Injecting a failed initial profile read suppressed later explicit edits. Both engines reproduced the loss. A warning now leaves later edits enabled and startup import disabled. After changing the theme and opening a clean origin, the theme was dark and the original font and dictation language were intact. Reject null fields and preserve unrelated keys on disk. Share file sync, replacement and directory sync for window settings, machine order, default model, setup dismissal, sleep mode and the installed harness version marker.

| Local operation | Baseline median (ms) | Candidate median (ms) | Baseline p95 (ms) | Candidate p95 (ms) |
|---|---:|---:|---:|---:|
| Create and close a queue | 54.88 / 55.19 | 37.98 / 37.75 | 57.56 / 60.98 | 38.38 / 38.53 |
| Reopen and close the same queue | 3.42 / 3.43 | 1.79 / 1.90 | 3.68 / 3.79 | 2.15 / 2.19 |
| Open a machine catalog and two projects | 3.57 / 3.25 | 2.98 / 3.27 | 3.98 / 3.90 | 3.63 / 4.32 |

Compiled the same isolated test fixture against 6bcc87e and the candidate on Apple silicon with Go 1.27.5. Each cell gives two runs of 31 operations. Reversed the order in the second pair. Cross-builds had finished and race tests were still running. No consistent improvement for the two-project case. An earlier candidate-only sample during simultaneous builds and tests took 66.15 ms to create a queue, 3.17 ms to reopen it and 5.97 ms for the split layout. These timings depend on machine load.

For model activity, a synthetic project held 1,200 task snapshots with eight running tasks on eight endpoints. Compared the old per-endpoint loop and the grouped lookup in one process, reversing order and checking identical references across 16 pairs. Median time fell from 106.06 ms to 0.103 ms, with observed maxima of 111.40 ms and 0.192 ms. A separate run under build load measured 166.79 ms and 0.120 ms. This measures only the lookup. Window rendering, model generation, network delivery and complete startup are outside these samples.

**Verification.** The full macOS race suite passed during this pass. After the follow-up changes, vet, all core tests and the same 73 focused race tests on each of Go 1.27.5 and Go 1.22.2 passed. The older toolchain initially produced a child executable that the local macOS loader rejected. Use the external linker and omit the post-link build ID rewrite on the temporary integration binary. The resulting executable passed signature verification. A compiled supervisor and worker completed a local chat and resumed it against a simulated streaming server on both toolchains. All 22 window scenarios passed in each of Chromium and WebKit. Cross-compiled all six desktop binaries and tests on the four standard targets. A physical storage failure, native Windows and Linux upgrades and live inference remain unverified.

### Eighth pass on chat and pane lifetime

**Replies.** Switching projects erased the old composer. Sending in one chat blocked the next chat and a delayed failure could replace its status. A reply in a closed embedded tab could lose both the draft and its result. The owning window now submits the request and routes the result by task. Keep unsent text, attachments and selection in memory while the window stays open. Roll back pending queue previews before saving. An acknowledgement clears only that task. An unknown outcome keeps the manual retry and its operation ID. The profile contains no new draft or message fields.

**Layout.** Dragging an unopened chat below the current one saved only the original task ID. The tree was trimmed before the child was registered. Keep placement and geometry together in the window state module. Save the active tab, open tabs and their tree after registration. Ignore duplicate tabs, malformed entries and stale leaves when restoring. A vertical split survived a profile reload and a sidebar replacement in both engines.

**Idle work.** Started with one visible embedded chat and a hidden main transcript. Switched the same slot to 16 different running tasks using an isolated endpoint. In a second run, switched again without waiting for the new frames to load. In the latter case Chromium retained 15 frames even after cleanup of fully loaded chats. Holding the pane response reproduced the extra frame deterministically in both engines. The final implementation releases unused loading frames too.

| Measurement after 16 ordinary switches | Before | After |
|---|---:|---:|
| Embedded chat documents with a source | 17 | 1 |
| 500, 1,000 and 2,000 ms interval registrations in those frames | 51 | 0 |
| Window reads for one fallback tick with matching queries | 2 | 1 |
| Hidden transcript reads across two ticks | 2 | 0 |
| Visible transcript reads across the same ticks | 2 | 2 |

Chromium and WebKit gave the same counts. Invoked the 500 ms and 2 s callbacks separately and observed the requests. These counts measure scheduled work. CPU, memory and elapsed time require separate profiling. The main window still schedules live reads. Queries with different filters stay separate. Event-driven reads and detached windows remain independent. A reader away from the end or with unfinished work can still retain a document. When leaving the new-task form, let selection finish before subscribing to a different conversation.

**Messages and notices.** A playback failure appeared in unrelated composers. Use the preceding playback identity to find the visible task when the audio bridge clears its active ID. Keep sample failures in speech settings. Both notification test controls use the shared success, warning and error glyphs. Inspected the rendered states with a simulated native bridge. Native delivery and sound output require separate device checks.

**Verification.** The macOS race suite passed during this pass. Reran vet, 62 top-level local UI race tests per toolchain (Go 1.27.5 and 1.22.2) and all six cross-builds after the final application edits. Four Windows-only tests skipped per local toolchain. All 23 window scenarios passed on Chromium and WebKit including focused reruns. The pane fixture now pauses the owner poll for tooltip inspection and serves the same task state for identical window queries. The icon comparison samples a live conversation before its frame is retired. One WebKit run timed out switching from a docked file back to chat after dragging. A diagnostic run and both ordinary and titlebar reruns passed. Keep that transition on the native acceptance list.

### Ninth pass on shared history

**Discovery.** A recent list and a retained catalog already existed. Neither could discover a previously unopened archive entry after it left the recent publication. D-397 adds a ten-title page per project and advertising computer, requested by the existing button or a downward gesture at the end. A seek on creation time and row identity works with equal timestamps or a subsequently hidden cursor. No automatic walk of the archive. Each source progresses independently, with reads for several projects on the same source serialized. Ordinary publication remains available through older brokers.

**Waiting.** Two outstanding long polls from one reader could reject an interactive page as busy. The three-client test reproduced the failure with both database layouts. Keep at most one long wait per reader and six in total. Further watches return a snapshot, leaving capacity to open another chat. Route checks and established access grants previously requested a write transaction, reproducing SQLITE_BUSY while task output was being written. Use a read transaction, rechecking the publication and member inside a write transaction for a new grant.

**Reading.** The saved page was requested only after a network failure, potentially after the 15-second mailbox wait. D-398 renders the saved page first and checks the version immediately. A matching version sends no messages. Live updates can then use a watch. The origin must be reachable for the first read. The reader keeps one tail per retained chat and a shared 512-page budget for earlier pages and legacy snapshots. An outage preserves the visible page. A confirmed withdrawal removes it. Unopened titles cannot reintroduce a previously withdrawn retained chat.

**Scrolling.** The first failed read used to disable further upward gestures. A transient read failure now gets one automatic retry with the activity mark still present. The same gesture remains usable after a failed retry. Preserve the anchor when prepending messages, reject overlapping pages, and recheck a changed boundary once. Real errors use the existing inline warning icon and an explicit recovery action where applicable. Notes keep their original submission rules.

**Archive scale.** On this Mac a separate synthetic store had 5,000 completed tasks. Each sample covered the source query, reader grants and JSON encoding, without network or rendering. There were 31 reads at each cursor. All three locations returned ten titles each. The store had 30 distinct grants and zero prepared transcript pages afterwards.

| Page location | Median | p95 | Encoded bytes |
| --- | ---: | ---: | ---: |
| First | 0.181 ms | 0.325 ms | 1,666 |
| Middle | 0.188 ms | 0.427 ms | 1,666 |
| Last | 0.169 ms | 0.295 ms | 1,647 |

**Network exercise.** Two clients paired through a local broker. Listing an unpublished archived task left its message cache empty. Opening it populated the second client's database, the conditional read returned unchanged with no parts, and removal at the origin made the saved page unavailable. The UI fixtures also held the response while reading a saved page, simulated timeouts, offline reads, a revised cursor and withdrawal. Repeat with separate physical devices and a compatible broker, including disconnect, restart and revocation, before rollout.

**Checks.** The macOS race suite passed during this pass. Follow-up vet, 14 focused race tests and all 62 applicable local UI race tests passed on Go 1.27.5 and 1.22.2. Four Windows-native tests skip on this Mac. Built all six executable targets. All 23 browser scenarios passed per engine, including focused repeats. A delayed second source did not hold up the first source's rows.

### Tenth pass on network reports

**Archive volume.** At a width of 1,280 pixels the two window engines showed 8, 10, 13 and 18 whole rows at heights of 720, 900, 1,080 and 1,440 pixels. The new archive allowance is 20 cards per computer. Active work and tasks the owner kept open come first within the overall 50-card limit. Normal publication no longer reads or sends the report excerpt. Scrolling still asks for ten older titles per project and source. A transcript is read on opening.

**Statistics.** D-090 already exchanged daily totals when they changed. The desktop included a project filter, so those totals could not answer its query. A compatible executor now counts tasks with usage data for the requested attached projects, days, agent and model. Exclude work that it delegated. Replace the reader's known sender counts only for covered projects to avoid double counting. Use the reader's local day boundaries. A regression fixture reproduced a lost first fraction of a second at midnight in UTC string comparisons. The inclusive cutoff now covers that second for statistics, daily totals and export.

The window refreshes on opening, a filter change, visibility recovery and every 15 seconds while visible. Superseded requests are cancelled. Peer reads run concurrently with a four-second budget. Unavailable or older sources on matching projects produce an incomplete-data warning. Keep the detailed task list and JSON export limited to records known locally. No full-archive copy or new persistent totals table.

**Measurements.** Isolated synthetic data on one Mac. Counts include JSON encoding at the source and exclude transport, encryption and rendering. Archive rows in the comparison carried 800-character reports. The grouped report had one model, one agent and one day. Different datasets will have different payloads.

| Measurement | Before | After |
| --- | ---: | ---: |
| Recurring publication, archive only | 50 cards, 94,101 bytes | 20 cards, 5,401 bytes |
| Project counters for 5,000 tasks | unavailable to the scoped reader | 244 bytes, 4.62 ms median |
| Allocations per local statistics read, 5,000 tasks | 11,333,706 bytes | 3,501,196 bytes |
| Median local statistics read | 13.02 ms | 12.12 ms |

Each sort order retains only its top ten candidates. Tests check rankings across the full period before limiting. These local measurements exclude network latency.

**Report access.** A paired reader obtained a 50-token total for a task it had never opened and no detailed task row. A local-only filter excluded the peer. The same mailbox returned a benchmark score without opening a benchmark store on the reader. Tests cover missing sources, permission checks, stale responses, twelve results sharing a timestamp, measured zeros and omitted diagnostic text. Each page has up to ten finished runs and a 192 KiB budget for summaries. The remote view supports history, ratings and performance. It does not replicate a results database for offline use.

**Launch form.** The previous cloud selector discarded everything after two configurations per provider. Long names repeated the computer and engine in a competing text column. Now the first selector defaults to the viewing computer, includes all network members and supports cross-computer selection. Changing scope removes hidden choices from submission. The second selector defaults to all 16 tasks across four categories, supports each section and reflects manual edits. The two selectors are independent. Footer controls stay visible on short windows. The notice layer protects the close button when stopping a run.

Per-model effort checkboxes preserve concrete selectors and include extra catalog levels only for the same configured provider and model. The same local endpoint can have several agents, so the short name is used only if unambiguous. The original selector stays in the launch request. All local variants use the same provider icon and short name. Show the engine and runner once underneath. Network endpoints retain their existing Medium and High choices. External runners keep their own budgets. A fake CLI produced distinct Low and High scores and a saved two-entry profile without changing the configured models. The browser also submitted Extra High alongside both levels and a local selection.

**Verification.** The macOS race suite and all 23 window scenarios per engine passed during this pass. A separate concurrent race run exhausted the three-client fixture's 30-second lifetime. Repeating the same checks serially across packages passed with both storage layouts without changing limits. Follow-up vet and race checks included 30 focused tests, eight period and usage checks, twelve benchmark and transport checks, and 62 applicable local UI tests per toolchain (Go 1.27.5 and 1.22.2, overlapping sets). Four native Windows tests skip on macOS. Compiled six targets. Chromium and WebKit repeated the launch flow at 1,120, 780, 640 and 390 pixels, including unavailable computers, selection reset, menu alignment and equal divider insets. Repeat on physical devices with a compatible broker. Signed upgrades, real account access and real model performance remain open.

### Local effort and single-run options

**Finding.** A legacy preset controlled work limits and supplied a model parameter even when the server had never advertised that level. Different names could describe the same external run. The agent switch had no durable effect. A shared endpoint could display as missing in the agent list, or lose metadata when edited offline. See D-401.

| Path reviewed | Invariant and result |
|---|---|
| `localagent/reasoning.go`, `types.go` and `modelcatalog/models.go` | The new snapshot marks reasoning as independent. The preferred selector comes first in chat. Changing the wire value from `low` to `xhigh`, or omitting it, left 17 work steps, 65 seconds per command and a diff reminder unchanged. Old snapshots retain the original resolver. |
| `supervisor/local_runtime.go`, `core/local_agents.go` and `schema_upgrade.go` | For a managed compatible engine with an empty list, read template capabilities once at load. This optional loopback request has a 500 ms budget, a 1 MiB reader limit and no redirects. An unsupported response does not trigger test generation. A changed URL, file, deleted row or manual setting prevents a late write. Saving settings or upgrading refreshes local selectors without changing the provider pause or access policy. |
| `broker/presence.go`, `supervisor/local_agents.go`, `remote_local_model.go` and `server.go` | Custom IDs are valid only for local model selection. A missing peer cannot turn cached bindings into fresh offers. A toggle preserves engine, endpoint, reasoning, access and saved limits. No automatic archive or conversation transfer is involved. |
| `supervisor/benchmark_picker.go`, `benchmarks.go` and `benchmarks/types.go` | Checked two work budgets on one endpoint, explicit preferred and manual levels, an agent disabled for new launches, a server without declared support, legacy replay, one real request per simulated trial and exclusion of private instructions. The network picker now uses advertised levels. The older fixed pair remains only for saved selections. |
| `localagent/review.go` and `tools.go` | Successful directory listings, status commands, echoed text and failed checks no longer satisfy test reminders. A successful verification can narrow the next reminder. Identical reminders require fresh evidence. This command classifier is advisory. It cannot prove arbitrary shell scripts actually ran tests. |
| `localagent/runner.go`, `journal.go`, `telemetry.go` and `compaction.go` | Restore messages, pending effects and cumulative usage in one read. Persist assistant output and its metrics with one sync. Keep a separate durable intent before mutations. A missing completion, corrupt record, write beyond the replay limit or empty answer cannot be taken as success. Compression preserves complete UTF-8 characters. A four-step fixture with one compression recorded five inferences. A one-step chat with a final tool-free response recorded two. |
| `localui/assets/local-agents.js`, `benchmarks.js`, `app.js`, `app.css` and `window-state.js` | Reopened edited settings, switched runner and endpoint, tested an absent peer and checked selection, column alignment and right insets at 390, 640, 780 and 1120 pixels. A single configuration has a labeled checkbox. The notice stack moves only for an actual overlap with Close. A list poll cannot replace a manual recovery action for a mismatched task ID. Transient read recovery is unchanged. |

**Measurements on macOS arm64.** Generated 2,000 message and usage pairs with 40 compaction records, 4,226,311 bytes in all. Seven samples of four warm restores each, medians per restore. The earlier double scan took 12.46 ms, allocated 28.75 MB and made 36,768 allocations. The single scan took 5.10 ms, allocated 6.12 MB and made 10,378 allocations. This isolates journal decoding. It does not measure inference, whole-window startup or network latency.

In scripted runs with both checks enabled, a model that ignored the review request after an edit needed three calls instead of four. After an edit and a working-directory query the count fell from five to four. With only tests requested the latter case rose from three to four because the directory query had counted as verification. Answers without edits still used one call.

**Repeat acceptance.** Installed both supported external packages into a separate test home using a private package manager. Compared the built-in runner and both installed runners against a loopback server. Nine one-turn cases checked the wire field, final reply and usage. Three more cases read an actual test file and returned its contents to the fixture, with two requests each. A separate simulated CLI and streaming endpoint covered the original nine suites and all sixteen. Each set ran once with injected failures and once with completed responses. All 100 trial slots agreed between the list and detail results. An unscored failure remained distinct from a graded zero. These checks say nothing about comparative model quality or a live account's access.

A client built from 0264f7d wrote a synthetic profile with a legacy agent and 50 benchmark runs. The candidate opened the same data twice in WebKit with a simulated light system and desktop preference bridge. Kept dark theme, font, automatic notices, 900 scores, read-only access, instructions and a 37-step legacy preset. After an explicit edit, 28 steps, 91 seconds, a diff reminder and disabled state survived the next launch. No further benchmark read occurred during a minute of idle time. In 30 warm reads the full state was 60,039 bytes with a median of 6 ms and p95 of 19 ms. Progress was 36 bytes with a median and p95 of 1 ms.

**Regression follow-up.** The earlier hosted window run exposed a collision check that only considered vertical position. The corrected check covers both axes on resize and restoration. The first local window pass exposed a second race in the archive fixture. The regression now forces a list refresh between rejecting the wrong chat and clicking retry. A later concurrent race suite hit a busy port in an internet-scope test. Match the test port probe to the listener's interfaces. Repeated both the internet-scope and busy-port tests 20 times with the race detector. Production listener rules did not change.

**Older mailbox repair.** On a copy of the migrated test store, the system Python SQLite 3.51.0 binding rejected the old queue's full-text index triggers. The desktop and another SQLite binding (3.53.1) successfully read the selector. The emergency script for 1.0.37 now explains this refusal before opening a target for writes. Kept the legacy writer fence, never inferred a generation from directory names and verified the target was unchanged. In an isolated copy missing all four tables the compatible binding repaired them twice without losing settings. Supported desktop builds since 1.0.38 perform their own startup repair.

**Diagnostics and retention.** Traced the passive desktop candidate scan, explicit profile probes, login argument construction and version labels. The window and command used the task provider list to validate diagnostics, so the local model provider could start an executable version probe. Both boundaries now require a registered CLI kind. A negative fixture reproduced the call before the change. The same selection is now rejected before profile lookup or launch.

Reviewed `journal/cleanup.go`, `journal/journal.go`, `supervisor/logshare.go` and `core/net_logs.go` together. Sharing still requires an opt-in. Rotation keeps two event files and the seven-day helper cleanup exempts active streams and the newest non-empty log per kind. A network log request could select a similarly named unrelated file or follow a link. Use the helper's numeric naming rule for the fallback and check regular file identity before reading. Return a placeholder for an oversized line whose field name would otherwise be lost before redaction. Walk only the requested lines backwards. Verified refusal, redaction, normal delivery, rotation, cleanup, link handling, byte boundaries and long lines on macOS. Log requests expire from the requester's local table when a new request triggers cleanup after 24 hours. This is not a timed purge.

**Visible window sample.** Served the current assets in Chromium and WebKit at 1,120 × 720 with one running task and 2,000 available archive titles. Each 60-second observation began after the initial requests. With settings closed, both engines went from 74 to 62 API requests. The 12 saved requests read a sleep preference shown only under General. Keep the first read for layout, refresh when the section reopens and poll only while visible. A concurrent read is shared and cannot overwrite a later change. The test also switches twice before quit with pending profile, sleep and project writes.

The 62 requests included 24 update progress reads, 20 edit receipt reads, six simulated ten-second watches and 12 other state queries. No history, transcript or benchmark reads occurred until an explicit action or a revision. All 48 scripted increments reached the DOM in each engine. Ten archive clicks requested exactly ten more pages and displayed 110 entries including the first ten. The fixture uses browser routing and excludes broker, disk and inference time. The animated busy label remained active. The request reduction does not establish a CPU or frame-time improvement.

**Final local verification.** The complete `scripts/check.sh` passed on macOS with the race detector. The final `scripts/check-window.sh` passed all 23 scenarios in each of Chromium and WebKit. On Go 1.27.5 and 1.22.2, 62 applicable window tests and 12 focused network tests passed per toolchain along with the diagnostic and log tests. Four native Windows checks skip on macOS. Both runs used the system linker for macOS. An initial attempt to use the older internal linker failed before the network tests started. The final builds cover arm64 and amd64 for macOS, Linux and Windows. Running the products on all six targets is outside this evidence.

### Windows test portability

All ten [hosted jobs on a970a29](https://github.com/kolotiloff/kotel/actions/runs/49049882458) passed. The separate informational whole-suite step still returned a failure. Its visible tail contained the same 33 top-level failures and five nested failures as the preceding revision. Count parent and child results separately. The workflow publishes only the last 200 lines of that step.

- Test the executable paths accepted by the platform, set both standard home variables, quote configuration paths, use absolute fixture roots and keep the runner's temporary paths short. This avoids an extra drive boundary in the relative path test. The local control protocol and the application's data root are unchanged.
- After preparing a process group, use the same grouped start as the real launcher. Starting a prepared process directly on Windows would leave it suspended. An intentionally inherited child still starts in its parent's group.
- Use the compiled test program for a held worker, a child that outlives its parent and an adapter that records the actual arguments and selected profile. The parent confirms readiness and waits for the test to finish recording its observation before exiting. No extra 300 ms sleep or external interpreter is needed for that handoff.
- Ran the 33 cases plus five subtests with race checking on macOS on Go 1.27.5 and 1.22.2. Both passed. Ran the full macOS race suite again and compiled the tests for four targets. The Windows result must be checked separately in the job log. No failed case was removed from the suite or marked as skipped. This change does not certify the upgrade pilot.

### Windows stream writes

The [second Windows job](https://github.com/kolotiloff/kotel/actions/runs/49052824810/job/150885652665) on f17fde3 left nine of the 38 failure entries. All nine involved the stream input path. The controller recorded delivery intent, then returned on an unsupported pipe deadline without writing a frame. The remaining session correctly stayed uncertain. A local control run forced exactly that unsupported operation on the old path and reproduced zero replies and the uncertain state.

Use the normal write deadline when available. Only `os.ErrNoDeadline` selects the fallback that closes the input on cancellation or after the same two-second budget. Keep the original dispatch lock, identity check and durable intent. There is one write attempt. A short write, deadline, cancellation or unrelated setup failure never authorizes a resend or clears a prior uncertain run. The stream timeout diagnostic now prints counts and states instead of the whole test snapshot.

With the unsupported operation forced on the fixed path, all nine cases passed under the race detector on Go 1.27.5 and 1.22.2 on macOS. Repeated the frame tests three times per toolchain including actual backpressure, cancellation after the first byte, a short write, a closed file and a successful single delivery. Compiled all six targets. The required Windows runtime script now also checks blocked writes and a multi-turn stream with pause, stop and restart. Verify the whole-suite step independently of the required checks.

### Supervisor crash and live pane measurements

The [Windows job on 9ed08f4](https://github.com/kolotiloff/kotel/actions/runs/49055311322/job/150893822150) passed the required stream cases. One of the nine prior failures remained in the separate whole-suite step. The crash test required an unconditional successful stop after killing the supervisor. On Windows this closes its last handle to the named job. D-043 requires a refusal when the job cannot be reached, even if the original process is still alive.

- Check the live group before the crash. On loss of the last handle require the specific refusal, an unproven group state and a still-live original process. Independently hold a query-only reference across the crash in a second Windows test. This case and the POSIX case must deliver a signal to the original group. Both Windows cases now run in the required script. Neither may replay the uncertain turn or advance the queued turn. No change to production stop or recovery behavior.
- After the [hosted pane check](https://github.com/kolotiloff/kotel/actions/runs/49055311322/job/150893822126) returned three zero measurements, guard disclosure geometry the same way as card geometry. Reacquire once only on detachment during a feed refresh. Assert the exact offsets on the first connected sample and keep the refresh between pointer down and up.
- Ran the focused stream checks on macOS with Go 1.27.5 and 1.22.2, vetted and compiled the Windows supervisor package, and passed the pane scenario three times each in Chromium and WebKit. Verify the hosted Windows whole-suite step in addition to the job conclusion.

### Mixed-version rollout

Keep 1.0.39 in draft for local visual review. Once the owner confirms, public distribution can precede the physical network pilot (D-402). All ten [preflight jobs on 156065b](https://github.com/kolotiloff/kotel/actions/runs/49057728669) passed. Checked the separate Windows whole-suite step for all 19 packages with tests and 23 browser scenarios per engine. The following checks cover the subsequent release changes.

- Connected the client to separate loopback brokers compiled from 1.0.38 and 1.0.31. Both initially refused two consecutive status reports. Strict decoding rejected the new reasoning list on 1.0.38 and the entire local inventory on 1.0.31. Only an explicit refusal allows a smaller status report. Keep supported provider choices, project readiness and version information. Never remove a scope from a shared model to make the host accept it. Cache omissions after acceptance and probe again after ten minutes or on a network change. Moved presence handling out of the general network service.
- Rechecked two consecutive reports per pair in both directions. The old brokers and clients stayed connected. A regression test covers the refused metadata, preservation of other settings, one call for the next heartbeat and recovery of capabilities. Old brokers do not relay all new archive and reporting capabilities. Update the network host as well as the participating clients.
- Built storage probes from 1.0.31, 1.0.38 and the candidate. Created one single-database and one project-database fixture per predecessor. Each held 21 archived transcripts, one open conversation, one synthetic in-progress run with a recorded observation and one queued intent. After two opens, all task IDs, message kinds and text, active run details and queue positions matched. Walked three history pages without duplicates and refused to archive the active task. Finished the simulated run through its original worker route, continued the existing conversation and restored one archive entry. Reopened a third time and checked the new report and exactly two pending intents. This exercises storage compatibility, without a real running worker or a live account.
- [Release run 155](https://github.com/kolotiloff/kotel/actions/runs/48997716079) reported a missing public listing after publication. All five public 1.0.38 packages verified independently. The channel checker now waits only while the public listing lacks the requested non-draft tag. Fixture checks covered immediate and delayed visibility, a hidden draft, permanent absence, invalid JSON, transport failure and failed verification. Signature or integrity failures remain terminal.
- The 1.0.31 arm64 updater found, downloaded and verified the public 1.0.38 package from an isolated home. Ran the native signed-package bridge with those two published versions. The queue, coordinator and device identity survived. The remote request correctly returned a Mac refusal under D-100. Repeated after changing the driver to build from an archive of the previous signed source revision. The check no longer leaves an extra checkout. This test does not reproduce a particular user's interactive desktop failure.

### Desktop review and resumed work

- Measured the dialog backdrop outside the rounded frame in Chromium and WebKit. Before the fix the corner turned black with alpha 85 out of 255. With the fix all four corners are transparent during a close-button hover, settings, a nested alert and restore. Maximizing fills all four corners. Checked both themes. The native GTK decoration has its own shadow, border and backdrop independent of the page. Clear them only for composited RGBA windows and preserve the resize margins. Exercise that layer separately on a virtual display.
- The same master tile now occupies the full Windows and Linux icon bounds. Its 16 px image previously used 14 px. Checked 11 sizes, the bitmap masks, both resource objects and the Linux SVG against decoded artwork. The macOS icon generator and master are unchanged. Real pinned shortcuts, the notification area and desktop themes still need device observation.
- Reviewed earlier feedback against current task and network paths. Ran 33 focused race tests covering answers, progress, delayed exits, saved reports, reachability, project boundaries, continuation and queued updates. A resumed worker now gets the run number when a read is missing. The second run must read its new assignment, even in the same conversation. No automatic task replay or early release was added. Historical transport loss and an individual failed interactive update remain unconfirmed without corresponding device evidence.

- Connected the preview bridge twice to the published 1.0.38 background client in a disposable profile. A progress read initially returned HTTP 409 on an unknown command. Read just the active run from the older state response only on explicit capability refusal. Verify busy, transport failure, malformed data and rejection paths separately. WebKit loaded settings and the benchmark chooser twice with no HTTP or script errors on retest. Dark appearance survived a restart on a light system. The original background process and queue remained unchanged. The older client still supplies its original benchmark catalog and participants.

### Archive and cloud measurements

- A short archive used the leading edge of the scroll area. Its unused space could then be preserved beneath the last reply on prepend. Align a short page at the composer and keep the start accessible on longer pages. A gesture still starts the request within 120 px of the top. The activity mark appears within the reserved space and leaves the transcript in place. Both browser engines passed local, shared and embedded pane checks with at most 2 px of reading position drift. The opening request still reads one page.
- The visible action inset was 24–25 px for row icons and 17 px for heading icons. It is now 16–17 px in both engines with the same 28 px click targets. Computer headings in limits and benchmark creation reuse the sidebar artwork at 16 px in the main layout.
- Cloud turn statistics were stored only at the executor. Send them through the existing ordered context channel, respecting its 64-step transmission limit. Use completion time rather than worker cleanup to measure output per second. A separate shared reader gets the summary without step history. Verified cumulative turns, context resets, fixture worker output and three-client reads under race detection. No historical speed is inferred from aggregate usage. Older shared cards display totals without fabricating input details.
- The native Linux frame check passed under a virtual compositor. The physical desktop and tray still need inspection. The local macOS preview uses the installed client, so new executor behavior requires a matching client in the subsequent approved update.

### Usage cards and paired status

- The second preview still used the short context text and old limits layout. The next window renders separate agent cards, reset times, usage and available task steps. Local generation and cloud elapsed-turn rates have different labels. Historical context-only records show capacity and free space. Cache, input and output use a single sample. Shared totals do not imply measured input or steps.
- Inspected all three task views in WebKit with synthetic local and cloud data. Checked missing, stale, expired and multiple limits, profile restart, model field alignment, keyboard navigation and multi-selection in Chromium and WebKit. A legacy model name retains its level without duplicating the engine. Removed the duplicate text close control and obsolete meter styles. Checked icon references in the live window assets.
- An installation error could stay indefinitely under the previous default. With no preference, a synthetic failed install now dismisses automatically. Verified the close and status icon centers within one pixel. Progress retains its own lifetime.
- An ordinary network poll omitted the team details. Opening the team tab mid-request reused that poll and could wait another five seconds. The new check holds the plain response, opens Team and verifies the follow-up inside two seconds of release. It also changes broker and checks that no membership or permission survives. Ran the paired window exercise on three isolated loopback networks in both engines, including scoped approval, a synthetic worker and its originating chat. Physical devices remain a separate rollout check.

- After owner review, replaced the long multi-computer limits list with one visible computer picker. Checked picker focus, stale and empty peers, the local default on reopen, the 16 px outer inset and the 8 px card gap. Reporting periods use the same segmented control as the settings and measurements.

## Refactoring and regression checks

- Separated project and agent configuration, readiness, task start, execution, receipts, completion, commands and queries. Split the network inbox, outbox and remote task logic. Isolated release selection and extraction from model lifetime. Separated coordinator schemas, dispatch and task presentation. Verified the same 8,589 non-empty body lines across the four original files and their 21 destinations, excluding package and imports. The comparison supplements the race suite.
- Moved benchmark transport dispatch into its own module. Shared the desktop startup deadline across platforms. Window preference and notice state now live in a separate asset. Preview and browser fixtures serve the same asset. The notification action passes its click event through to the resume handler.
- Share scripts/check-window.sh between the local and hosted window suites. Include archive paging and scroll recovery in both engines. The pane fixture delays initialization past the native load event and checks that multiple frames share one profile read.
- Two previous hosted macOS jobs exposed three fixture timeouts. The network scenario now constructs the three test stores outside the ten-second operation window. The control harness waits for the actual readiness signal and checks its socket. The detached startup test uses the product handshake deadline. The three scenarios passed twice locally with the race detector. Hosted results are separate.

## Remaining stages and exit criteria

1. **Before release** — complete T-443 and the preference and exit matrix on real desktops. Select dark against a light OS and vice versa, change language, font, notification mode, voice, device, panes, profiles, workstation order and sleep mode. Quit immediately and after idle, upgrade twice, reopen from the old shortcut and compare every persisted field. Check minimize, secondary windows, quit during a download and a running task, process groups, receipts and relaunch. Preserve all profiles on failure.
2. **Benchmark validity** — expand the corpus of equivalent solutions and unsupported syntax. Validate a larger set of terminal and usage formats. Use fresh authorized acceptance sessions for live provider work. Record model, effort, endpoint, harness version and comparable timings. No automatic replay.
3. **Lifecycle and latency** — finish the T-463 matrix, then repeat the isolated renderer and 60 s idle samples together on each target. Profile a cold start, large archive, active streaming, stalled network and reconnect. Record OS, CPU, RSS, query count, disk writes, frame times and p50/p95 event latency. Change one watcher at a time. Reject a change that loses a wake, repeats a command or worsens interactive p95.
4. **Decomposition** — continue with queued note recovery, attachment selection and panel drag handling behind existing DOM contracts. Keep control/protocol.go wire compatibility. Use contract tests for old clients, cancellation ordering and database recovery before each extraction. A wholesale rewrite has no demonstrated benefit.
5. **Remaining manual review** — walk every untraced error and migration path in storage, journal, diagnostics, relay, update and installer modules. Record each file, invariant, negative case, result and reviewer. Check accessibility, localization and keyboard navigation with native shells. Close the audit only after the evidence register and device matrix are complete.

## Verification record

- Query-only history replay, mixed fake CLI and model server, stale executable, missing fields, cancellation, CLI installation claims, process identity and socket termination.
- Three repeated loopback trials for each of the built-in and two real external runners. Package installation, version detection and actual command invocation were exercised outside the working application.
- Cross-builds for Darwin arm64/amd64, Linux amd64 and Windows amd64 including Go test compilation, plus Linux and Windows arm64 executable builds. Swift typecheck against the installed framework. Builds do not prove native interaction.
- The first race run exposed a worker prompt regression. Scope the prompt change to benchmark runs only. The full scripts/check.sh rerun passed on macOS. Follow-up go vet and affected race tests passed after the final browser feedback and broker fixture changes. All 19 browser scenarios passed on each of Chromium and WebKit, including a repeat of the first seven on each engine after notice edits.
- Second pass tested a compiled desktop bridge with an isolated profile and synthetic CLI. A live WebKit document started one exercise, closed the dialog, reloaded mid-run and opened the graded result. An explicit quit stopped the client. A fresh launch retained dark appearance on a light system and automatic dismissal. Browser fixtures also replaced the WebView, dismissed a live card, verified progress-only reads and exercised explicit cancellation. Repeated the three-runner loopback fixture three times each after switching to streaming.
- A separate explicit quit during the active exercise stopped both the isolated client and its synthetic worker. The stored status was cancelled. This exercised the private desktop command pipe, without clicking controls in the installed app.
- Second pass ran scripts/check.sh on macOS, then vet and affected race tests for the follow-up edits. All 19 browser scripts passed in both engines after targeted reruns. The targeted Go 1.22.2 suite used the external linker required by the local macOS loader. Cross-builds passed on the four standard targets and both additional arm64 targets.
- Third pass ran scripts/check.sh on macOS and rechecked the affected packages with vet, race detection and Go 1.22.2. Twenty selected checks passed twice with race detection, including lost receipts, cancellation, remote installation, harness updates and a mixed benchmark. Swift typechecking and the six cross-build targets passed. The final scripts/check-window.sh run passed all 21 scenarios separately in Chromium and WebKit.
- The fourth pass exercised test-signed installations on macOS as detailed above. No production release, live model acceptance or fleet rollout was performed.

### Local review of reports and usage

- Tested the current desktop bridge with an isolated 1.0.38 client and two fictional nine-task reports. One had seven scores, two tool errors and nine missing-program errors. The old list claimed completion. Opening the report now shows seven and zero scored tasks, preserves genuine zeroes and omits the overall ranking. Selecting a completed report then returning to the first one required only two detail reads. No real inference or writes to the installed queue.
- Tested delayed first sign-in, switching computers during a check, a failed recheck and the observation hint in Chromium and WebKit. The diagnostic queue remains serial. An account check for the active program and profile is independent of the age of a quota reading.
- Verified labels, values and percentages at a common left edge in light and dark WebKit at 600 and 1150 px. Confirmed the input and total denominators separately. Tested the model form at short height and checked benchmark leader, tie, missing data and hidden-series colours against the legend in both engines. The network pilot still requires matching updates.
