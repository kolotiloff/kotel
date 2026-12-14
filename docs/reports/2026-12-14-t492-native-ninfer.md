# T-492 · Qwen 4 on native Windows with NInfer

2026-12-14. The Mac private window and supervisor moved from 282 to signed 284. The Mac reservation file digest was unchanged at handover. The ten saved trials in the two previous controls retained all grades and times. The regular Mac distribution copy stayed separate. PC-1 received signed private 283 for D-453 via the paired update route. OpenCode 1.19.6 and Qwen Code 0.29.10 both ran on PC-1 with the local Qwen 4 NInfer runtime and 65,536-token context. Both llama.cpp models on the worker stayed unloaded. No public release.

## Local reads on PC-1

Each of four owner tasks started eight fresh CLI sessions in a synthetic project. The file marker changed for each pair. Direct uses the CLI against the local engine. Kotel uses the same CLI, prompt and permissions via the worker journal and monitor. Both paths include fresh runtime ID discovery. The direct CLI does not report a first-token time here. Kotel Harness itself has no separate CLI to launch. The [paired inference change](2026-12-14-t492-ninfer-startup.md) applies when the CLI and the model are on different computers.

All 32 trials read the file and returned the right marker in two model calls. Durations are milliseconds unless stated otherwise. Compare warm medians over rounds 2–4 for each of two prompts, six samples per route per CLI. The first pair in each series remains in the raw tables. Times exclude delivery of the outer task.

| CLI | Direct | Kotel | Difference | Output direct | Output Kotel | Kotel start | Kotel TTFT | Read direct | Read Kotel |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| opencode | 2187.5 | 2390.5 | 203.0 | 98.0 | 279.5 | 1427.0 | 118.0 | 5.5 | 6.0 |
| qwen-code | 2633.0 | 2629.5 | -3.5 | 123.0 | 118.0 | 1947.0 | 311.0 | 43.0 | 43.0 |

Both differences are inside the provisional 500 ms budget. OpenCode produced substantially more output tokens on the integrated path. The total difference includes generation variability. The 3.5 ms Qwen Code gap is too small to support a speed advantage. Kotel start is monitor startup to first model request. Read is the tool time reported by the CLI.

### OpenCode

| Prompt | Round | Route | Total | Start | TTFT | Read | Input | Output | Cached |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| read | 1 | direct | 3221 | — | — | 5 | 15481 | 106 | 7737 |
| read | 1 | kotel | 2261 | 1423 | 107 | 6 | 15496 | 181 | 15293 |
| read | 2 | kotel | 2175 | 1404 | 107 | 5 | 15496 | 192 | 15293 |
| read | 2 | direct | 1995 | — | — | 6 | 15474 | 98 | 15271 |
| read | 3 | direct | 2208 | — | — | 6 | 15493 | 98 | 15290 |
| read | 3 | kotel | 2413 | 1401 | 107 | 10 | 15599 | 268 | 15396 |
| read | 4 | kotel | 2382 | 1403 | 108 | 6 | 15645 | 298 | 15442 |
| read | 4 | direct | 2155 | — | — | 5 | 15503 | 32 | 15300 |
| absolute | 1 | direct | 3171 | — | — | 6 | 15706 | 32 | 13230 |
| absolute | 1 | kotel | 2280 | 1484 | 119 | 6 | 15628 | 209 | 15365 |
| absolute | 2 | kotel | 2378 | 1450 | 132 | 5 | 15756 | 291 | 15493 |
| absolute | 2 | direct | 2167 | — | — | 27 | 15606 | 111 | 15343 |
| absolute | 3 | direct | 2330 | — | — | 5 | 15650 | 32 | 15387 |
| absolute | 3 | kotel | 2399 | 1498 | 130 | 6 | 15659 | 235 | 15396 |
| absolute | 4 | kotel | 3239 | 1546 | 128 | 6 | 15900 | 483 | 15637 |
| absolute | 4 | direct | 2281 | — | — | 5 | 15624 | 106 | 15361 |

### Qwen Code

| Prompt | Round | Route | Total | Start | TTFT | Read | Input | Output | Cached |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| read | 1 | direct | 3681 | — | — | 43 | 14632 | 113 | 7353 |
| read | 1 | kotel | 2758 | 1953 | 328 | 44 | 14666 | 144 | 14043 |
| read | 2 | kotel | 2752 | 1955 | 176 | 44 | 14682 | 163 | 14571 |
| read | 2 | direct | 2662 | — | — | 43 | 14642 | 129 | 14531 |
| read | 3 | direct | 2658 | — | — | 43 | 14649 | 136 | 14538 |
| read | 3 | kotel | 2613 | 1945 | 183 | 43 | 14657 | 132 | 14546 |
| read | 4 | kotel | 2538 | 1944 | 364 | 43 | 14632 | 113 | 14521 |
| read | 4 | direct | 2567 | — | — | 43 | 14632 | 110 | 14521 |
| absolute | 1 | direct | 3069 | — | — | 43 | 14752 | 119 | 12248 |
| absolute | 1 | kotel | 2806 | 1958 | 422 | 45 | 14758 | 119 | 14075 |
| absolute | 2 | kotel | 2577 | 1952 | 392 | 44 | 14752 | 113 | 14581 |
| absolute | 2 | direct | 2608 | — | — | 46 | 14758 | 120 | 14587 |
| absolute | 3 | direct | 2596 | — | — | 43 | 14752 | 121 | 14581 |
| absolute | 3 | kotel | 2654 | 1947 | 258 | 43 | 14758 | 123 | 14587 |
| absolute | 4 | kotel | 2646 | 1947 | 466 | 43 | 14752 | 107 | 14581 |
| absolute | 4 | direct | 2724 | — | — | 43 | 14758 | 125 | 14592 |

Read uses the relative filename. Absolute supplies the full path to the synthetic file. The outer task exposes one grouped command. Its report records inner phases. The ordinary tasks below provide the per-step UI check.

| Group | Eight reads | Worker | Mac observed | Input | Output |
| --- | --- | --- | --- | --- | --- |
| OpenCode-absolute | 20249 | 20390 | 23875 | 125529 | 1499 |
| OpenCode-read | 18815 | 19006 | 21810 | 124187 | 1273 |
| QwenCode-absolute | 21684 | 21840 | 23354 | 118040 | 947 |
| QwenCode-read | 22234 | 22376 | 23602 | 117192 | 1040 |

The PC-1 weekly usage increase matched the four grouped reports at 484,948 input and 4,759 output tokens. The Mac totals stayed fixed. An incomplete snapshot during reconnection was excluded.

## Ordinary Windows sessions on untagged 284

PC-1 confirmed the paired installation of 284 from a4ac2a7 after the native comparison. Its background client was online, able to accept tasks and serving the same NInfer model. The Windows foreground window was not directly inspected. Both untagged Windows and Mac builds came from the same commit. No acceptance command remained in the final Windows binary.

| Harness | Exercise | Value | Exact | Worker | Mac observed | Start | Model request | TTFT |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Kotel | cherries | 20 | True | 660 | 3934 | — | — | 391 |
| Kotel | gsm | 12 | True | 1441 | 3878 | — | — | 643 |
| OpenCode | cherries | 20 | True | 2985 | 4266 | 1355 | 659 | 434 |
| OpenCode | gsm | 12 | True | 3471 | 6695 | 1365 | 1515 | 1234 |
| QwenCode | cherries | 20 | False | 2746 | 5867 | 1950 | 591 | 463 |
| QwenCode | gsm | 12 | False | 3832 | 5792 | 1982 | 1642 | 1437 |

Each exercise was issued as a new no-tool owner task from the Mac. The GSM8K trousers and cherries questions asked for a number only. All six final values were correct. Qwen Code wrapped both in Markdown and included a calculation for the first. Four replies complied exactly. The Mac clock includes delivery and polling. The Windows worker clock includes the local CLI or built-in harness.

Archived feeds matched on reopening. The PC-1 weekly totals rose by six tasks, 34,675 input and 367 output tokens. The Mac totals remained unchanged. Each feed had a single model reply step. Chromium and WebKit replayed the saved events with the current window assets and confirmed the step count, reply label, token speed, context and TTFT. External runs also showed launch and model duration. These are UI replays on the Mac.

## Separate paired benchmark control

The Mac ran an isolated supervisor benchmark with PC-1 serving Qwen 4 through NInfer. This exercises the paired path separately from the native Windows measurements. All six attempts passed. The copied store reopened with the same status, timings, steps and grader notes.

| Harness | Suite | Elapsed | Steps | TTFT |
| --- | --- | --- | --- | --- |
| kotel | gsm8k | 5642 | 1 | 3839 |
| kotel | bfcl | 2714 | 1 | 1349 |
| opencode | gsm8k | 3886 | 2 | 1228 |
| opencode | bfcl | 3508 | 2 | 1138 |
| qwen-code | gsm8k | 4010 | 2 | 1772 |
| qwen-code | bfcl | 3959 | 2 | 1580 |

GSM8K took 13,539 ms. BFCL took 10,182 ms. Overall elapsed time was 23,743 ms including transitions.

## Contact during delivery

The server was reported reachable in all 100 samples taken about three seconds apart over five minutes. In 19 consecutive samples the task store reported network loss. During the second transfer a local sample showed broker contact with PC-1 four seconds earlier and a 13 s old presence. The stored presence for task status was already 102 s old. At the largest sampled discrepancy the broker contact was 16 s old and stored presence age was 145 s. The network status returned to normal as the queued package parts drained. The journal also recorded individual connection resets. These observations establish a stale task view during delivery. Other outages may have separate causes.

The supervisor snapshots the roster every fifth network round. The same loop drains outgoing messages and performs inbox and shared-task work. The task store uses a 45 s freshness limit. Keep presence updates timely even under load, preserve order for dependent control messages and treat recovery of a stopped client separately. See T-497 through T-499.

## Verification times

| Check | Wall seconds | Exit |
| --- | --- | --- |
| tagged | 0.394 | 1 |
| tagged2 | 9.826 | 0 |
| vet | 1.433 | 0 |
| win283 | 49.281 | 0 |
| win284 | 49.051 | 0 |
| mac284 | 121.762 | 0 |
| switch | 4.539 | 0 |
| transfer283 | 311.733 | 0 |
| OpenCode-read | 26.103 | 0 |
| QwenCode-read | 27.987 | 0 |
| QwenCode-absolute | 27.796 | 0 |
| OpenCode-absolute | 28.18 | 0 |
| pairs | 114.504 | 0 |
| messenger-race | 24.922 | 0 |
| transfer284 | 308.163 | 0 |
| regular | 78.322 | 0 |
| ui-chromium | 9.315 | 1 |
| paired-bench | 27.399 | 0 |
| ui-webkit | 10.167 | 1 |
| paired-reopen | 3.529 | 0 |
| text-chromium | 2.833 | 0 |
| text-webkit | 3.685 | 0 |
| full | 1403.811 | 1 |
| background-repeat | 11.086 | 0 |
| 282 unload | 5.725 | 0 |
| 283 load | 18.056 | 0 |
| 283 unload | 8.403 | 0 |
| 284 load | 21.625 | 0 |
| 284 Kotel-gsm | 8.755 | 0 |
| 284 OpenCode-gsm | 11.42 | 0 |
| 284 QwenCode-gsm | 10.228 | 0 |
| 284 QwenCode-cherries | 10.482 | 0 |
| 284 OpenCode-cherries | 8.559 | 0 |
| 284 Kotel-cherries | 8.244 | 0 |

Wrappers include setup. Some checks overlap or include the listed individual checks. The first tagged compilation caught a missing variable in the acceptance report. Tagged race and vet passed after correction. The first UI fixture waited for a tool label on a text-only reply. The corrected fixture checks the steps panel and verifies that no tool is displayed. No product UI changes.

The complete scripts/check.sh run overlapped private builds. TestBackgroundStartReconnectAndExplicitAuthorization timed out on the test control socket. All other packages passed. The entire cmd/messenger race package passed on its own and the specific test passed two more times in 4.20 and 3.26 seconds with its original deadline.
