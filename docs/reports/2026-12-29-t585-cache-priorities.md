# T-585 · Remaining repeated model input after compact task launches

Measured revision `b943d4e6` on the existing two-peer loopback setup. The largest saving per occurrence came from showing a short command result on its first delivery and retaining the complete log for indexed reading. In a cycle where six tasks each ask a question and are then continued, repeated coordinator guidance cost more fresh input in aggregate than one such log.

## Priority by fresh input per occurrence

| Priority | Candidate and measured unit | Fresh tokens saved | Cached tokens saved |
|---|---|---:|---:|
| 1 | Long command output, one 96-line result carried through a seven-request task | 1,339 | 6,695 |
| 2 | Partially overlapping file reads, one 24-line overlap, result used on the last request | 614–657 | 0 |
| 3 | Coordinator waiting guidance after a previous full instruction, one answer or continuation | 178 | Varies with later requests |
| 4 | Seven repeated clauses in the built-in worker instructions, one new three-request worker session | 156 | 312 |

The order uses fresh input per measured occurrence. Frequency can change the order for a project. Twelve eligible coordinator actions saved 2,136 fresh tokens and 5,340 cached tokens in two six-action replays. Six new worker sessions saved 936 fresh and 1,872 cached. The rows use different workloads and should not be added as a forecast. A cost estimate for a particular model needs its cache-read rate and observed event frequency.

## Whole-scenario cache counters

Each cell gives **fresh / cached**, including role and tool formatting. The alternatives were evaluated in isolated fixtures or by changing only the candidate material in captured requests. They are proposed changes.

| Scenario | Current | Candidate |
|---|---:|---:|
| Command, seven requests | 4,912 / 26,333 | 3,573 / 19,638 |
| Command, preview plus an eighth request to retrieve two middle lines | 4,912 / 26,333 | 3,755 / 23,691 |
| Command, preview substituted only after the full result was already shown | 4,912 / 26,333 | 5,012 / 19,538 |
| File reads, overlap unchanged | 6,016 / 12,055 | 5,359 / 12,055 |
| File reads, one line inside overlap changed | 5,996 / 12,055 | 5,382 / 12,055 |
| Coordinator, six answers after full guidance | 3,682 / 11,559 | 2,614 / 8,889 |
| Coordinator, six continuations after full guidance | 3,404 / 10,389 | 2,336 / 7,719 |
| Worker instructions, one worker | 3,116 / 6,051 | 2,960 / 5,739 |
| Worker instructions, six workers | 18,692 / 36,298 | 17,756 / 34,426 |

### Long command output

One execution returned 4,128 bytes, 96 lines or 1,440 reference tokens. The result appeared in six successive requests. Showing the first and last two lines with the line count and a stable range reference cost 101 tokens. With that representation from first delivery, the engine processed 27% less fresh input across the task. Replacing the result only on subsequent requests saved 6,695 total tokens but forced the engine to process 100 **more** fresh tokens than the original.

In a separate paired control the project side saved the exact stdout, the worker opened omitted lines 48–49, acknowledged its pending note and returned the expected report. The execution marker confirmed one command execution. With the extra retrieval turn the local replay still saved 1,157 fresh tokens. The test supplied the output file. For implementation, give each retained result a task-scoped immutable reference, preserve exit status and diagnostics, and support reading any requested range without re-execution. Verify project isolation, storage limits and expiry, complete note/report delivery and failure output. The measurement did not establish a good default cutoff for all commands.

### Overlapping file reads

One worker read lines 1–48 of a 96-line file, repeated that exact range, then read 25–72. The exact repeat already produced the short unchanged response. The shifted range sent all 48 lines, including 24 already visible to the worker. A second paired run changed line 33 before the shifted read. Both runs delivered the marker on line 68 in the task report. The changed line was present in the new result.

For the comparison, a reference replaced each contiguous group of identical lines. Combining the earlier visible read with the candidate reply reconstructed all 48 current lines exactly. The unchanged and changed variants saved 657 and 614 fresh tokens respectively. A future implementation must check current content and visible prior evidence for the same file and task. When that evidence is absent after compaction, return the requested lines in full.

### Coordinator confirmations

The current external coordinator received six blocking questions, answered all six, collected all six reports, continued the same tasks and collected six further reports. The next wait at the returned cursor was empty. All twelve acknowledgments carried the 1,220-byte waiting guide. After an initial full instruction, a projected short reminder with the concrete watch command and current cursor reduced an answer from 348 to 170 reference tokens and a continuation from 352 to 174. All other response fields were preserved. If the first of each group must carry the full guide, the five subsequent confirmations contain 890 fewer reference tokens per six-action group. Preserve the full guide on first use and mode change and keep the last delivered cursor, including while reports arrive during dispatch.

### Worker instructions and lower-priority reads

Seven clauses in the worker's 887-token system instruction overlapped its existing tool descriptions. The test variant kept 731 tokens and all 13 tool definitions. Both variants delivered one unique report per worker and made zero worker model calls during the idle observation. Only 156 of the 468 input tokens saved per three-request session were fresh. Scripted tool choices establish delivery and input shape. Testing autonomous tool selection requires an authorized agent session.

The external coordinator tool catalog used 7,025 reference tokens at discovery. Only 134 tokens of literal matches of eight or more consecutive words with startup guidance were identified by this scan. The full catalog is not a savings estimate. An explicit task-history read returned an earlier report as requested. The watch with its advanced cursor did not replay it. Idle watches, deliberate history retrieval and first-time delivery of notes or images are outside the savings totals.

## Interpretation and boundaries

Real Kotel components routed tasks, notes, questions and reports between two isolated stores. A scripted worker or coordinator selected the actions. For worker requests the local engine replayed captured model-facing messages and tools. For the coordinator it replayed matched conversations built from actual MCP replies. The engine used the same SmolLM2-135M-Instruct tokenizer, tool-aware template and llama.cpp build b13146 as the [activity comparison](2026-12-29-t585-worker-activity.md). Each sequence began cold and retained its own cache slot. The engine generated a single token per request to read its counters. The values measure model input for these sequences. A different template, cache lifetime, full-log reread or extra reasoning turn can change the result. Hosted cost and autonomous quality remain unmeasured. All acceptance traffic stayed on loopback.
