# Qwen 3 harness checks · T-477 through T-486

2026-12-13. Both hosts served Qwen 3 4B Q4_K_M with a 40,960-token window. This is a Qwen 3 quantization. Both Qwen 4 variants stayed unloaded. The installed clients remained on 1.0.41. A separate benchmark was running, so wall times include contention.

## Where the work ran

- The paired Windows worker on PC-1 ran Kotel Harness, OpenCode 1.19.6 and Qwen Code 0.29.10 through the installed client. The Mac received the paired task feed. This establishes the baseline.
- The candidate ran on the Mac with either the local model or the loaded PC-1 model via the paired proxy. OpenCode 1.19.6 and Qwen Code 0.30.0 ran on the Mac in both matrices. The direct control launched each CLI with the same executable, request, private home policy, project and access settings as its integrated counterpart, outside the worker run and observer. Each invocation had a fresh session. Model and prompt caches were left intact. The CLIs provide their own system prompts and tools. No sampler override was introduced.
- Verified executor and origin feeds by replaying the measured file-read events through two isolated stores. Both sides received the same per-request snapshots, context and steps. The read-only shared history deliberately excludes tool logs and detailed steps. The Windows candidate had not yet been installed during this baseline. The browser checks on the Mac exercise both feed roles.

## Paired Windows baseline

The owner asked for the first line of a project file. Durations are seconds. The worker interval and end-to-end observation include different costs.

| Installed worker | Worker | Seen from Mac | Input / output | Context, speed and first token |
| --- | ---: | ---: | ---: | --- |
| Kotel Harness | 2.05 | 5.08 | 4,382 / 66 | 2,262 tokens, 129.4 tok/s, 65 ms |
| OpenCode | 4.09 | 7.62 | 16,586 / 67 | Totals only |
| Qwen Code | 4.73 | 9.19 | 15,588 / 82 | Totals only |

All three produced read activity. The first two included the header with extra prose. Qwen Code returned a different line. OpenCode first showed a generic launch at 2.03 s, then a request at 6.09 s and the read at 7.36 s. Qwen Code showed those events at 2.78, 4.30 and 5.57 s. These are observation times from the paired feed, including polling and delivery.

None of the three installed workers returned ten Plastic changeset IDs. The built-in command exited with status 1. The candidate fixes command quoting on Windows and adds a native regression test. A successful process exit alone does not establish that the model answered correctly.

## Candidate comparison

Seconds for two passes before the final OpenCode bootstrap change, separated by a slash. These are single observations with the model already loaded. Each row used the same user request for all five paths. The VCS task was a read-only query for ten recent IDs. The text and file tasks used synthetic values.

| Inference | Request | Kotel Harness | OpenCode direct | OpenCode via Kotel | Qwen Code direct | Qwen Code via Kotel |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Mac | Text | 0.38 / 0.30 | 49.01 / 15.79 | 14.29 / 12.95 | 2.53 / 2.20 | 2.48 / 1.93 |
| Mac | One file | 1.21 / 1.20 | 15.20 / 14.70 | 16.26 / 14.95 | 4.30 / 4.36 | 4.28 / 4.10 |
| Mac | Two files | 1.60 / 1.47 | 18.43 / 17.47 | 59.30 / 17.39 | 6.08 / 6.28 | 6.26 / 6.57 |
| Mac | VCS | 3.95 / 4.57 | 57.49 / 4.58 | 4.01 / 3.53 | 6.53 / 5.80 | 3.41 / 1.27 |
| PC-1 | Text | 1.83 / 0.90 | 3.04 / 3.04 | 3.41 / 2.90 | 2.33 / 2.76 | 2.90 / 1.92 |
| PC-1 | One file | 5.62 / 8.08 | 6.46 / 4.56 | 5.72 / 4.71 | 5.28 / 4.82 | 6.15 / 5.89 |
| PC-1 | Two files | 2.68 / 5.22 | 10.91 / 6.69 | 6.97 / 8.16 | 4.94 / 7.66 | 4.22 / 4.42 |
| PC-1 | VCS | 9.35 / 9.11 | 6.39 / 6.94 | 6.79 / 5.29 | 9.76 / 17.33 | 5.91 / 34.99 |

All 40 file cases returned the expected values. For text, the marker appeared in 15 of 20 results. All five misses were Qwen Code runs. The built-in harness returned all ten IDs in all four VCS runs on the Mac. Neither CLI returned the list in any of the 16 VCS runs. OpenCode's isolated home lacked the VCS configuration. Qwen Code had tool errors, discovery loops or no usable command. The checks did not copy credentials or weaken approvals.

### Request timing and latency

- A short Mac OpenCode request originally used 15,196 input tokens through Kotel and 15,197 directly. Ancestor skill discovery pulled in unrelated entries. Supplying only the project catalog reduced that request to about 7,318 tokens. The measured integrated example went from 54.57 to 16.54 seconds. The built-in and Qwen Code inputs were about 994 and 6,810 tokens respectively. Cache reuse varied.
- Giving Qwen Code the correct absolute path rule reduced one observed read from three requests to two. A multi-file request can call both tools in one turn. Step counts refer to inference requests.
- On the PC-1 inference read used for the last replay, OpenCode reached the endpoint at 1.74 s, requested a read at 4.57 s, confirmed it at 4.59 s and started the next request at 4.60 s. The final response arrived at 5.75 s. The CLI reported 6 ms of tool execution. Qwen Code reached the endpoint at 0.82 s, requested the read at 3.01 s and started the second request at 3.06 s. Its tool events were 17 ms apart. It finished at 4.40 s. First-token times include waiting for the endpoint. The server did not provide a separate queue measurement.
- A Mac outlier took 65.97 s. OpenCode started the request at 2.00 s and the model finished that turn at 29.12 s. The tool confirmation arrived at 65.32 s, although the tool reported only 16 ms. Two other observations showed a similar 36.2 s gap. With a deliberate pre-request delay in an isolated probe, the HTTP handler returned within 6 ms of the final frame while the CLI took another 23 s to confirm the read. An experimental early event-stream comment did not produce a valid step and was discarded. There is no fixed integration surcharge established by the paired samples.

### OpenCode dependency check

OpenCode repeatedly attempted to install its optional plugin into the empty configuration directory. The Mac direct read left 163 MiB in that temporary home. Reusing the installed dependencies in an isolated experiment gave 20.13 s for a read and 21.29 s for two files. An environment-wide npm offline setting gave 18.70 s but also affected project commands, so it was discarded.

The candidate instead writes an npm configuration inside the temporary OpenCode configuration directory only. A test in the same environment reported offline mode inside that directory and normal mode inside the project. The direct read home dropped to 368 KiB. A separate isolated read took 20.56 s. The source of every earlier delay cannot be determined from timings alone.

Two fresh OpenCode passes after scoping the npm setting, in seconds. These 32 additional runs returned all expected markers and file values. The eight VCS attempts still did not return the IDs. None of the earlier long stalls recurred in this set.

| Inference | Request | Direct | Via Kotel |
| --- | --- | ---: | ---: |
| Mac | Text | 17.48 / 18.26 | 16.98 / 18.15 |
| Mac | One file | 19.90 / 19.08 | 21.11 / 18.48 |
| Mac | Two files | 22.71 / 20.82 | 22.82 / 22.55 |
| Mac | VCS | 21.74 / 4.11 | 4.17 / 4.08 |
| PC-1 | Text | 2.82 / 3.86 | 2.86 / 3.88 |
| PC-1 | One file | 4.71 / 7.01 | 5.75 / 6.51 |
| PC-1 | Two files | 6.26 / 5.10 | 5.05 / 8.33 |
| PC-1 | VCS | 6.58 / 10.52 | 4.43 / 9.68 |

### File-read readings in the last browser replay

The table shows the last request of each two-request run. The step tab preserves the first request too. Occupancy is the latest prompt plus generated tokens. Input and output totals accumulate separately.

| Inference | Harness | Occupied / 40,960 | Generation, tok/s | First token, ms |
| --- | --- | ---: | ---: | ---: |
| Mac | Kotel Harness | 1,092 | 53.2 | 302 |
| Mac | OpenCode | 7,458 | 37.4 | 542 |
| Mac | Qwen Code | 6,922 | 30.5 | 615 |
| PC-1 | Kotel Harness | 1,092 | 124.8 | 807 |
| PC-1 | OpenCode | 7,460 | 107.3 | 1,001 |
| PC-1 | Qwen Code | 6,925 | 111.2 | 965 |

## Plastic VCS follow-up

A fresh read-only request supplied the exact command and asked for the ten newest IDs in order. Compare the answer before the appended usage footer with the direct client output at test time. A later change arrived after both successful answers. Each trial used a new session. The Mac candidate ran in the local agent test harness. The paired Windows machine executed tasks through its installed 1.0.41 worker. The last two rows used a Russian prompt without a tool name.

| Execution | Harness | Worker or call (s) | Observed on Mac (s) | Input / output | Outcome |
| --- | --- | ---: | ---: | ---: | --- |
| Mac | Kotel Harness | 7.096 | — | 2,236 / 120 | All ten in order, one command |
| Mac | OpenCode | 3.932 | — | 14,912 / 89 | Client configuration unavailable |
| Mac | Qwen Code | 18.661 | — | 21,447 / 166 | Tool error and lookup, no IDs |
| Windows | Kotel Harness | 3.320 | 7.63 | 6,955 / 224 | All ten in order after a failed command and a second command with different quoting |
| Windows | OpenCode | 4.931 | 6.61 | 15,351 / 91 | Client configuration unavailable |
| Windows | Qwen Code | 8.732 | 10.90 | 25,438 / 473 | Tool error and lookup, no IDs |
| Mac | Qwen Code (RU) | 4.178 | — | 21,475 / 121 | Tool error and lookup, no IDs |
| Windows | Qwen Code (RU) | 44.523 | 46.44 | Unavailable | Eight lookups, ninth step started, exit 1 without a report |

In the first six trials, replaying the recorded events in Chromium and WebKit showed two, two and three measured steps for the Mac candidate in table order. The paired Windows client supplied three measured steps for the built-in harness. Its two external harnesses exposed chat actions and token totals only. Replayed the Windows feeds with both 1.0.41 and candidate assets on macOS. No native Windows window capture or installation was involved.

## Failure and retention boundaries

The historical OpenCode failure recorded exit 1 without a verified disposition. The last model frames, private stderr and missing list cannot be reconstructed from that record. No Qwen 4 reproduction was attempted. An interrupted synthetic stream and a confirmed reply exercise the new distinction. The paired task can show a safe category and the last activity. Read-only shared history gets a generic failure notice.

The retention check uses ten public entries, a short verified report and a repeated full report. It covers reopening and shared transcript construction. Hidden reasoning, content that never reached the feed and records already discarded by the source cannot be recovered. The Windows candidate window and a live retry with the previously failing model remain separate acceptance steps.

## Regression checks

- The full macOS race suite passed with the usual file creation mask. A previous run with a restrictive mask had prevented the permissions fixture from creating its group-readable input. After the last OpenCode and label adjustments, vet and race tests passed for the affected local agent, UI and benchmark packages. All four cross-build targets compiled with their tests.
- All 25 browser scenarios passed per engine across the Chromium and WebKit runs and targeted reruns. The tests include cached archive confirmation, a long VCS command, readiness changes, a ten-entry answer after reopening, inline benchmark details and confirmation for deletion.
- In isolated browser fixtures, unavailable computers, missing models, offline clients, attachment conflicts and submission errors displayed one warning above the input and cleared on recovery. The model load warning cleared on both load and selection changes. Reply and shared-note submission errors stayed above the input.

## Paired update and Qwen 3 checks · T-491

2026-12-14. Fresh test sessions with Qwen 3 4B Q4_K_M only. The model window was 40,960 tokens. Each entry below is one measured attempt. Values are seconds, in harness order. Wall time includes waiting for the remote feed. CLI prompt caches and system load varied.

| Host and test | Kotel Harness | OpenCode | Qwen Code |
| --- | ---: | ---: | ---: |
| Windows 1.0.41, file read, worker | 1.480 | 3.511 | 4.406 |
| Windows 1.0.41, file read, wall | 4.630 | 6.340 | 6.910 |
| Windows 1.0.41, VCS, worker | 3.037 | 3.950 | 5.835 |
| Windows 1.0.41, VCS, wall | 4.830 | 8.140 | 7.890 |
| Mac pilot 491, file read | 2.724 | 17.201 | 16.367 |
| Mac pilot 491, two files | 1.446 | 19.279 | 6.807 |
| Mac pilot 491, VCS | 4.018 | 19.763 | 6.153 |
| Mac build 272, file read | 2.642 | 18.091 | 18.055 |
| Mac build 272, two files | 1.602 | 21.693 | 7.298 |
| Mac build 272, VCS | 4.518 | 23.486 | 130.037 (deadline) |
| Mac harnesses with the Windows model via proxy, build 272, file read | 2.472 | 5.866 | 4.472 |

All Mac file tests returned the requested values, sometimes with extra prose. Only the built-in Mac harness returned the ten VCS identifiers. OpenCode ran with a private home, without the working VCS configuration. Qwen Code exhausted the deadline during tool discovery in the second VCS run. The Windows baseline did not return all ten IDs in this sample. The external clients provided totals on baseline Windows. A two-store replay of all six build 272 read traces preserved context and per-step metrics on both sides. Chromium and WebKit showed the file action, final answer, token speed, first-token timing and two steps. This replay does not verify a native Windows window.

The signed Windows update from 1.0.41 to 1.0.42-preview.272 took 302 seconds from request to confirmation. A new read was accepted but no launch or worker output was reported within the 280-second observation limit. The origin closed the cancelled test without confirming the remote outcome. Do not repeat that task. A separate reproduction with old project databases failed when recording the executor process because the active duration column was missing. Moving all three timing fields into the project upgrade list fixed the reproduction. At that stage the Windows logs had not been inspected. See the later startup diagnosis below.

### Queued Windows update

The request for 274 took 264.184 s from creation to final reply. The Windows peer requested the signed digest for all 22,054,484 bytes, queued the installation and reported success with version 272. Fresh presence still identified 272. The Mac was running 274. A model inventory request subsequently returned HTTP 200 and the expected Qwen 3 in 1.78 s. Both Qwen 4 variants were unloaded and blocked from automatic loading. This checks the paired model path only. The Windows window and the reason for its offline message remain unverified.

Two regression tests reproduced a public lookup for a queued private package and acceptance of a reply with the wrong version. Both passed after the fix. Windows build 275 from `77b53c2` took 17 s to prepare and verify locally. Its archive contains the expected executable. The peer continued to report one active local task with no worker process in its presence. The new package was held back. Do not run another native test or repeat the cancelled one while that state is unresolved.

### Network display on startup

With a restored connection and no answer, timestamp or error, Settings showed the local row as offline while the connection panel said connected. A Chromium fixture reproduced the contradiction. Both fields now show a check in progress until there is a result. A subsequent failed check shows the offline message, and a successful check restores the online indicator. The paired model request from the Mac cannot establish which state the actual Windows window observed.

Private build 276 from `ca659e4` includes the display change. Preparation and isolated signature verification took 11.6 s for Windows x64 and 63.6 s for Mac arm64. Both archives matched their signed manifests. The Mac app passed deep code signature verification. Neither package was deployed at preparation time.

The macOS race suite with the paired fixes passed in 912 s. An earlier run timed out waiting for the last worker output. Two isolated repetitions passed in 30.947 s. After the Settings change, vet, local UI and command race tests (17.713 s and 21.231 s), and four cross-builds passed. The final controls runs covered the pending state, failure, recovery and access to statistics in Chromium (80 s) and WebKit (85 s). The check waits for the recovery notice to clear before clicking Export. Team status and update tracking also passed in both engines.

### Control benchmark on build 272

One attempt per computer and suite. Both used the built-in harness on the Mac with local or paired inference. Total elapsed time 47.275 s. GSM8K spanned 32.357 s, BFCL spanned 24.201 s. The spans overlap. Reopening the report preserved elapsed time, steps and inference metrics.

| Model host | Suite | Worker seconds | Elapsed seconds | Steps | Result |
| --- | --- | ---: | ---: | ---: | --- |
| Windows | GSM8K | 7.366 | 7.367 | 2 | Passed |
| Windows | BFCL | 9.304 | 9.304 | 3 | Invalid answer |
| Mac | GSM8K | 32.356 | 32.357 | 2 | Passed |
| Mac | BFCL | 14.895 | 14.896 | 3 | Invalid answer |

The earlier full run lasted 3 h 8 min 38 s. Qwen 3 solved 157 of 270 graded attempts, with ten further execution errors. The old verifier grouped 35 failures under the missing-file note. The original files cannot be classified further from that note alone.

### Follow-up on builds 276 and 277

The Mac switched from private build 274 to 276 with no change to its reservation file. The earlier 47.275 s report remained readable. Loading Qwen 3 took 2.502 s. Each entry below used a fresh session. Times are seconds.

| Mac execution, build 276 | Kotel | OpenCode | Qwen Code |
| --- | ---: | ---: | ---: |
| One file | 2.626 | 16.907 | 16.329 |
| Two files | 1.455 | 18.663 | 6.842 |
| Plastic VCS | 5.446 | 20.301 | 6.236 |
| One file, paired Windows inference | 2.254 | 4.501 | 4.159 |

All nine reads returned the requested values. Only the built-in harness returned all ten VCS IDs. The external sessions used isolated homes and the existing CLI approval settings. For the local one-file reads the first model requests took 15.178 s and 14.854 s on the external paths. The read tools took 6 ms and 20 ms respectively. The six one-file traces passed two-store replay and rendered two steps, context, speed and first-token time on both sides in Chromium and WebKit. The replay supplied a 40,960-token capacity. The live paired inventory did not supply a capacity. Build 277 preserves one when advertised and keeps missing values unknown.

The 276 window control used the same two samples for four participants. The 277 check ran the committed supervisor executor, runner and verifier against the running Mac Qwen 3 endpoint in an isolated store. Both controls used one attempt per task. The desktop remained on 276. The runs had different concurrency and background compilation load. Their wall times are not a speed comparison.

| Build | Mac harness | Model host | GSM8K seconds / steps | BFCL seconds / steps |
| --- | --- | --- | --- | --- |
| 276 | Kotel | Windows | 11.741 / 3, passed | 11.301 / 3, invalid answer |
| 276 | Kotel | Mac | 24.421 / 2, passed | 32.020 / 3, invalid answer |
| 276 | OpenCode | Mac | 25.879 / 1, missing file | 45.696 / 1, missing file |
| 276 | Qwen Code | Mac | 11.150 / 1, missing file | 10.086 / 1, missing file |
| 277 | Kotel | Mac | 22.719 / 2, passed | 38.616 / 3, invalid answer |
| 277 | OpenCode | Mac | 35.612 / 2, passed | 34.946 / 1, missing file |
| 277 | Qwen Code | Mac | 27.871 / 2, passed | 18.712 / 1, missing file |

Build 276 took 149.259 s overall with overlapping GSM8K and BFCL spans of 61.451 s and 99.104 s. The isolated 277 run took 178.493 s with spans of 86.203 s and 92.275 s. Both external harnesses submitted GSM8K after the change. BFCL still produced no file on these two paths. No fallback graded a chat reply.

Of the ten execution errors in the earlier full run, five were paired connection breaks (three EOF and two resets), three were step limits, one exceeded the context and one had no detailed cause. New proxy failures omit endpoint addresses. The message formatter also recognizes historical connection and context errors.

Private packages for 277 from `342bbe0` were prepared and verified in 17 s for Windows x64 and 57 s for Mac arm64. The Mac passed deep signature verification. Neither package was sent to Windows during the incident.

A separate BFCL-only prompt experiment added a final file reminder. OpenCode took 76.021 s and Qwen Code took 16.613 s. Both returned text in one step without creating the file. The suite spanned 92.634 s and the run took 92.648 s. The extra reminder was discarded.

### Startup with two inherited launches

The Windows presence reported a local model task and later a coordinator diagnostic with no visible worker runs. Shared history returned busy for both projects (3.59 s and 1.47 s). The project counts in the coordinator view can differ from machine-wide counts. An origin can close an unconfirmed cancellation while the executor still reports work.

A two-store reproduction with the timing columns absent failed to record both process observations. Recording the unsuccessful launch then failed on the missing start column. Cancellation left two launching rows. Startup without the upgrade failed on the same column. Reopening the project with the fixed upgrade and revoking inherited access marked both attempts interrupted with zero live work and no new launch intent. The reproduction took 0.18 s. The regression tests for first launch and inherited launch recovery both passed under the race detector (5.96 s and 4.69 s).

The operator on the Windows computer subsequently confirmed both SQL errors in the local log. Neither executor nor its children remained. Both launches were still counted as running. The local cache held the signed 274 archive, verified against the checksum, manifest, signature and executable version. The operator backed up the old program and three databases and checked the backups with SQLite. Access review on the Windows session blocked launching the replacement executable. The client remained on 272. The cached archive and a closed origin task do not establish a successful recovery.

The macOS race suite passed (core 931.031 s and supervisor 728.314 s). The additional inherited-launch test and the refactored first-launch fixture passed in a separate race run with vet. The cross-build checks passed. Browser checks for the benchmark pane, diagnostics and replay passed in Chromium and WebKit.

### Windows recovery and native acceptance

The Windows session subsequently switched the background client to 274, verified the project columns, confirmed both attempts were interrupted and resumed work. The window version was not established. The Mac independently saw fresh 274 presence, zero running workers and successful paired project history replies (7.328 s and 2.048 s). The unconfirmed origin cancellations stayed closed. No old assignment was resubmitted. The paired load of Qwen 3 returned in 5.864 s and the model was ready after 6.872 s.

All six new requests ran on Windows, with the Mac as origin. Times are seconds. The worker clock excludes dispatch and result delivery.

| Request | Windows harness | Elapsed | Worker | Steps | Result |
| --- | --- | ---: | ---: | ---: | --- |
| Arithmetic | Kotel | 3.41 | 0.444 | 1 | Correct number with prose |
| Arithmetic | OpenCode | 7.47 | 3.479 | 1 | Correct number with prose |
| Arithmetic | Qwen Code | 6.35 | 3.434 | 1 | Correct number with prose |
| Plastic VCS | Kotel | 6.61 | 3.045 | 3 | Ten IDs after one command error |
| Plastic VCS | OpenCode | 8.39 | 4.066 | 2 | VCS configuration unavailable in the private home |
| Plastic VCS | Qwen Code | 15.63 | 11.912 | 5 | Tool unavailable |

The Windows local-agent weekly report rose from 53 to 59 tasks and from 2,238,458 to 2,327,185 tokens. The delta of 88,727 equals the sum of all six inputs and outputs. The Mac filter returned seven tasks and 200,227 tokens for the same project and week. The first Mac read took 0.018 s. Paired reads took 2.999 s and 1.334 s with one reporting peer and no gaps. Chromium and WebKit replayed the six delivered feeds on the Mac. Step counts matched the observed calls on all six. This did not validate the Windows window.

### Shared-list compatibility

The older broker rejected shared task lists with active timing. A regression case initially posted five times and failed with 400 while losing unrelated fields. The new fallback posted twice and kept chat, edit, model and launch details. A separate strict decoder using the task definition from the 1.0.41 tag also accepted the fallback. Fresh Windows presence and project history succeeded even while the shared list was over 98 minutes stale. These are separate checks.

### Signed build 278

The Mac prepared signed Windows x64 and Mac arm64 packages from `dac277f` in 18 s and 102 s. The Mac passed deep signature verification, started 278 in about 3 s and preserved reservations and the earlier 149.259 s control report. Both clients were idle locally at dispatch. The Windows receiver requested 22,056,532 bytes and confirmed 278 after 275.865 s. Fresh presence also reported 278. The old server remained on 1.0.41. Its Windows task list age fell from 6,169 s to 11 s. Successive snapshots refreshed within seconds. No server replacement was required.

Loading Qwen 3 took 3.108 s locally and 6.278 s remotely through confirmation. A separate GSM8K sample was used as an ordinary text request on Windows, without file submission or access to tools. The expected value was 12. Each response had one step and included extra text. These requests were not scored as benchmark trials.

| Harness | Elapsed seconds | Worker seconds | Returned value |
| --- | ---: | ---: | ---: |
| Kotel | 2.12 | 0.722 | 30 |
| OpenCode | 8.24 | 3.632 | 18 |
| Qwen Code | 6.22 | 4.653 | 12 |

The same seven-day filter then reported 62 tasks and 2,344,477 tokens in 1.605 s. Both deltas matched the three new runs exactly (3 tasks, 17,292 tokens). The Windows desktop window itself was not inspected.

The signed Mac controller ran one GSM8K and one BFCL item for each configuration. The last row uses a Mac harness with Windows inference over the paired connection. The nine native Windows requests above used the Windows harnesses. Times below are elapsed seconds including verification. Each cell lists elapsed time, observed steps and outcome.

| Harness and inference | GSM8K | BFCL |
| --- | --- | --- |
| Kotel, Mac | 23.281 / 3 / passed | 21.721 / 3 / invalid answer |
| OpenCode, Mac | 34.399 / 2 / passed | 42.876 / 1 / missing file |
| Qwen Code, Mac | 45.859 / 1 / missing file | 9.660 / 1 / missing file |
| Kotel, paired Windows | 13.285 / 2 / passed | 240.001 / 2 / time limit |

Three of eight trials passed. The GSM8K span was 103.540 s and BFCL took 240.001 s. The suites overlapped, with 253.289 s elapsed overall. Reading back the report confirmed the total and all eight durations. No timed-out request was repeated. The older broker still omitted context capacity on the paired route.

Weekly usage remained unchanged after the benchmark. Reads took 0.013 s on the Mac and 1.013 s for Windows, with no gaps. Across nine native Windows tasks the increase was exactly 106,019 tokens. The Mac logged connection resets in three short bursts during the control. The next shared list check showed a snapshot age of 10 s. The cause of the BFCL timeout was not established. The Mac log showed no new HTTP 400 sync failures after the switch. This checks client recovery and snapshot freshness, not the absence of initial rejections at the broker.

The shared-task broker tests passed in 1.911 s. The separate 1.0.41 decoder test took 0.383 s. The full macOS check passed in about 964 s, including race tests for core (953.585 s), supervisor (714.464 s) and broker (34.744 s). All four cross-build targets compiled.

See the [follow-up harness and benchmark checks](reports/2026-12-14-t492-harnesses.md) for T-492 through T-494.

See the [external harness follow-up](reports/2026-12-14-t492-external.md) for individual file exercise timings, paired gateway phases and reopened history checks.

See [Windows build 279 and paired controls](reports/2026-12-14-t492-windows.md) for native task durations, the weekly usage delta and both six-trial benchmark runs.

See [native Windows 280 and 281](reports/2026-12-14-t492-native.md) for direct and integrated CLI timings, deadline replay and fresh BFCL and GSM8K controls.

See [delivery during slow broker requests](reports/2026-12-14-t492-delivery.md) for the 281 / 282 receiver comparison, scripted provider timings and installed CLI startup checks.
