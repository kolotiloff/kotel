# T-546 · Overnight worker reliability

24 December 2026 · Investigated against the published 1.0.51 baseline and earlier run history. The coordinator history, project events, host CLI update records and launch routes identify several independent problems. Remote worker journals were unavailable. No private task was resumed.

## Paired native route

The project worker executes tools. The paired computer runs the official CLI and supplies model responses. A direct local launch does not use this paired launch check.

- **Access denied.** The installed launcher changed from 1.6.3 to 1.6.4 immediately before several active sessions ended. The old paired gate required a particular binary on each poll and rejected the replacement version even after authentication succeeded. Both rejection paths are reproducible. The HTTP status alone cannot identify which check rejected each individual exchange.
- **New launches.** Verify the current launcher, login and required options for stable 1.x versions from 1.6.1. Reject missing isolation flags, prereleases and unknown major versions. Keep older tested launch contracts. Discard mixed probe results after replacement. Check mutable access on every turn, including reply lookups. A change to the executable at the same path does not by itself revoke a running process.
- **Concurrent work.** Two reported fifth-session failures followed dozens of successful tool calls. The session pool permits eight sessions. The evidence does not establish a four-session cutoff. Reuse scoped connections where supported. Retry only a confirmed pre-HTTP handshake closure. A lost response after negotiation permits a read-only lookup of the last matching reply for up to 30 seconds. Never retransmit a launch or tool result. The host checks identity, access, sequence and tool IDs and expires abandoned replies.
- **Timing.** Allow 90 seconds per exchange, with a separate wait for the worker to execute a command and return its result. Negotiated standard commands have a one-hour ceiling. Existing task cancellation and tighter explicit limits still apply.
- **Startup.** Ask the CLI to read the task first. A process that exits without that call now identifies the missing step. The exact cause of the observed early exit and the isolated HTTP 400 is unresolved.

## API route and reports

- **Execution.** The ordinary step ceiling had been removed separately. The command policy still fell back to the medium profile's 120 seconds for any request above 600 seconds. A requested 1,440 seconds now reaches the process runner. Without a timeout the standard command inherits the parent context. Invalid limits fail before execution.
- **Streaming.** A separate 120-second failure occurred while waiting for API response headers. Standard API runs now allow the relay's ten-minute window through the first data, then track inactivity. The key host and broker retain independent deadlines. Do not retry an uncertain provider request or an upstream error automatically.
- **Repeat detection.** Earlier duplicate counts survived unrelated work. Recent history and progress now determine the guard. Process the entire batch before counting a fully blocked turn. Preserve interrupted-command protection through unrelated calls and unchanged writes. A real repair permits fresh verification (D-567). Last visible actions included task refreshes and a command. They do not prove which arguments triggered each historical stop.
- **Delivery.** The missing structured report was on a direct CLI route. A rejected file list was reported by the worker. Validate drafts against a shared 200-path and 20,000-character budget and distinguish a local rejection from uncertain submission. Images had already been delivered through the report field in another case. Document that field directly in worker instructions. Earlier provider rejection mapping was addressed in 1.0.51.

## Verification and follow-up

Fixtures cover stable and unsupported versions, missing flags, replacement mid-probe and mid-session, revocation, five overlapping legacy sessions, negotiated reply recovery, transport failures, API startup and inactivity, cancellation, progress between duplicate calls, real loops and corrected drafts. No live model calls or changes to running clients.

Additional local checks used temporary Go test overlays outside the repository. The installed 1.6.4 CLI passed the version and help checks without a model call. Two shell commands each slept for 125 seconds before writing a marker, one with a 1,440-second budget and one without a timeout. Both markers and reports arrived. A synthetic paired API response arrived after a 125-second delay, read the sample file through a tool and returned the expected answer. In ten consecutive runs, five concurrent paired workers each completed 45 reads and one write through a local broker (2,300 operations). This does not reproduce external network conditions.

The initial change passed module verification, vet, cross-builds and a clean full macOS race run. Two earlier concurrent runs each missed a five-second startup socket wait. Both tests also passed three consecutive isolated race runs. The follow-up sidebar and activity checks passed in Chromium and WebKit. A WebKit preview confirmed the same layout in both themes. See [PR 436](https://github.com/kolotiloff/kotel/pull/436) for the final revision and release checks.

## Follow-up during active work

An external worker reported a generic failure exactly five minutes after a model step started. The installed adapter's HTTP dispatcher defaults to a five-minute wait. The original CLI error is unavailable, so the exact cause remains unconfirmed. Use a 630-second HTTP idle allowance on that API route, leaving time for the relay deadline and response delivery. Recognized diagnostics have fixed safe messages. Do not copy raw CLI errors.

Coordinator progress contained only a command name or a status by design (D-500). A missing preview did not indicate failure. Keep the original data boundary, omit empty disclosures and retain independently confirmed failures. Group time with the visible model so a hidden provider leaves no gap.

For authorized follow-up, check exact installed builds and routes on upgraded peers. Use fresh isolated sessions for simultaneous long-running work, Windows command supervision, a live CLI upgrade and provider streaming. Verify accepted delivery once after reopening, archive each finished test task and confirm removal from the initiating view. Collect sanitized worker stop reasons if a loop or transport failure recurs.
