# T-550 and T-552 · Reliability and urgent Antigravity update

Work in progress on `fix/t-552-antigravity-hotfix` from `3c11f53a`. The [stage 1 checklist](../ROADMAP.md#1-fix-work-blocking-bugs) indexes all 44 items in the 25 December snapshot. The 16 new items came from 1.0.52, before the remote text and queue receipt changes in T-548. The 28 earlier items remain regression inputs. A symptom can have multiple causes.

## Evidence by route

| Area | Change and controlled evidence | Still open |
| --- | --- | --- |
| Long commands | The last commands in five interrupted tasks contained `cm diff`. File comparisons can wait for an interactive window. Limit inherited waits on this command to one minute, preserve shorter policy and explicit deadlines, suggest a non-interactive comparison and publish elapsed time every 30 seconds in paired work. Test a controlled shell command, cancellation and timeout. | Compare actual interactive and non-interactive commands on an idle project. The command history alone cannot prove a GUI was open. |
| Concurrent sessions | Five active native CLI fixtures passed. A lost initial response now permits a cache lookup by sequence without repeating the launch. Serialize negotiated polls with lookups, distinguish expired sessions from denied access and recheck an inconclusive read-only Antigravity status once. Explicit denials still end the exchange. | Reproduce parallel transport loss on separate updated computers. The historical 403, 409, 502 and deadline results do not establish one root cause. |
| Task access | Prefer an isolated direct Antigravity server when the installed CLI advertises support. Put the current request and owner instructions ahead of history. Exercise a long follow-up and lossless UTF-8 pages of at most 6,000 content bytes through paired `read_task`. | Verify actual CLI MCP discovery, first read, follow-up and question delivery on both routes. |
| Notes and replies | Accept a delayed confirmation for the same note and run after an uncertain steer. Never replay it. Check ordinary and late confirmations, note deferral, question reopening and text after tool limits. | Reopen both clients after an interruption with current and mixed versions. A queued receipt alone does not establish worker handoff. |
| Screenshots | A paired CLI returns a final reply. Its project toolbox lacks a separate report call. Include the existing `KOTEL_IMAGES` convention and pass the parsed paths to the project report sink. Test four paths and the existing worker picture publication control. | Check real image rendering after reconnect and reopening on the initiating computer. |
| Earlier regressions | Focused controls include peer visibility during reconnect, update completion, question and answer routing, delayed exit, leftover child processes and holding replies until exit verification. | Check the actual Unity handoff and earlier environment-dependent cases in 1.6. Keep live reservations untouched. |

## Antigravity follow-up

Seven further reports on 1.0.52 bring the journal snapshot to 51. The numbers here extend the original sequence. Keep the routes separate.

- 45, 48 and 49 describe denial during ongoing tasks, one gateway error and a new assignment refused before launch. A worker already running for several minutes has different evidence from a worker that never read its instructions.
- 46 records a successful first run followed by an invalid model and effort combination on resuming with a note. Verify the same conversation and selector with an authorized disposable account before changing the model contract.
- 47 and 50 describe paired workers ending before the first read. The new host distinguishes a missing handshake, initialization without a recorded list response and a list containing read_task without a successful read.
- 51 describes a direct worker exiting successfully with no recorded read. The worker described an unavailable server during a resource lookup. This is not a trace of a tools/list response. The managed entry contained all four eager tools and the installed CLI 1.6.4 advertised private operation. A fresh worker on the affected provider still needs verification.

The test CLI advertises a private server, reads the managed worker entry, verifies the four tools and completes a task. A separate clean exit with no read produces a specific failure and one launch. An isolated paired endpoint test distinguishes initialization, resource lookup and tools/list. The first Windows translation check flagged four Russian fragments used for matching errors. The paired route now sends stable diagnostic codes and the window translates the corresponding reason. Chromium and WebKit exercised all three paired codes and the direct failure text. No worker output, connection material or project content was added to diagnostics.

## T-552 · Paired connections

The host checks the registered CLI once per minute for all workers. A single unsuccessful version probe previously cleared the shared confirmation. On the next exchange all five controlled sessions returned 403. The fixture injects one failed version check and two inconclusive status checks, followed by a confirmed status and then a definite logout. This establishes a reproducible failure mechanism. There is no trace of the failing CLI probe on the working computers.

A temporary Antigravity probe failure now suspends new grants and makes active sessions wait for a single bounded recheck. The host checks membership and access again before continuing. A confirmed logout, a failed recheck or an explicit revocation still ends access. No task, tool output or credential is replayed.

An interrupted transfer can let a read-only lookup overtake the original submission. The test lost the later reply after the first cache miss. The client now accepts that specific miss on a recovery query within the existing three-query budget. The test verifies one submission, two lookups, a late reply and prompt termination on explicit refusal or session closure.

Two further reports mention an older 1.0.51 peer and 502 errors during work. Recovery by request number requires support from the computers running the project and the agent. A legacy peer cannot retrieve a lost reply. The reports alone cannot identify the original transport failure. Keep the optional sign-in changes in [#441](https://github.com/kolotiloff/kotel/pull/441) and team chat in [#442](https://github.com/kolotiloff/kotel/pull/442).

## Verification scope

The initial tests above ran on the source branch. The hosted Chromium task-pane check counted one extra read at the asynchronous route handler. This count cannot tell whether a visible pane started the read before the window was hidden. The fixture now checks all pane fetch starts from immediately before the visibility event. Chromium and WebKit passed locally. A provisional HTTP 103 no longer indicates receipt of the final response in transfer diagnostics.

A hosted Linux Go 1.25 run observed an empty final response in the 103 stall fixture. Returning from the handler on request cancellation can generate an implicit HTTP 200. The fixture now withholds the final response until the client has finished and aborts the handler. Keep the same deadline, phase, reason and one-request assertions.

The candidate passed the macOS arm64 checks with Go 1.27.5, GOMAXPROCS=1 and `GOFLAGS='-p=1 -run=Test(Native|Antigravity|RegisteredAuthentication|AgentAuthentication|FiveNativeSessions|WindowTextsTranslated|TaskServerFromEnvOutsideARun|DiffWaitAndCancellation|ServerTransferResponseDiagnostics|ServerTransferLostFailureReport)' bash scripts/check.sh`. This is a focused race run. Full suites run on GitHub Actions. Live multi-computer acceptance remains open. No installed application, real provider account, working task or journal entry was changed.

## Remote installation and approval

Use [the coordinator contract](../COORDINATOR_ACCESS.md) on two updated personal computers. The ordinary install path remains available. A combined request reuses the official installer and registration queue. Only a recent successful result for the same personal peer and provider can start a single login attempt. The initiating side keeps one pending request. It rechecks the peer before login. The destination checks the registered launcher and profile, preserves an existing login and requests a fresh presence check on success.

The desktop shows the destination before the owner opens the browser. The browser challenge and optional return code use the existing sealed personal transfer mechanism with a distinct purpose and request binding. The CLI handles account state on the destination. The coordinator gets a status, never the challenge or return code. Closing the prompt cancels the login attempt. This does not undo an installation or revoke an account already authorized by the provider. A missing reply, unsupported prompt or ambiguous profile cannot confirm sign-in.

The adapters expect a Codex device prompt, an Antigravity browser link with a return code, a Claude Code authorization link with a return code or a Grok Build browser link. CLI versions and account settings can change these flows. Check each with a fresh authorized profile, including refusal, expiry and disconnection, before release. Validate task permissions separately.

## Additional verification on #441

Local macOS arm64, Go 1.27.5. The initial full race run was interrupted to free the workstation. The scoped `scripts/check.sh` run used a Go test name filter and one package at a time. Formatting, module verification, vet and selected race tests passed. The unfiltered suite belongs to the hosted checks for the PR head. Ordinary local macOS checks now run at background priority with one Go scheduler thread unless overridden. This is a scheduling preference. A busy test can still use one free core.

Two loopback clients with a fake installer and CLI exercised a fresh installation, duplicate requests, cancellation, code submission and reuse of a confirmed account. The installer ran once. Focused race checks also covered rejection of a consumed login request, private browser opening from the desktop only, and the URL and device prompt parsers. The agent lifecycle dialog passed in Chromium and WebKit. No live model call, real provider approval, deployment or release.
