# T-585 · Whole-task token usage across all four changes

The comparison runs one workflow on the same pair of loopback Kotel supervisors at `74dbfaf2` (before the four changes) and `7e636c75` (after all four). The smaller startup prompt, command-output preview, overlap-aware file reads and shorter coordinator follow-up instructions are all active in the second build.

## Input and output for the full assignment

| Workers | Fresh input before → after | Cached input before → after | All input before → after | Reference output before → after |
|---|---:|---:|---:|---:|
| 1 | 24,631 → 22,324 | 151,048 → 146,599 | 175,679 → 168,923 | 939 → 1,020 |
| 6 | 70,657 → 56,833 | 588,098 → 552,770 | 658,755 → 609,603 | 4,411 → 4,894 |

| Workload | Fresh input saved | Cache reads saved | Fresh reduction | All input reduction |
|---|---:|---:|---:|---:|
| 1 worker, worker side | 2,018 | 3,864 | 25.3% | 16.0% |
| 1 worker, coordinator | 289 | 585 | 1.7% | 0.6% |
| 1 worker, combined | 2,307 | 4,449 | 9.4% | 3.9% |
| 6 workers, worker side | 12,114 | 23,211 | 25.3% | 16.0% |
| 6 workers, coordinator | 1,710 | 12,117 | 7.5% | 3.1% |
| 6 workers, combined | 13,824 | 35,328 | 19.6% | 7.5% |

A second replay also kept the scripted assistant replies in each session’s cache. Fresh input fell from 23,753 to 21,364 tokens with one worker (10.1%) and from 66,537 to 52,224 with six (21.5%). Both replays consumed the complete input of all 157 requests. Each additional read of an omitted command line adds a small output cost, included above.

## Workload and completion

One coordinator dispatched either one job or six concurrent copies. Each job had its own diagnostic code and lookup key. Its built-in worker ran a command once, found the diagnostic on line 48 of a 96-line result, then read rows 1–48 and 25–72 of a project file. It asked which batch label to use, resumed in the same session with the coordinator’s answer, and sent its report. The coordinator continued that task, received a second report with the same evidence, and issued a final group confirmation.

On the older build the diagnostic was in the full command output. The new build required one extra model request per worker to read line 48 from the saved output. Reconstructing the second file range from the earlier evidence produced identical file content. Both builds executed exactly one diagnostic per job and delivered every question and report exactly once to the originating coordinator. All jobs finished.

| Workers | Worker requests before → after | Coordinator requests on each build | Questions / reports on each build |
|---|---:|---:|---:|
| 1 | 6 → 7 | 9 | 1 / 2 |
| 6 | 36 → 42 | 24 | 6 / 12 |

## Measurement

The worker inputs are the captured model-facing HTTP requests. The coordinator sequence uses the actual MCP initialization instructions, 38 discovered tools, call arguments and replies from a single client in active-wait mode. Each worker received its 13 tools on every request. Scripted decisions follow the same assignment through the final coordinator response on each build. Incidental paths, timestamps and opaque identifiers were matched across builds, preserving which task, question or output each reference addressed.

The local meter used the same SmolLM2-135M-Instruct weights, tokenizer, tool-aware template and llama.cpp build b13146 for both versions. Each conversation started with a cold cache and retained its own slot across turns, including worker resumptions. The local meter’s context setting was extended to fit the complete coordinator catalog and history. Input includes previous messages and tool results every time the application sent them. The output column counts the serialized decisions and final reply using the same tokenizer. Meter probes generate one token to expose cache counters. Those probe tokens are excluded.

This is a measurement of one controlled workflow with a warm per-session cache and a single coordinator. Actual usage depends on the work, model, number of turns, cache retention and how reports are grouped. An authenticated hosted Codex run remains deferred.
