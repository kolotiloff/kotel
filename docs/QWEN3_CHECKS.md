# Qwen 3 harness checks · T-477 through T-486

2026-12-13. Both hosts served Qwen 3 4B Q4_K_M with a 40,960-token window. This is a Qwen 3 quantization. Both Qwen 4 variants stayed unloaded. The installed clients remained on 1.0.41. A separate benchmark was running, so wall times include contention.

## Where the work ran

- The paired Windows worker on PC-1 ran Kotel Harness, OpenCode 1.19.6 and Qwen Code 0.29.10 through the installed client. The Mac received the paired task feed. This establishes the baseline.
- The candidate ran on the Mac with either the local model or the loaded PC-1 model via the paired proxy. OpenCode 1.19.6 and Qwen Code 0.30.0 ran on the Mac in both matrices. The direct control launched each CLI with the same executable, request, private home policy, project and access settings as its integrated counterpart, outside the worker run and observer. Each invocation had a fresh session. Model and prompt caches were left intact. The CLIs provide their own system prompts and tools. No sampler override was introduced.
- Verified executor and origin feeds by replaying the measured file-read events through two isolated stores. Both sides received the same per-request snapshots, context and steps. The read-only shared history deliberately excludes tool logs and detailed steps. The Windows candidate has not been installed. The browser checks on the Mac exercise both feed roles.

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
