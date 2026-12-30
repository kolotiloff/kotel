# Kotel roadmap

- [x] **T-602** Request fresh storage measurements from every computer with one click and show the result per device. Keep the last successful measurement when a computer is unavailable.

- [x] **T-601** Use the same decimal megabytes in all size displays, including storage settings for existing networks.

- [x] **T-600** Display available task history when opening its outcome from a notification. Checked on short and long archives.

- [x] **T-599** Preserve task sidebar scroll and tooltip position through refreshes and task selection. Checked in WebKit and Chromium.

- [x] **T-598** Show the current task count next to each project name in the sidebar. Verified project and computer groupings.

**T-596** · Include the floating chat placement, resize and scrollbar fixes in the next functional update.

**T-595 signed update verification** · Resume the existing signed 1.0.60 draft after the release test correction. The application revision stays at 2a12462c.

**T-595 review** · Verified the compact storage scope, immediate saves and settings card headings and the straight lower-edge notification timer. Proceed to combined release checks.

**T-595** · Include the reviewed storage layout and separate notification countdown in the combined release.

**T-594** · Network storage and matching chat/notification margins are part of the 1.0.60 candidate. Complete hosted checks before publishing the combined update.

**T-592 / T-593** · Ship update archive retention and consistent click and drag cursors with the notification changes.

## Resume here

**T-591** · Verify upper-right notification cards together with the other 1.0.60 changes.

**T-590** · Include coordinator self-updates on macOS with T-586–589 in 1.0.60 (361). Verify the PR revision and signed installations on all five targets.

**T-589** · The next update archives successful tasks immediately by default and shows completion cards for tasks from either source. Explicit delay and card preferences are preserved.

**T-587 and T-588** · [PR #475](https://github.com/kolotiloff/kotel/pull/475) combines sender timestamps, the sidebar Chat entry and a Play action for stopped tasks. Review together for the update after 1.0.59.

**29 December 2026 · T-586.** Review [the new Chat entry](TEAM_CHAT.md#floating-chat-layout-t-580) on `feat/t-586-chat-entry` separately from 1.0.59. Keep the sidebar action and its compact fallback together. Continue T-585 after the UI review.

- [x] Review the coordinator skill and worker instructions against tool routing, addressed messages and actual waiting behavior.
- [x] [1.0.59 (360)](https://github.com/kolotiloff/kotel/releases/tag/v1.0.59) shipped from `c92e690453189d8a1f035c4245612f1533bca4b6` after the [combined checks](https://github.com/kolotiloff/kotel/actions/runs/52371247602). All five targets passed the [signed install and public channel checks](https://github.com/kolotiloff/kotel/actions/runs/52385944795). Keep live agent acceptance deferred.

**1.0.59 · T-583.** Worker mentions, task links and separate notification controls for each chat category shipped. See [Project workers](TEAM_CHAT.md#project-workers). Live agent acceptance remains deferred.

**1.0.59 · T-582.** Remote Macs support direct signed downloads for both individual and batch requests. Older receiving Macs need a local update or transfer to 1.0.59 first. Subsequent requests can download directly while Kotel is open. Isolated tests cover a queued request, an empty cache, a signed release and an invalid signature. Keep live upgrades deferred.

**28 December 2026 · T-575.** [1.0.58 (359)](https://github.com/kolotiloff/kotel/releases/tag/v1.0.58) shipped after [all five signed update targets passed](https://github.com/kolotiloff/kotel/actions/runs/52182429806).

**1.0.59 · T-580.** Chat floats over Kotel, with separate panel and list resizing. Reopening restores available messages during refresh. Cached room switches reuse the loaded page. Desktop badges, conversations and active coordinator waits follow chat events. Confirmed contact wakes queued sends. See the [floating layout](TEAM_CHAT.md#floating-chat-layout-t-580) and [chat performance rule](TEAM_CHAT.md#chat-opening-performance).

**1.0.59 · T-577.** Implemented default active-turn corrections with explicit `delivery: "queue"` and checkpoint fallback. Tested local MCP, paired delivery, unsupported executors and idempotent retries. Check live provider acceptance when authorized.

**1.0.59 · T-579.** [PR #470](https://github.com/kolotiloff/kotel/pull/470) includes the text-only chat list, right-aligned unread counts and the task thread background. Team has General chat. Project rooms are Administrators, Coordinators and Workers.

**Manual update transfer (T-578).** Interrupted transfers can retry their own partial package. Window receipts and macOS updater readiness are covered in development. Field confirmation on the original MacBook and Mac mini is deferred.

**27 December 2026 · Priority 1 · T-567 and T-570.** [PR #460](https://github.com/kolotiloff/kotel/pull/460) combines gateway recovery and notes in an active run. The [paired fixture](reports/T-567-gateway-reconnect.md#coordinator-note-during-a-gateway-outage-t-570) covers note delivery and reporting across a 48-second interruption. Keep historical stage 1.2 and 1.3 incidents and live acceptance open.

**27 December 2026 · Stage 1.3 · T-567.** The [paired retest](reports/T-567-gateway-reconnect.md#early-cli-exit-and-mcp-history) confirmed distinct history entries for early CLI errors and full delivery of a 22,380-byte clarification. Continue with the historical startup and clipped-instruction cases. Historical stage 1.2 incidents and live trials remain open.

**27 December 2026 · T-563.** [1.0.57, build 358](https://github.com/kolotiloff/kotel/releases/tag/v1.0.57) shipped from `67bb0f93` with [T-559 through T-561](https://github.com/kolotiloff/kotel/pull/451). [Publication](https://github.com/kolotiloff/kotel/actions/runs/52044683680) verified the signed update on five targets. Stay on [priority 1](#1-fix-work-blocking-bugs). Paired timeouts and the related command, session and discovery controls are recorded in [the isolated results](reports/T-553-paired-timeouts.md#t-563-verification). The 1.4 note and final report survived reopening both isolated stores and replayed envelopes. Keep the earlier older-peer HTTP 502 open until a matching trace is available. The controlled four-image report passed on the combined build. Keep live trials deferred.

### Completion visibility (T-581)

The existing notification stack and task sounds share one event feed on the initiating computer. The two switches in Notifications control in-window cards and sound independently. The general pop-up setting still applies. Current sidebar placement and archive delays are unchanged.

- [x] Show the project, title, executing computer, agent, model when known and confirmed active duration in a clickable card. Use the existing three cues for coordinator task reports, failures and open questions for the owner.
- [x] Verify a burst, replacement for the same task, opening an archived report, dismissal, muted cards, sounds alone and silent startup in WebKit and Chromium fixtures.
- [x] Give all right-side notices a compact shared width with equal space around the leading icon and single-line task titles. Align chat list text with the team title at default and minimum widths.
- [x] Verify three native sound completions, task cards and click targets on isolated macOS profiles, including an archived conversation.
- [ ] Repeat native delivery and navigation checks on the packaged release candidate.

### Previous baseline

**26 December 2026 · T-557 and T-558.** [1.0.56, build 357](https://github.com/kolotiloff/kotel/releases/tag/v1.0.56) shipped from `be8bafdb` on 26 December 2026 UTC. Keep [work-blocking issues](#1-fix-work-blocking-bugs) first. Check task status animation cost on long commands. Live trials of [coordinator wakes](TEAM_CHAT.md#switching-project-tabs-t-558) and [model context](MODELS.md#codex-context-in-kotel-t-557) remain deferred.

### Previous release plan

**26 December 2026 · T-556 · Stage 11.** [1.0.54](https://github.com/kolotiloff/kotel/releases/tag/v1.0.54) shipped. Verify [first open and personal coordinator conversations](TEAM_CHAT.md) on mixed versions. Keep live trials deferred. Priority 1 remains open.

### Earlier plans

**26 December 2026 · T-555 · Stage 11.3 and priority 1.** Chat opens at unread messages and pages in both directions. Project rooms now follow coordinator replacements and record each change in the coordinator timeline. The next update combines project coordinator conversations, human chat, picture attachments, paired command fixes and image reads. See [verification](reports/T-555-project-coordination.md). Baseline 1.0.53 at `def8a05f`. Await the owner's local review before release. Leave working computers and the deferred sign-in trial alone.

**26 December 2026 · Priority 1 · T-554.** [Paired project image reads](reports/T-554-paired-images.md) follow the 1.0.53 release. Verify both updated endpoints in isolation, then check actual model recognition on an approved idle pair. Keep live work uninterrupted.

**25 December 2026 · T-549, stage 11.1 in progress.** The urgent T-552 update isolates the work-blocking fixes from [remote sign-in](https://github.com/kolotiloff/kotel/pull/441) and chat. Live sign-in and updates on busy computers are deferred by the owner. During that pause continue [human chat](#11-team-chat-and-project-coordinators) in isolation. Independent browser windows passed the loopback tests. The participant view and searchable project list preserve drafts and unread messages. D-634 and D-635 cover the project header, shortcuts and network labels. Keep chat unpublished until the owner checks the local preview. Next verify native desktops and mixed versions.

**25 December 2026 · Priority 1 — [Fix work-blocking bugs (T-550)](#1-fix-work-blocking-bugs).** [T-552](reports/T-550-reliability.md) isolates the reliability changes for the urgent update on `fix/t-552-antigravity-hotfix` from `3c11f53a`. Remote sign-in and team chat stay on separate branches. Review CI, then compare the reported diff on an idle, disposable Unity Version Control workspace with both peers updated. Live acceptance remains open across all six groups. Keep T-551 ahead of Harness tuning.

**Baseline** — [Kotel 1.0.52, build 353](https://github.com/kolotiloff/kotel/releases/tag/v1.0.52), `62c252cd`, includes T-546 and T-547. [T-548](https://github.com/kolotiloff/kotel/pull/438) merged later at `3c11f53a`. Record the actual versions on the initiating computer, project executor and agent host for each reproduction.

### T-547 API worker feedback

- [x] [Reproduce the model routing split](reports/T-547-api-feedback.md), check explicit shell deadlines and distinguish missing presence from a denied or uncertain operation.
- [ ] Stage 6 follow-up on updated hosts. Check the reasoning routes, parallel tasks, host approval in the background and live delivery after reconnecting.

### T-546 Overnight coordinator report

The [route investigation](reports/T-546-worker-reliability.md) covers the report supplied on 24 December. Keep owner data, logs and device identifiers private.

- [x] Review the report and distinguish the project executor, provider host and initiating computer using the available history.
- [x] Separate the OpenAI API route with Kotel Harness, the paired native agent and direct CLI tasks. Check the recorded launch before attributing a failure to a provider.
- [x] Reproduce the version check, command deadline, duplicate calls, report validation and lost replies with fixtures. Preserve uncertain outcomes.
- [x] Record limits of the evidence by route.
- [ ] Stage 6 follow-up when authorized. Verify on updated peers with fresh isolated tasks, including parallel connections, reporting, delivery and state after reopening. Archive each finished test task immediately and confirm it disappears from the initiating view. Do not retry the owner's work.

### Default order

Resume **1 → [remote sign-in](#remote-sign-in-t-551) → 2 → 3 → 4 → 5 → 6 → 7 → 8 → 9 → 10 → [11](#11-team-chat-and-project-coordinators)**. Use the related network, recovery and provider checks in stages 4–6 now for the reported failures. Keep broader performance and feature work in its existing order. Repeat the stage 10 audit for each candidate. Release approval, paid API experiments and migration of the owner's network require separate instructions.

### Deferred local engine evaluation (T-526)

The owner requested planning only. This is outside the numbered stages and the five-harness comparison. Wait for a separate go-ahead before installing software or downloading weights.

- [ ] Check PC-1's GPU, driver, available memory and disk space against [Meta's requirements](https://github.com/meta-models/muse-inference). The original plan assumed a Linux CUDA package. Recheck supported platforms first. On Windows, verify whether an existing WSL 2 environment can run the server and expose it on loopback. Compatibility is unconfirmed.
- [ ] If compatible, select the [Muse Glimmer 1.5 30B package](https://github.com/meta-models/muse-inference/blob/main/models.yaml) for the device. The original estimate was about 16.5 GB for CUDA INT4 text weights alone, plus space for the runtime and cache. Check the current size before downloading on PC-1.
- [ ] Evaluate muse-inference as a local engine with the existing harness selector. Verify discovery, loading on demand, tool calls, cancellation and unloading. Test a fresh read-only task locally and from a paired computer without changing existing model settings.

## Token usage audit (T-585)

**Current step after 1.0.60.** [The signed release is public](https://github.com/kolotiloff/kotel/releases/tag/v1.0.60). The floating-chat follow-up is [PR #478](https://github.com/kolotiloff/kotel/pull/478). The [measured baseline](reports/T-585-token-baseline.md) identified the repeated worker chat traffic addressed by T-597.

- [x] Measure worker and coordinator startup instructions, schemas, empty and busy worker inboxes, read acknowledgements and repeated wait guidance on isolated stores with one and six workers.
- [x] Separate the archived provider counters into fresh input, cached input and output and record the missing matched chat comparison.

**T-585 follow-up after 1.0.59.** In an isolated six-worker fixture the roster used 1,492 of 1,616 bytes for an empty inbox. Repeated wait guidance used 860 of 967 bytes. These measurements describe payload sizes only. Compare provider usage before changing delivery.

- [x] Shorten repeated coordinator wait guidance. Verified timeouts, remote reports, cursor advancement and mode changes on the [isolated pair](reports/2026-12-29-t585-wait.md).
- [x] Shorten waiting reminders on unchanged task lists and consolidate worker chat instructions. See the [paired measurements](reports/2026-12-29-t585-repeated-inputs.md).

- [x] Measure repeated task notes and command output. The [paired note and command audit](reports/2026-12-29-t585-notes-and-output.md) distinguishes delivery, explicit rereads and the context carried into later model requests.

- [x] Query note delivery by operation ID and compact native Antigravity continuation history. Verified shared CLI discovery and task completion on a project-only peer in the [paired comparison](reports/2026-12-29-t585-status-and-resume.md).

- [x] Measure report and image replay at the coordinator and native worker boundaries. The [paired report and image audit](reports/2026-12-29-t585-report-image-replay.md) covers ordinary waits, explicit rereads and the latest-four picture list across several reports from the same task.
- [x] Restore access to owner-supplied task and correction attachments on the shared Antigravity route. The [paired attachment check](reports/2026-12-29-t585-native-attachments.md) covers the first run, same-name correction inputs, explicit reads, an expired reference and a subsequent continuation.
- [x] Preserve attachment discovery when coordinator history clips a long report. Verified all five pictures across three reports, including two with the same filename, on the [isolated pair](reports/2026-12-29-t585-clipped-report-pictures.md).
- [x] [Compare startup instructions and tool catalogs](reports/2026-12-29-t585-startup-context.md) across external and owner-enabled coordinators, managed workers, shared Antigravity and the built-in worker.
- [x] Deliver the owner-enabled coordinator workflow once at launch. See the [startup comparison and remote dispatch check](reports/2026-12-29-t585-direct-coordinator-startup.md).
- [x] Measure idle and busy runs with one and six workers on the [isolated pair](reports/2026-12-29-t585-worker-activity.md). Worker request content, local cache measurements, output and coordinator traffic are recorded separately. Whole-task cloud billing remains deferred.
- [x] Shorten repeated `start_task` waiting instructions while keeping the current command. Verified all six reports in the [paired dispatch comparison](reports/2026-12-29-t585-dispatch-acknowledgments.md).
- [x] Rank remaining repetitions by fresh and cached input on the isolated pair. See the [cache-aware comparison](reports/2026-12-29-t585-cache-priorities.md) for per-event savings and six-worker totals.
- [x] Deliver a short initial result for long commands and let the worker retrieve lines from the captured output. The [paired command-output check](reports/2026-12-29-t585-command-output.md) covers failure diagnostics, isolated references, note acknowledgment, a single command execution and report delivery.
- [x] Reference already-visible unchanged lines in overlapping file reads. The [paired comparison](reports/2026-12-29-t585-overlapping-reads.md) covers changed rows and loss of the source during compaction. File and task isolation have focused regression coverage.
- [x] Shorten repeated waiting guidance on coordinator answers and continuations. The [paired follow-up check](reports/2026-12-29-t585-followup-wait.md) measured fresh and cached input and verified delivery of all twelve reports.
- [x] Consolidate the built-in worker instructions that repeat tool descriptions. The [paired startup check](reports/2026-12-29-t585-worker-prompt.md) measured 887 → 718 reference tokens and verified delivery of each file marker in its task report.
- [x] Measure all four changes together for the entire coordinator and worker workflow. The [combined task measurement](reports/2026-12-29-t585-combined-task.md) covers one worker and six concurrent workers, including the follow-up reports.
- [ ] Deferred at the owner’s request: compare whole-task hosted Codex usage on the isolated pair once a test login is available.
- [x] Align native Antigravity guidance with its available tools. Verified a [blocking question, coordinator answer and final report](reports/2026-12-29-t585-native-question.md) across the isolated pair, including a replayed answer.

**T-597 · Worker chat follow-up.** Completed compact receipts and conditional rosters in the worker tool. A two-profile gateway outage, coordinator takeover and directed messages passed the isolated checks. Six warm empty inboxes used 684 bytes; six acknowledgements used 222 bytes. Continue the provider comparison when live trials resume.

## Priority 1: Speed up automated checks

The owner moved the full test speedup ahead of the release. Use hosted job execution times rather than time waiting for a runner.

**T-576.** First optimization pass implemented after T-577 and T-578. The combined [release candidate run](https://github.com/kolotiloff/kotel/actions/runs/52173817528) measured about 25 minutes for `internal/supervisor` on macOS, 23 minutes on Linux, and 9–10 minutes for `internal/core`. The two browser engines ran 62 scenarios serially in about 21 minutes.

- [x] Collect package and top-level durations from the same native race runs and report the slowest tests. Compare build and runner overhead separately in the hosted logs.
- [x] Remove race runtime exit sleeps in supervisor child fixtures. Six local tests took 48.32 s vs 98.25 s. Keep the parent race runtime and task timeouts unchanged.
- [x] Run Chromium and WebKit in parallel on CI. Two local scenarios across both engines took 17.97 s vs 32.14 s. Keep local runs serial by default.
- [x] Review hosted bottlenecks, split long race and UI groups, reuse empty queues and remove only full-package Windows repeats. Keep required Windows checks.
- [x] [Compare successful execution times](https://github.com/kolotiloff/kotel/actions/runs/52371247602) after T-576. The longer browser group took 6m40s, macOS stable 9m26s, Linux stable 11m18s and Windows 7m43s. These exclude queue time and failed attempts. One mock Codex startup timed out on macOS and passed on retry. Monitor that case and preserve the signed update checks.

## Start any stage

**For a new Kotel session.** Give the session this file and the stage number. No earlier chat is required. For example, "Read docs/ROADMAP.md and complete only stage 4." The block below each heading also works as a standalone prompt. When given a stage number, work only on that stage. An independent stage does not move the default priority past unfinished work.

Read the project's [working rules](../AGENTS.md), [current handoff](HANDOFF.md), [task list](TASKS.md) and the evidence in the selected section. Check the current branch and open PRs. If the change has shipped, verify it before deciding whether further changes are needed. Use a fresh test session for authorized live work.

If the working branch lacks this file, read it from the latest main branch or, before integration, use `git show origin/docs/t-523-roadmap:docs/ROADMAP.md` after fetching the documentation branch. There is no need to switch branches to read the plan. All paths below are relative to the repository root unless they are Markdown links.

For a request without a stage number, follow the order above.

1. Check **Resume here** against the latest handoff, task records and actual revisions. Reconcile stale checkboxes with recorded evidence. Continue a partially completed step from its last verified result.
2. Take the first unfinished step in priority order. If it needs a busy computer, an account or approval, record what would unblock it. Do the remaining independent work in that stage. If all remaining priority 1 work is blocked, record the prerequisites and report the blockers before switching priorities. For later stages, take the next available stage when the entire stage is waiting. Revisit deferred checks when the blocker clears.
3. Before handing off, update **Resume here** with the next actionable step, prerequisites and revision. Keep blocked steps unchecked. If all work is verified or waiting, report that state.

A stage can start against the published baseline even when an earlier change is awaiting review. Record the exact revision used.

| Stage | Status and next check | Environment |
| --- | --- | --- |
| [1. Fix work-blocking bugs](#1-fix-work-blocking-bugs) | **Current · T-550.** Command stalls, parallel agents, task access, delivery, screenshots and earlier regressions. | Isolated workspaces and paired clients |
| [2. Improve Kotel Harness](#2-improve-kotel-harness) | Retain D-607. Catch missing minimum counts, preserve correct drafts and reduce repeated reads. | Matched faulty and valid drafts |
| [3. Compare five harnesses](#3-compare-five-harnesses) | Pilots complete. Repeat linked records, new hard tasks and supervised Windows edits. | Same Qwen 4 model and NInfer build on an idle host |
| [4. Network and queues](#4-network-and-queues) | Measure paired load and investigate timeouts. Test transfer between independent hosts. | Disposable projects and an isolated network |
| [5. Process safety and recovery](#5-process-safety-and-recovery) | Short guard checks passed. Measure sustained idle load and recovery. | Disposable recovery targets |
| [6. Cloud agents and statistics](#6-cloud-agents-and-statistics) | Reuse T-546 evidence. Verify live counters, access boundaries and continuation. | Authorized provider hosts |
| [7. Dust photo generation](#7-dust-photo-generation) | Shipped in 1.0.49. Check projector identity and material errors. | Matching model and projector |
| [8. Benchmark accuracy](#8-benchmark-accuracy) | 14 fixtures and eight live controls recorded. Investigate the stream timeout and repeat affected controls. | Same grader and model |
| [9. Desktop dictation](#9-desktop-dictation) | Shipped in 1.0.49. Virtual input passed. Owner to confirm physical recording. | Windows and Linux microphones |
| [10. Audit and release](#10-audit-and-release) | 1.0.52 published. Audit the next candidate separately and retain the final VCS check. | Clean upgrade targets |
| [11. Team chat and project coordinators](#11-team-chat-and-project-coordinators) | T-549 WIP in [#442](https://github.com/kolotiloff/kotel/pull/442). See the [chat plan](TEAM_CHAT.md). | Two isolated networks, three members, two projects and fake coordinators |

**Availability.** Check that each host is free before use. Preserve working sessions and use isolated projects. Record any missing machine or account and the exact check it blocks. A simulation cannot establish a live result.

When a stage advances, update its checkboxes and the current stage here. Record the task IDs in [TASKS.md](TASKS.md), results in [LOG.md](LOG.md) and the exact next action in [HANDOFF.md](HANDOFF.md). Include the revision, environment, checks passed, failures and pending live checks. Mark a stage complete only when its exit condition is met. Keep release approval separate from a request to work on one stage.

For a handoff, leave one short record per stage so another session can resume it directly.

```text
Stage and task IDs | status (pending / in progress / blocked / verified)
Branch, revision and environment | tested versions and devices
Changes and evidence | checks run, observed results and report path
Open checks | exact next action, required hardware or permission
```

## 1. Fix work-blocking bugs

> Run stage 1 (T-550, D-625). Reproduce each failure in isolation, fix confirmed defects and add regression coverage. Start with a controlled command that stalls. Keep private tasks, identifiers and logs out of the repository. Never replay the owner's work.

The 25 December journal snapshot contains 16 new coordinator reports on 1.0.52 and 28 earlier reports. Numbers below refer to their positions in that snapshot. Several reports cover multiple attempts. Use the earlier [worker investigation](reports/T-546-worker-reliability.md) and [API findings](reports/T-547-api-feedback.md) to distinguish paired native agents from API and direct CLI runs.

- [x] T-561. Show elapsed wait time for owner and coordinator questions on the existing sidebar clock.
- [x] T-560. Keep newly successful tasks visible for one minute by default, show elapsed seconds inline and verify the transition to history locally.
- [x] T-559. Compare the moving highlight in isolated WebKit, test meter updates on an unchanged transcript, shared reads across panes, and hidden task and chat recovery.
- [x] Align the chat header, show the chat list on demand or in a left column with active room counts, restore the team page on return and show temporary human typing hints in a shared room. Keep [live acceptance](TEAM_CHAT.md#switching-project-tabs-t-558) separate.
- [x] Mirror the unread badge setting and count in the macOS menu bar. Verify changes in isolation with native controls.
- [x] Float and dock chat inside the window. Preview or disable a local notification sound.
- [x] Share the task microphone and input spacing with chat. Check insertion, in-place cancellation and restoration of the attachment button with simulated dictation.
- [ ] Measure whole-window CPU on an updated idle client during a long command, multiple visible panes and a hidden window when a live trial is appropriate.
- [x] Reconcile the snapshot with the shipped baseline. Exercise controlled cancellation, five active CLI fixtures, long paged instructions, lost initial responses, late note confirmation and a four-path report in isolation. See [local checks and remaining evidence](reports/T-550-reliability.md).
- [x] Classify seven follow-up Antigravity reports (45–51) and test the difference between tool discovery, a first read and a final report. See the [follow-up](reports/T-550-reliability.md#antigravity-follow-up) and D-629.
- [x] Verify paired command timeout delivery on isolated workspaces. See [the isolated results](reports/T-553-paired-timeouts.md#t-563-verification) for a follow-up read and explicit host refusal after timeout. Keep idle device trials open.
- [x] T-563. Exercise direct and paired comparisons, open output pipes, five shared sessions and CLI exit before reading the task. Fix an apparent successful exit with incomplete output, stale session cancellation during a login check and missing startup evidence.
- [x] Reproduce the shared 403 on five sessions after a temporary version probe failure and exercise a real denial in the same fixture (T-552). The reported 502 on an older project peer still needs separate verification.
- [ ] **1.1 Command stalls and cancellation (42, 44).** All five cancelled tasks had already run commands. Their last commands included `cm diff`. Ten commands containing it went over 20 minutes across Helium and Neon at the initial review. The two then pending were later reported as silent from acceptance. Their histories show five and nine completed commands followed by an unmatched start and a wait of about 47–49 minutes until cancellation. Compare direct and paired execution with a quick diff, a blocked or interactive diff and a slow unrelated command. Trace process exit, open pipes, tool result and delivery. Show the pending step and elapsed time. Verify cancellation and explicit timeouts end the owned work safely, preserve unrelated processes and allow a fresh task. Check the stall now, leaving the general [VCS discovery audit](#10-audit-and-release) for stage 10.
- [x] **1.2 Shared gateway, controlled disconnect and reconnect (T-567).** [Verified](reports/T-567-gateway-reconnect.md) one run per task and recovery of five ready replies after a short outage. Reproduced the two remaining gaps.
- [x] **1.2 Shared gateway, recover the original turn (T-567).** [Verified](reports/T-567-gateway-reconnect.md#candidate-retest) that an interrupted upload reaches the host and a cached reply returns after an 8-second cut. Each of the 15 tasks recorded one run, one command and one report. Both scenarios also passed [48-second outages](reports/T-567-gateway-reconnect.md#48-second-acceptance).
- [x] **1.2 Live coordinator notes across gateway loss (T-570).** The [combined regression](reports/T-567-gateway-reconnect.md#coordinator-note-during-a-gateway-outage-t-570) checks one delivery and one report from the original run on the isolated pair.
- [x] **1.2 Shared gateway, automatic host status (T-567).** [Verified](reports/T-567-gateway-reconnect.md#automatic-host-status-after-reconnect) that the original host becomes available on its own after 48 seconds offline. The same pair accepted a new task on the first attempt and recorded one run for each of the five original tasks.
- [x] **1.2 Parallel Antigravity, single-task failure (T-567).** [Verified](reports/T-567-gateway-reconnect.md#parallel-failure-isolation) a host refusal and a reply timeout on the isolated pair. In each five-task batch the affected task recorded a specific error, and the other four reported on their original runs.
- [x] **1.2 Parallel Antigravity, HTTP 502 and 409 (T-567).** [Verified](reports/T-567-gateway-reconnect.md#parallel-http-502-and-409) two 502 sources, a cached reply recovery and a host sequence conflict. Each fault affected one of five tasks. All 20 tasks ran once.
- [ ] **1.2 Parallel Antigravity failures (31, 32, 34, 36–39, 41, 43, 45, 48, 49).** Reproduce five simultaneous tasks sharing one agent host. Cover three deadline failures, HTTP 403 on four tasks including two almost simultaneous refusals, two reported HTTP 502s, another 502 seen later in history and one HTTP 409. Trace startup, command execution, reply lookup and reconnect separately. Verify session isolation, explicit access denial, actionable errors and continued progress on unaffected tasks. Recover an existing result once. Never resubmit an operation with an uncertain outcome.
- [x] **1.3 Paired MCP startup and long clarification (T-567).** [Verified](reports/T-567-gateway-reconnect.md#paired-mcp-discovery-and-long-clarifications) failure without a false report and byte-exact delivery on a normal continuation, a continuation after a missing read and a note sent during a run.
- [x] **1.3 MCP stage on early CLI exit (T-567).** [Verified](reports/T-567-gateway-reconnect.md#early-cli-exit-and-mcp-history) history messages for nonzero exits before a confirmed connection, after initialization and after tool discovery. The exit after a task read followed the ordinary failure path.
- [x] **1.3 Long direct and paired Antigravity briefs (T-550).** [Isolated controls](reports/T-550-direct-antigravity-pages.md) delivered the 22,380-byte clarification byte for byte with Unicode and JSON escapes, while keeping short responses in one page. Live provider and historical incident acceptance remain open.
- [ ] **1.3 Missing tools and clipped instructions (29, 35, 40, 47, 50, 51).** Test local and paired Antigravity startup with missing MCP tools and exit before `read_task`. Diagnose each case before work starts. Reproduce a 22,380-byte follow-up with 12,498 bytes omitted by the CLI. Keep the latest note, run and current request readable without access to files on the agent host. Verify a resumed worker can read, ask and report for the correct run.
- [x] T-563. Finish a remote note run while origin delivery is delayed. Reopen both stores, deliver and replay the pending events, then check one final report and delivered notes. Keep live provider and mixed-version coverage open.
- [ ] **1.4 Notes, progress and replies (30, 46).** Check the rejection of the Neon effort on a note following a successful initial run. Preserve the selected model and avoid automatic retries. Reproduce a note received and answered on the executor while the sender still shows it queued. The final report later arrived. Compare 1.0.52, mixed versions and both peers with [T-548](https://github.com/kolotiloff/kotel/pull/438). Interrupt the connection during a tool-heavy run. After reconnect and reopen, reconcile queue acceptance, handoff, visible reply and final report on both sides, with no duplicate note or lost text.
- [x] **1.5 Project image input, controlled test (T-554).** Return a typed MCP image from paired `read_file` while retaining the existing file permissions.
- [ ] **1.5 Project image input, live acceptance.** Verify that a paired visual agent can describe an unseen test image using only the project toolbox.
- [x] **1.5 Screenshots in remote reports, controlled acceptance (33).** The isolated Antigravity test CLI attached four project-relative PNGs. The sender persisted all four originals byte for byte and loaded the previews in one 60,418-byte MCP response. The next coordinator call succeeded. Provider and mixed-version acceptance remain open.
- [ ] **1.6 Earlier regressions (1–28).** Verify previous fixes against the current build. Cover rejected answers and reopened questions, missing progress or completion, stale running tasks and locks, Unity child processes and readiness handoff, missing outage and recovery events, stuck or misleading update indicators, prior report access, task visibility and cancellation across coordinators, and rejected reports after resume. Preserve project permissions and process ownership. Record which cases pass, recur or still need evidence. Fix each confirmed regression here.

**Done when** each group has a recorded reproduction or passing control, a verified outcome for each confirmed defect and regression checks on the affected routes. Record versions, missing live checks and any blocker. Keep unresolved cases open. Continue with [remote sign-in](#remote-sign-in-t-551) after priority 1.

### Earlier fixes shipped in 1.0.48

The original stage 1 shipped in [1.0.48](https://github.com/kolotiloff/kotel/pull/423). Recheck T-521 and T-522 only for a regression.

**Integration.** [#411](https://github.com/kolotiloff/kotel/pull/411) at `e280c6fe` and [#412](https://github.com/kolotiloff/kotel/pull/412) at `652557ee` predate the API routing changes and the moving arrow shipped in 1.0.46. Use the [combined verification](reports/2026-12-19-t528-roadmap-integration.md) to avoid applying the old patches twice.

- [x] Reproduce the Whisper Tiny download in `scripts/check-window-dictation.cjs`. Check the active arrow with motion enabled, a stationary arrow with reduced motion and the cancel control on hover. Keep available updates stationary.
- [x] Check the same progress states in computer rows, notifications, the install dialog and Harness settings. Exercise failure, retry and restart. Check vertical alignment of the icon, label, timer and chevron. Verify compact labels at 5, 20 and 80 seconds and hidden counters before five seconds.
- [x] Exercise coordinator `continue_task` with and without `model`. Verify the same conversation, agent, computer and access. Reject a live switch, a different provider, a pinned local model change and conflicting retries. Confirm a repeated identical request starts one follow-up.
- [x] Combine the reviewed changes on a test branch. Resolve overlapping task and handoff entries. Run `bash scripts/check-window.sh` and `bash scripts/check.sh`. Recheck hosted jobs including the cancelled Mac job.

Keep the combined browser and platform results as regression controls.

### Remote sign-in (T-551)

The owner requested this immediately after T-550, before stage 2.
- [x] In [draft #441 only](https://github.com/kolotiloff/kotel/pull/441), add opt-in install and sign in for a personal peer. Exercise a fresh install and an existing CLI with two isolated clients, a fake installer and browser challenge, cancellation and reuse of a signed-in profile. Check the dialog in Chromium and WebKit.
- [ ] On two updated, idle clients with an owner present, verify fresh installation, browser approval and the actual profile for each CLI. Check unsupported versions, expiry, network loss and permissions separately. Never replay an uncertain login.

## 2. Improve Kotel Harness

> Run stage 2 of docs/ROADMAP.md only (T-538, T-510, T-493, T-500, T-501). Use fresh isolated projects on the Mac to diagnose redundant checks, then compare the original and changed worker. Preserve the grader and record quality, calls, time and token use.

**Next experiment (T-538).** Start with [the rejected exact-count change](reports/2026-12-22-t538-exact-count.md#decision). It fixed 5/8 faulty drafts versus 4/8 but kept only 7/8 working drafts correct versus 8/8. Median review on valid starts rose from 3.75 to 6.97 seconds. Keep D-607. Test whether a required event can be absent at completion, preserving earlier guards, signed contributions and independent constraints. Grade intermediate edits, final files and exact replies separately. Compare time and calls on the same inputs before moving to fresh tasks.

**T-538 evidence.** [Self-review and comparison protocol](reports/2026-12-20-t538-review.md) covers lost declarations, state changes, correct drafts and the long repair. D-578 separates [check discovery](reports/2026-12-20-t538-review.md#check-discovery) from successful execution.

**T-529 in progress.** The [local comparison](reports/2026-12-19-t529-harness-checks.md) covers interrupted checks, a real defect, unchanged writes and both compaction controls. On the Mac the new worker passed two short contracts out of four. Keep the speed and dependent repair checks open.

**T-532.** [Missing edit experiment](reports/2026-12-19-t532-edit-trial.md) with separate checks for the file, command and exact answer. Keep this experiment private to the test driver.

**Start here.** The [four-project comparison](reports/2026-12-17-t510-buffered-delivery.md) found 4/4 complete contracts in 76.223 s and 46 calls for Kotel versus 3/4 in 72.564 s and 32 calls for the reference. The [repeat checks](reports/2026-12-17-t510-overnight.md) already cover unchanged writes. T-563 also preserves an interrupted check when a shell exits successfully but its output remains open. In `internal/localagent/`, inspect `runner.go`, `review.go`, `tools.go` and `compaction.go`. The original comparison ran alongside other tests. Repeat on an idle host before drawing conclusions about small timing differences.

- [x] Reproduce a stuck loop and double counting on a two-job case. Test review instructions on fixed drafts and separate reasoning-only replies from token limits. See [T-535](reports/2026-12-20-t535-harness-boundaries.md).
- [x] Distinguish prohibited checks from unresolved failures in the instructions and bounded review reminder. Exercise exact replies, failures and interrupted commands. [T-534](reports/2026-12-20-t534-harness-review.md) records the limits of prompt-based review.
- [x] Compare isolated newline feedback with the unchanged worker and trace an unwanted review turn on real file edits. See [T-533](reports/2026-12-19-t533-feedback.md).
- [x] Reproduce a false self-check, a real defect, an interrupted child hidden by a successful wrapper and an unchanged write. Trace each extra model turn back to its cause.
- [ ] Check missing minimum counts against correct alternatives and signed contributions. Preserve every passing control through intermediate edits as well as the final result.
- [x] T-538. Reduce repeated file context when a review hint is visible. Keep bounded command failure and incomplete output evidence across repeated compaction. See [the scripted comparison](reports/2026-12-27-t538-repeat-reads-and-compaction.md).
- [ ] Compare full task latency and unnecessary commands on matched saved inputs. Retain evidence of failed or interrupted checks until a meaningful change or a valid result resolves it.
- [x] Compare [exact count](reports/2026-12-22-t538-exact-count.md) on 32 fixed review drafts and freeze the current implementation.
- [x] Compare [compact review](reports/2026-12-22-t538-compact-review.md) on fixed review drafts, linked records and fresh tasks with all five adapters.
- [x] Compare [signed terms](reports/2026-12-22-t538-signed-terms.md) on fixed review drafts, linked records and fresh tasks with all five adapters.
- [x] Compare [entry cases](reports/2026-12-22-t538-entry-cases.md) on fixed review drafts, linked records and fresh tasks with all five adapters.
- [x] Compare [early write protection](reports/2026-12-22-t538-early-write-guard.md) on repeated writes, changed dependencies and fresh tasks with all five adapters.
- [x] Compare [file evidence and corrections](reports/2026-12-22-t538-file-evidence.md) on saved drafts, changed files and two fresh tasks on all five adapters.
- [x] Compare [draft protection and timing](reports/2026-12-22-t538-review-progress.md) on clean and changed checkpoints, two long sessions and two new tasks on all five adapters.
- [x] Compare [owner updates and review](reports/2026-12-22-t538-owner-update.md) on clean and changed checkpoints, a long session and two new tasks on all five adapters.
- [x] Compare [first writes and transition checks](reports/2026-12-22-t538-first-write.md) using matched drafts, two new tasks on all five adapters and two long sessions with a correction.
- [x] Compare [backtracking checks](reports/2026-12-22-t538-backtracking.md) against faulty and working drafts. Replay long review messages through both compaction paths and repeat all five adapters.
- [x] Check [corrections and repeated runs](reports/2026-12-22-t538-corrections.md) on the same model. Separate improvements to the first write from later corrections and exact delivery.
- [x] Check [optional steps and review reversals](reports/2026-12-22-t538-skips.md) using opposite tie rules. Grade the file between edits and separate the initial choice from later choices.
- [x] Check [nested writes, incomplete results and first edit cost](reports/2026-12-22-t538-bindings.md) against working controls with an intentional local assignment.
- [x] Compare [scope, opposite ordering rules and stream headers](reports/2026-12-22-t538-scope.md) with independent repairs, matched controls and conditional replies.
- [x] Check [two new repairs and six matched controls](reports/2026-12-22-t538-dual.md) with delayed prerequisites, stack restoration, nested returns and identical rereads.
- [x] Compare [time to the first tool and matched repairs](reports/2026-12-22-t538-read.md) with controls and intermediate edits.
- [x] Check [guarded and unguarded continuations](reports/2026-12-22-t538-guards.md#matched-reviews) on six faults and six controls. Reconstruct intermediate writes and grade newly failing cases.
- [x] Separate [opening and review effects](reports/2026-12-22-t538-opening.md#matched-reviews) on six faults and five controls. Reconstruct intermediate writes and grade newly failing cases.
- [x] Check [terminal states and tie order](reports/2026-12-22-t538-terminal.md#matched-reviews) with required and optional actions, three correct files and per-input regression counts.
- [x] Compare [flag choices and guarded clocks](reports/2026-12-22-t538-ties.md#matched-reviews) on four errors and three working controls with the previous and experimental reviews. Separate time spent on repeated reads from actual repairs.
- [x] Trace [initial rows, returned sequences and equal-score branches](reports/2026-12-22-t538-boundary.md#same-saved-drafts) against correct files, including one identical file with a different required result.
- [x] Compare [eight faults and six correct files](reports/2026-12-22-t538-readback.md#matched-reviews) and test reuse of visible edits after a complete read.
- [x] Measure [focused reviews](reports/2026-12-22-t538-focus.md#previous-vs-final) on six faults and six working controls. Record extra repeats separately.
- [x] Test [immutable state and cached failures](reports/2026-12-22-t538-sequence.md#matched-reviews) on fixed drafts and working controls. Track edits and exact replies independently.
- [x] Recheck [suffix positions and repeated admissions](reports/2026-12-22-t538-transitions.md#matched-drafts) against the previous branch. Compare calls, edits and costs on both correct and faulty inputs.
- [x] Trace repeated admission and completed entries on [the same saved code](reports/2026-12-21-t538-logic.md#retained-items-and-repeated-admission). Keep the two rounds separate. The filter reminder helped in the pilot and lost two repairs on confirmation.
- [x] Replay correct and faulty drafts in both languages and separate incorrect success from extra commentary. [Delivery and timing](reports/2026-12-21-t538-replies.md#matched-review-controls) include two blocked tasks and four harder saved drafts.
- [x] Capture the [draft and final files](reports/2026-12-20-t538-review.md#ring-and-leases) on unseen ring and renewal tasks. Distinguish repaired code from delivery. Reproduce [forwarded test flags](reports/2026-12-20-t538-review.md#forwarded-test-flags) that only enumerate tests.
- [x] Run a long dependent repair without hints or a hidden 50-step cutoff. [T-538](reports/2026-12-20-t538-review.md#linked-records) finished all 55 records in 60 steps at normal context.
- [x] Verify completion after compaction with the revised summary. [Cedar](reports/2026-12-20-t538-review.md#completion-after-compaction) delivered exactly with 55/55 after four compactions. Only one of four revised runs met the contract.
- [ ] Improve reliability after compaction. Separate transport stalls from lost context and wrong final replies. Try up to four extra correction turns only as a controlled experiment with new evidence.
- [x] Alternate baseline and candidate on fresh held-out tasks. Record pass counts, time to first token, end-to-end time, calls, steps, input, cached input and output. Keep failures in the results.

**Done when** a reproducible comparison shows fewer unnecessary turns or lower elapsed time with all previously correct cases intact, genuine defects caught and no new loops. Record any gap to the fastest correct reference. A Mac result establishes the local result only.

## 3. Compare five harnesses

A disposable pair replayed the formats of Kotel Harness, Pi, Codex CLI, OpenCode and Qwen Code for a file read, a shell command and an edit. Live and archived task activity matched. Codex CLI now preserves an observed exit code through the same command pairing. Keep real Windows approval, quoting and matched model timings open.

> Run stage 3 of docs/ROADMAP.md only (T-538, T-492, T-493, T-509, T-510, T-515). Prepare an identical five-harness comparison on fresh tasks. Run Qwen 4 through NInfer on PC-1 only when it is free for tests. Compare each task with its fastest correct result.

**Next comparison (T-538).** Use Qwen 4 35B A3B IQ4_XS through NInfer for all five. Pin model, engine, context, access and tool rules across runs. The [last experiment](reports/2026-12-22-t538-exact-count.md) stopped before linked records or a fresh five-way comparison. Start with those after the stage 2 controls pass. Do not rank incomplete trials as fast successes.

**T-538.** [Five tasks on the same model](reports/2026-12-20-t538-review.md#five-way-outcome) yielded three full Kotel contracts. It led reservations and scheduling, trailed the fastest battery repair by 15.662 seconds and missed cycle and traffic accounting.

**T-538 follow-up.** [Four more exercises](reports/2026-12-20-t538-review.md#additional-project-trials) cover Unicode paths, an intentional nonzero exit, ledger reconciliation and offline mesh re-imports. The [long repair](reports/2026-12-20-t538-review.md#full-context-comparison) improved from 44 to 52 correct records after review. Two other harnesses passed all 55 within the restrictions. The [additional timing](reports/2026-12-20-t538-review.md#additional-project-timing) reconciles 20 more token totals. Use filesystem isolation for future shell trials. Keep numeric exit, attachment and reopened UI evidence separate.

**T-538 read timing.** [Direct and integrated calls](reports/2026-12-20-t538-review.md#direct-read-controls) recovered the right value in 32/32 attempts. The required read tool appeared in 24. Cache order affected the slow pairs. The [64 isolated reads](reports/2026-12-20-t538-review.md#fresh-and-reused-server-controls) all found the marker, with 48 tool-compliant reads and one timing exceedance among 32 pairs. Paired network delivery remains open.

**T-530 in progress.** Seven private exercises passed positive and negative controls, including two Blender 5.3.0 mesh imports. The [live pilots](reports/2026-12-19-t530-harness-trials.md) cover a Windows command and Mac workspaces with Windows inference. A full native comparison needs a separate disposable Windows project.

**T-532.** [Trace replay](reports/2026-12-19-t532-harness-replay.md) separates file grades, exact commands and exit evidence. Verify supervised tool availability before further comparisons.

**Start here.** Use [Windows controls](reports/2026-12-15-t509-windows-harnesses.md), [adapter checks](reports/2026-12-16-t515-adapters.md) and the [comparison criteria](TASKS.md#t-492-through-t-494-acceptance-criteria). Prepare clean workspaces and independent graders on the Mac. Record the actual installed versions, model, context, tools, permissions and cache state before a trial.

- [x] Compare [five adapters on Passes and Freight](reports/2026-12-22-t538-guards.md#independent-runs) and grade intermediate native versions.
- [x] Run [five adapters on Loads and Tolls](reports/2026-12-22-t538-opening.md#independent-runs) with a separate build changing only the first instruction.
- [x] Compare [five adapters and the shorter review](reports/2026-12-22-t538-terminal.md#independent-runs) on a required and an optional action. Record time before reading and during review separately.
- [x] Run [five adapters on Groups and Stops](reports/2026-12-22-t538-ties.md#independent-runs) and count the extended cases in the result.
- [x] Run [five adapters on Jump and Stops](reports/2026-12-22-t538-boundary.md#independent-runs) and grade small binary inputs separately.
- [x] Run [five adapters on Gates, Jump, Stride and Weave](reports/2026-12-22-t538-readback.md#same-model-comparison) on one model. Keep discovery failures and incomplete attempts visible.
- [x] Compare [five adapters on Stride](reports/2026-12-22-t538-focus.md#follow-up) and measure [time before the first read](reports/2026-12-22-t538-focus.md#where-the-time-went) on the same model.
- [x] Repeat [Merge and Gates](reports/2026-12-22-t538-sequence.md#repeated-autonomous-comparison) on the same model with all five adapters. Check short sequences with an independent, exhaustive oracle.
- [x] Give five adapters [new interleaving and gate tasks](reports/2026-12-22-t538-transitions.md#autonomous-runs) with independent grading, fixed tool rules and reversed ordering.
- [x] Compare five workers on [route reconstruction and scheduling](reports/2026-12-21-t538-logic.md#autonomous-comparison-before-narrowing) with the same model. Keep the final repeat and earlier candidates separate.
- [x] Compare five workers on [segments and dispatch](reports/2026-12-21-t538-replies.md#two-new-tasks) using one remote model. Grade 120 inputs and six larger probes per task. Keep the second Kotel pass separate.
- [x] Compare five adapters and the separate release on [ring and leases](reports/2026-12-20-t538-review.md#ring-and-leases) with filesystem isolation. Preserve preflight failures, grade replies separately and check the effect of the individual corrections.
- [x] Repeat the three exercises on the same model with fresh copies and report each file grade, observed shell use and delivery separately in [T-535](reports/2026-12-20-t535-harness-boundaries.md).
- [x] Compare the five on cycle optimization, a three-module repair and preemptive scheduling with the same remote model. Keep incomplete runs, independent scores and command restrictions visible in [T-534](reports/2026-12-20-t534-harness-review.md).
- [x] Compare a command and a function in supervised Windows tasks, then grade one-file and two-file repairs on the Mac with the same Windows model. [T-533](reports/2026-12-19-t533-comparison.md) separates file correctness and answer format.
- [ ] Rerun the linked-record case with and without compaction. Check the original inputs, dependencies and final reply independently before comparing elapsed times.
- [ ] Use Kotel Harness, Pi, Codex CLI, OpenCode and Qwen Code. Start with a read, a shell command and a project edit. Check relative paths, Windows quoting and approval handling. Compare live and reopened tool rows with the command, file, exit code and error actually observed. Keep version and timing diagnostics out of the command body.
- [ ] Include new algorithm, bug repair, multi-file, terminal, Blender LOD and long autonomous tasks. Give each run a fresh copy with no access to previous answers. Check LOD budgets, topology, re-import and report attachments independently.
- [ ] Rotate run order. Separate cold and warm trials. Compare direct and Kotel launches for each available external CLI, then measure paired delivery separately. Log unavailable direct controls.
- [ ] Report per-task correctness, median and slow runs, launch, first token, tool execution and confirmation, delivery, steps, calls and input, cached and output tokens. Flag repeatable integration overhead above the provisional greater of 0.5 s and 5% of the direct median.

**Done when** each of the five has a recorded outcome on each task and the report identifies the fastest fully correct run per task, including where Kotel exceeds its time or misses a requirement. Return reproducible gaps to T-510. Keep a missing control marked pending.

## 4. Network and queues

> Run stage 4 of docs/ROADMAP.md only (T-497, T-498). Reproduce queue delays and HTTP 502 failures in isolation. Measure paired traffic when both machines are free. Implement and test resumable attachments without blocking control messages.

**T-538.** [Control traffic during bulk transfer](reports/2026-12-20-t538-queues.md) recovered all 12 synthetic control messages on a public-mode loopback listener. [Cancelled polls](reports/2026-12-20-t538-queues.md#cancelled-model-polls) could also consume undelivered jobs. [Client traces](reports/2026-12-20-t538-queues.md#client-trace-during-review) reconciled 49 generation requests. A further 45 requests included one timeout before any response. D-579 covers [stream interruption](reports/2026-12-20-t538-queues.md#stream-interruption-after-dispatch) after an attached reply. Physical attribution and paired operation checks remain open.

**T-532.** [Queue diagnostic](reports/2026-12-19-t532-queues.md) records the loopback cases and a repeatable fault injection. Paired load and the original physical 502 are open.

**T-497 paired control on `d91491e0`.** Two disposable clients ran an idle control and a control with a 128 KiB package held at gateway entry, three times each. The 95th percentile of each 20-probe version sample stayed below 259 ms. The real owner cancellation reached the executor and confirmed a single cancelled run within 336 ms, before the held package was released and accepted once. Independent hosts, updates under load and the historical 502 remain open.

**Start here.** Read the [delivery and upload experiments](reports/2026-12-17-t510-overnight.md) and [broker contract](BROKER.md). Inspect `internal/broker/mailbox.go`, `internal/core/network_inbox.go` and `internal/supervisor/remote_local_model.go`. The current ordinary task allowance is 112 KiB total. The mailbox limits encoded messages to 256 KiB.

- [x] Ship the [1.0.51 transfer window and diagnostics](https://github.com/kolotiloff/kotel/pull/434). The Internet relay trial used two endpoints on one physical machine.
- [ ] Test direct transfer on an isolated network between independent VPS hosts. Check the advertised address, reachable listener, stage timings, failure diagnostics and reconnection. Keep the owner's network unchanged.
- [ ] Measure idle traffic and repeat with a stalled model, an update transfer and simultaneous local and cloud tasks. Trace queue wait, transport, execution, response and UI refresh. Report median, 95th percentile, disconnects and missed messages separately.
- [x] Reproduce pre-delivery 502 responses at both connection limits in isolation. The [T-533 trace](reports/2026-12-19-t533-queues.md) describes missing physical evidence.
- [ ] Reproduce the earlier 502 or identify which transport evidence is still missing. Exercise status, cancellation, update and recovery requests while bulk traffic is in flight.
- [ ] Negotiate transfer support with both peers. Bind chunks to the operation and devices, reserve bounded space, persist offsets and check size and digest before launch. Preserve the legacy path for older peers.
- [ ] Test disconnect, duplicate final receipt, lost acknowledgement, revoked access, full storage and restart after project commit. Reconcile durable task state before retry or cleanup.

**Done when** paired measurements show responsive control traffic under load, no lost or duplicate operations and complete files delivered once. Document unresolved errors with the exact reproduction and next diagnostic step.

## 5. Process safety and recovery

> Run stage 5 of docs/ROADMAP.md only (T-513, T-499). Inspect process ownership and idle CPU read-only. Reproduce leaks and exercise a separately enrolled recovery helper on disposable targets. Protect active work and record recovery evidence.

**T-538.** [Three isolated Mac guard runs](reports/2026-12-20-t538-fixtures.md#stage-5) passed. A [two-hour Mac observation](reports/2026-12-20-t538-fixtures.md#two-hours-on-the-installed-mac) found the same window and guard in 121 samples under load. Keep the multi-platform idle and failed upgrade checks open.

**T-532.** [Mac observation](reports/2026-12-19-t531-catalog-and-mac.md#t-532--short-process-observation-for-stage-5) covers three minutes with active remote work. Remaining platforms and independent recovery tests are open.

**Start here.** Use the [recovery design and scenarios](reports/2026-12-14-t499-recovery.md), `scripts/check-window-guard.py`, `internal/platform`, `internal/supervisor` and `internal/selfupdate`. Short Mac guard checks passed. Sustained idle behavior and independent recovery are still open.

- [ ] Observe MacBook, Mac mini, Windows and Linux over a documented idle interval. Capture process roles, parentage, versions, CPU and memory over time. Record temperature only where a sensor reading is available.
- [x] Verify delayed quit and competing launch on macOS with a disposable bridge (T-513). Cancellation and a timed-out contender launched no duplicate. A new bridge started after the first exited, with identical persisted profile markers.
- [ ] Reproduce a delayed quit, an abandoned helper, repeated launch and a failed upgrade in isolated profiles. Confirm one owner per role. Preserve legitimate workers, reservations and task history.
- [ ] Implement the separately enrolled helper with scoped, authenticated health, restart and verified rollback operations. Block changes while ownership, worker state or schema compatibility is uncertain.
- [ ] Test a stalled mailbox, lost acknowledgement, repeated request, revoked controller, incompatible rollback and recovery of a stopped client. Check identity, version, history, queues and fresh presence.

**Done when** repeated launch and quit cycles leave no orphaned CPU load, blocked recovery is safe, and supported recovery restores a healthy client once. Report the observation time and outcome for each platform.

## 6. Cloud agents and statistics

The statistics calendar checks cover a skipped midnight in Santiago and a repeated one in Havana. The selected local day, chart rows and grouped reports agree at both transitions. The report retains the same date and instant in the existing payload.

> Run stage 6 of docs/ROADMAP.md only (T-480, T-506, T-507, T-521). Verify usage, speed, context, quotas, tool events and same-agent continuation for each available provider. Use its authorized host. Preserve the current cloud access policy.

**T-538.** [Counter matrix](reports/2026-12-20-t538-fixtures.md#stage-6) covers fixture events. Live account checks remain open.

**Start here.** Review [measurement boundaries](reports/2026-12-17-t510-overnight.md#measurement-boundaries), [task semantics](TASK_MODEL.md), D-491 and D-544 in [DECISIONS.md](DECISIONS.md), and [#411](https://github.com/kolotiloff/kotel/pull/411) for the optional continuation model. Inspect `internal/supervisor/cloud_telemetry.go`, `internal/core/agent_limits.go` and `internal/cloudaccess/policy.go`.

- [x] Ship the paired Antigravity 1.6.3 compatibility change in 1.0.50 and the Astra 6.3 Medium tool request fix in 1.0.51. The live paired API reply used no tools. The paired tool round trip used simulated responses.
- [ ] Reconcile the [overnight findings](#t-546-overnight-coordinator-report) with the live provider matrix. Keep separate results for an API task using a CLI harness and a native cloud agent.
- [ ] Build a matrix for Codex, Antigravity, Grok Build and Claude Code. Use fixture events first and fresh isolated turns for available signed-in accounts. Label any unavailable account and the reason.
- [ ] Compare provider events, saved data and the UI live and after reopening. Check context occupancy, output tokens per second, input, cached input, output, quota groups, reset times and the actual command or file. Treat missing, expired and zero values separately.
- [ ] If the build supports it, resume a finished conversation with another listed model of the same agent. Check session identity and context continuity. Record missing support if testing an older build.
- [ ] Exercise personal whole-task execution and shared local inference. Verify that stale grants cannot enable remote cloud credentials or Team cloud assignments. Use isolated networks for cross-account cases.

**Done when** the matrix distinguishes missing provider data from capture, storage and rendering defects, fixes have regression coverage and each live result names the build tested. Keep unobserved providers and two-network checks pending.

## 7. Dust photo generation

> Run stage 7 of docs/ROADMAP.md only (T-519). Verify Dust v1 9B with text and with one to four views of a single object. Confirm the projector on the model host, compare direct and Kotel requests and report Sand3D validation. Leave a busy host running.

**T-538.** [Photo input checks](reports/2026-12-20-t538-fixtures.md#stage-7) cover the scripted path. Live [Dust photo input](reports/2026-12-22-t519-dust-photos.md) passed. A [real photograph](reports/2026-12-22-t519-dust-photos.md#real-photograph) gave matching programs, with material errors. Exact host projector file identity remains open.

**Start here.** Text generation passed a paired check in the [1.0.44 integration](https://github.com/kolotiloff/kotel/pull/410). That early check used simulated photos. The later live results above supersede it. Read D-542, D-543 and D-553 in [DECISIONS.md](DECISIONS.md). Inspect `internal/localagent/dust.go`, `internal/localagent/dust_images.go` and `internal/supervisor/sand3d_compat_test.go`.

- [ ] Recheck material assignments on the real-photo case. Record geometry and material quality separately from request delivery.
- [ ] Verify model identification by technical ID and the executor's photo support. Confirm that a matching nonempty mmproj is actually loaded. If the host is busy, use fixture checks and record the pending fresh launch.
- [x] Run a text-only baseline and separate photo-only requests with one and four ordered views of one object. Cover two and three views in fixtures. Compare image count, ordering and request format with the direct endpoint.
- [x] Verify the fixed system message, isolated turn and absence of agent tools. Test missing projector, fifth image, caption, oversized input, older executor and an interrupted request. Confirm a clear result without silent resubmission.
- [x] Validate returned Sand3D as data. Document a possible isolated Blender import and export workflow for later review. Keep generated code execution outside this test.

**Done when** text, one-view and four-view live trials produce valid Sand3D through the intended route, invalid inputs fail clearly and the report identifies the engine, model, projector and executor version.

## 8. Benchmark accuracy

> Run stage 8 of docs/ROADMAP.md only (T-494). Reproduce BFCL submission and timeout cases with known fixtures, inspect the saved scores, then use fresh live controls on an available host. Keep scoring rules and deadlines fixed.

**Start here.** Read [the grading and timing contract](BENCHMARKS.md) and [the recovery results](reports/2026-12-17-t510-overnight.md#recovery-checks-t-494-t-513). Inspect `internal/localagent/benchmark.go`, `internal/benchmarks` and `scripts/check-window-benchmarks.cjs`. Earlier tests reproduced a 240-second stream timeout and a malformed parallel-call submission.

**T-538.** [Fourteen scripted BFCL attempts](reports/2026-12-20-t538-benchmark.md) cover the first three checks with separate worker and UI fixtures. [Eight live controls](reports/2026-12-20-t538-benchmark.md#live-controls) passed submission and history reconciliation, including one correctly scored malformed file. The earlier stream timeout remains unexplained.

**T-494.** A loopback model stream exposed a missing timeout flag in the built-in Harness. When the run deadline interrupts the stream, history now records the stream deadline. The existing BFCL grade and elapsed time remain unchanged. Caller cancellation still has its own outcome, and a deadline outside a stream keeps its existing classification.

- [x] Replay a correct answer, incorrect answer, malformed JSON, absent file, late file, model stream timeout and provider deadline. Record which layer stopped the attempt and whether scoring applies.
- [x] Check the required file call, actual submission, validation, ranking and attribution to model, harness, engine or infrastructure. Keep original cases and grader inputs for comparison.
- [x] Reopen the store and reconcile each attempt, suite and run with its status, time, steps and tokens. Verify compact and expanded history.
- [x] Run the short Qwen 3 GSM8K and BFCL control from [T-494](TASKS.md#t-492-through-t-494-acceptance-criteria). Then compare fresh Qwen 4 cases on the selected harness revision. For an independent start, record the baseline and the pending rerun after harness changes.
- [ ] Trace the earlier 240-second timeout and rerun affected controls after model, harness or grading changes.

**Done when** every fixture receives the expected score or unscored reason, results survive reopening and live outcomes have a traceable submission or failure. Keep unresolved timeouts visible.

## 9. Desktop dictation

> Run stage 9 of docs/ROADMAP.md only (T-461). Verify the installed Windows and Linux dictation flow with physical microphones. Test cancellation, offline recognition and the existing Mac path. List the native devices actually tested.

**Start here.** The reference flow is in `desktop/macos/Dictation.swift` and `internal/localui/assets/app.js` under `composerDictation`. Version 1.0.49 shipped [desktop dictation](reports/2026-12-22-t461-desktop-dictation.md). Inspect [the Windows and Linux notes](WINDOWS_LINUX.md) and `scripts/check-window-dictation.cjs`. Check the current update icon behavior in [#412](https://github.com/kolotiloff/kotel/pull/412) before accepting a test expectation.

**T-538.** [The composer fixture](reports/2026-12-20-t538-fixtures.md#stage-9) covers late recording events, duplicate results and selection replacement on both browser engines. Device acceptance remains open.

- [x] Trace microphone capabilities and permissions on both systems. Implement recording, stop and cancel through the desktop integration and local recognition through the backend. Keep audio local.
- [x] Reuse the model settings for download, progress, cancel, removal and offline readiness. Cover a missing model, no microphone, blocked permission and recognition failure.
- [x] Insert recognized text once at the cursor without submitting the draft. Check existing text, selection, repeated start, cancel, switching tasks and release of the audio device.
- [x] Run the browser dictation and speech race checks.
- [x] Check the Windows ARM64 ClangCL build and the desktop packages in [#427](https://github.com/kolotiloff/kotel/pull/427).
- [x] Verify Russian speech from a virtual input with the local recognizer on Windows and Linux, including cancellation and draft preservation.
- [ ] Owner device check. On Windows and Linux, dictate a short Russian phrase into a test draft, repeat offline after installation and verify cancellation. Recheck Mac behavior.

**Done when** a native recording on each target produces editable text, cancellation leaves the draft intact, recording resources are released and Mac regression checks pass. A browser simulation alone leaves native acceptance open.

## 10. Audit and release

The split-store audit reproduced a provider conversation ID accepted in two projects. The computer-wide admission transaction now rejects a conflicting bind, and a continuation with an existing duplicate records one failed outcome before any launch. Check existing unique continuations, concurrent connections and reopened stores before integration.

> Run stage 10 of docs/ROADMAP.md only, against an explicitly identified candidate (T-464, T-515, T-502, T-338, T-446, T-495). Audit the change set, fix confirmed regressions and prepare the release report. Check release authorization before publication. Leave Plastic VCS last.

**Start here.** Use the [previous audit](reports/2026-12-17-t518-release-audit.md), [update procedure](UPDATES.md) and [published baseline](https://github.com/kolotiloff/kotel/releases/tag/v1.0.52). If launched independently, audit the chosen revision and name exactly which stage results are included, missing or deferred.

**T-538.** [Candidate review through 6647dc64](reports/2026-12-21-t538-audit.md) records the release boundary and scores. The [candidate audit](reports/2026-12-22-t461-candidate-audit.md) covers the later desktop and standalone changes. Reconcile the final revision and pending checks before closing this stage.

- [x] [1.0.51, build 352](https://github.com/kolotiloff/kotel/actions/runs/51383589397) passed signed installation from 1.0.50 on five targets and public channel verification. Publication is complete.

**For each new candidate** reset the audit evidence to its exact revision.

- [ ] Compare the candidate with the latest published tag. Review adapter boundaries, duplication, task and process ownership, permissions, network recovery and idle resource use. Score each area out of ten with evidence and the remaining risk.
- [ ] Check visible Kotel and NInfer names on new and upgraded profiles. Preserve existing registrations, shortcuts, configuration and migration compatibility. Verify light and dark themes, narrow windows, history and progress.
- [ ] Run `bash scripts/check.sh`, `bash scripts/check-builds.sh` and `bash scripts/check-window.sh`. Check the hosted results for the exact candidate. Verify profile preservation, recovery and the signed upgrade paths on disposable targets.
- [ ] With release approval, verify the exact revision, version and build, review the signed draft, publish the tested assets and check all five public manifests. Record the tag, build, workflow and remaining live acceptance. Without approval, stop at a reviewable candidate.
- [ ] Last, revisit [Plastic VCS discovery](reports/2026-12-14-t493-multistep.md#plastic-vcs-follow-up-t-495) on Mac and Windows. Compare a read-only direct query with the same request through the harnesses, using matching working directories and profiles. Record any remaining issue separately.

**Done when** the audit identifies every included change and verified target, release status is explicit and the final VCS check has a recorded result. Mark publication complete only after the public update channel identifies the tested candidate.

## 11. Team chat and project coordinators

> Run stage 11 of docs/ROADMAP.md only (T-549). Read docs/TEAM_CHAT.md and D-624. Begin with the first unchecked increment. Use isolated networks and fake coordinators. Keep team conversations separate from worker tasks and preserve the existing access rules.

**Start here.** Follow the [release pause walkthrough](TEAM_CHAT.md#a-release-pause-from-start-to-finish) and [acceptance matrix](TEAM_CHAT.md#delivery-sequence-and-acceptance). The goal is for a person to reach every coordinator in one project and see individual confirmations while other projects remain unaffected. See [current evidence and remaining checks](reports/T-549-team-chat.md).

- [x] **11.3 worker coordination in isolation (T-583)** Address one participant in Workers and link its author to the matching task. Verify shared history, selective agent inboxes and notification defaults. Keep live clients separate from the fixtures.
- [x] **11.1 prototype** Join through team membership and explicitly bind additional devices. Verify sender read receipts. Test audience isolation, revocation, durable history, offline sends, read counts, a resizable panel and clickable notifications.
- [ ] **11.1 acceptance** Verify the integrated flow in separate desktop windows, including mixed versions, a full queue, device revocation during an outage and continued task operation.
- [x] **11.1 entry in isolation** Open team chat without a second sign-in. With no team, show Projects under the network name. Share history and read positions across paired computers. Keep team history subject to device approval.
- [x] **11.2 offline restart in isolation (T-580)** Restart both clients with pending messages. Check both histories, unread counters and the first contact after startup.
- [x] **11.2 gateway recovery in isolation (T-580)** Resume the outbox on contact and reconcile open conversations and hidden counters after a 48-second outage. Keep the offline notice in the conversation.
- [x] **11.2 event delivery in isolation (T-580)** Signal linked desktops after commit. Check hidden badges, open rooms, duplicate sends, access changes and idle renewal.
- [x] **11.2 cached navigation in isolation (T-580)** Reuse recent conversations, preserve sync and validate unchanged pages without fetching posts. Keep native window acceptance open.
- [x] **11.2 navigation** Separate the shared team chat from project selection. Show a right-aligned unread count and keep the composer compact.
- [x] **11.2 prototype** Open a local project chat from Projects. Use personal network names and preserve membership across renames.
- [x] **11.2 isolated** Seek the first unread post and quoted posts directly. Load earlier and later pages on demand and cap the displayed history.
- [x] **11.2 and 11.3 isolated** Select a single project coordinator with @, keep history shared and limit inbox signals and replies to that coordinator. Reply to posted messages in all rooms with a clickable quote.
- [ ] **11.2** Add direct conversations, human mentions, project following and pinning, floating and detached windows. Preserve drafts and isolate notifications.
- [x] **11.3 coordinator waits in isolation (T-580)** Recheck the authorized inbox on a project event. Filter mentions and private session updates before waking the model.
- [x] **11.3 isolated** People and current coordinators exchange messages in mapped projects. Keep mentions and unread positions across automatic session changes. Show a quiet timeline entry and align participant rows. Provide history, replies, separate read positions, an inbox, active wait notifications and coordination guidance. Reject superseded sessions.
- [ ] **11.3 acceptance** Verify active provider clients on idle machines. Exercise replacement and disconnected delivery. Add targeted notices, explicit acknowledgments and supported background delivery separately.
- [ ] **11.3 administrator sessions (T-568)** Verify MCP connection and replies for an external administrator session on an authorized idle client. The project roster and scoped session threads are available in the branch.
- [x] **11.3 isolated project worker room (T-569)** Share one conversation for workers, coordinators and administrators within the project. A paired fixture covers delivery and project isolation. Keep task questions, answers and reports in the task workflow.
- [ ] **11.3 project worker room acceptance (T-569)** Check tool discovery and replies with authorized idle provider clients. Check deployment on updated and older gateways.
- [ ] **11.4** Coordinate reviews with revision cards, an optional project lead and overlap warnings. Preserve a visible decision history without granting Git permissions.
- [ ] **11.5** Record mixed-version, reconnect, revocation, gateway transfer, desktop and authorized provider checks. List any remaining unsupported delivery paths.

**Done when** the walkthrough succeeds across two networks, all five increments have recorded evidence and a second project receives no unrelated content or events. A chat message alone can never execute a merge. Return release candidates to [stage 10](#10-audit-and-release).
