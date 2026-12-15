# T-509 — Windows command access, verification and network timing

2026-12-15. Private acceptance only. No public release. The paired worker confirmed versions on PC-1. The Windows foreground window was not inspected. MacBook ran a signed preview. No agent login, approval policy, permanent model setting or Team membership on the working network was changed.

## Native runs on PC-1

Qwen4-35B-A3B through NInfer, context 262,144. Each trial started a new session in a disposable Windows project. The task was to repair two JavaScript functions for a dependency scheduler. The first two checks were public and six were held out. The grader ran separately and checked the integrity of the input files. No changes to the input fixtures were detected. All numbers below come from preview 313. The [previous comparison](2026-12-15-t508-paired-harnesses.md) used a different task.

| Runner | Checks | Run s | Owner observed s | Steps | Input | Cached input | Output | Peak context |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Kotel | 8/8 | 24.303 | 28.336 | 8 | 23,779 | 19,537 | 6,804 | 5,615 |
| Pi 1.10.0 | 8/8 | 18.632 | 20.442 | 9 | 51,641 | 48,065 | 5,180 | 8,748 |
| Qwen Code 0.29.10 | 8/8 | 25.919 | 28.407 | 10 | 128,994 | 118,275 | 6,499 | 17,209 |
| OpenCode 1.19.6 | 8/8 | 48.997 | 50.801 | 13 | 239,163 | 228,855 | 14,712 | 25,008 |
| Codex CLI 0.177.4 | 0/8 | 8.975 | 12.939 | 10 | 118,079 | 106,371 | 932 | 12,590 |

Run time covers the harness. Owner time includes routing, grading and polling every two seconds. Cached input is a subset of input. Prompt counts accumulate across steps. Each row is one trial. OpenCode completed four writes inside the disposable workspace. Its earlier problem with an external directory should not be generalized to all writes. Pi and Qwen Code recovered from two shell errors each.

Codex CLI returned a final message but all nine command events failed. A separate explicit MXC workspace echo in an isolated home failed in 99 ms. A second diagnostic returned exit 1 in 78 ms. Its filter removed the useful message. The runner staged a temporary script in the project despite the stdin instruction, then removed it and reported it absent. No further open-ended diagnostic scripts were sent to that project. The private compatibility check uses a fixed echo, emits allowlisted status only and never runs setup.

Preview 314 repeated the scheduler with structured decline tracking. Codex CLI finished in 7.021 s (12.227 s observed, 6 steps, 70,506 input, 58,937 cached, 1,075 output). All six commands had error events, zero explicit declines and zero passing checks. The isolated MXC probe failed in 96 ms. It matched only generic requirement and sandbox terms. The underlying reason is unresolved. Do not attribute the failure to a refused approval, select a different sandbox automatically or treat the final message as proof of work.

## Matched reads

Each pair used the same Windows runner on the same model with a new home and a random file marker. Order alternated. Direct runs call the model endpoint and integrated runs use the Kotel harness path on PC-1. This comparison excludes the network trip from MacBook. Success requires both a read event and the marker. Times are milliseconds. A star denotes a miss. Warm medians omit pair one and require three complete successful pairs.

| Runner and path | Direct trials | Integrated trials | Direct median | Integrated median |
|---|---|---|---:|---:|
| OpenCode relative | 3527, 2768, 2786, 2637 | 2692, 3189, 2834, 2816 | 2768 | 2834 |
| Qwen Code relative | 3213, 1883, 1826, 1848 | 1953, 1866, 1882, 1816 | 1848 | 1866 |
| Pi relative | 933\*, 419\*, 326\*, 346\* | 358\*, 549, 511, 442\* | — | — |
| Pi absolute | 966, 551, 652, 594 | 632, 827, 498, 556 | 594 | 556 |

The first direct Codex CLI attempt stopped after 6,261 ms, before a matching integrated run. The failure message repeated the same sample. Count it once. The marker was absent. This runner exposes shell events instead of a dedicated read event, so a successful shell proof would need its own criterion. No overhead conclusion follows. Pi's absolute path result is a separate trial. It does not establish a general fix.

## Autonomous verification

Kotel completed three further tasks on preview 313 without human intervention. The ledger passed 8/8 in 3.051 s (six steps, 13,582 input, 753 output). Slots passed 8/8 in 3.360 s (seven steps, 16,388 input, 962 output). Build passed 7/8 in 3.875 s (six steps, 13,631 input, 1,112 output). The held-out seventh graph check used the task names `constructor` and `toString`. Both visible checks passed. A reminder about known test failures cannot detect a hidden test.

After an edit, an unrelated successful check could hide a failed check. Under the existing self-review budget Kotel now keeps the identities of failed verification commands for that edit. A successful rerun of the same command clears that failure. A new edit resets the evidence. No command is replayed, no step budget is increased and no hidden tests are fed back to the model.

The preview 314 repeat of the build task again passed 7/8, missing the same hidden case in 6.722 s (10.185 s observed, eight steps, 20,038 input, 17,361 cached, 1,855 output). Both runs used zero reminders. Further experiments should ask the model to derive boundary cases from the task contract without revealing expected answers.

## Team model

Two isolated networks with distinct test memberships and four local clients on MacBook used a fresh llama.cpp process running Qwen3-4B-Q4_K_M with an 8,192 token window. A network-only source stayed private. After explicit Team sharing, arithmetic passed in 309 ms (25 input, 16 output). The Kotel runner read the requesting workspace marker in 3,586 ms (two steps, 1,456 input, 40 output). Both marker files remained unchanged. Revoking access rejected a subsequent request in 9 ms with HTTP 403 and blocked new selection. Server startup took 2.055 s. The test took 4.30 s, 7.404 s including setup and cleanup. No second live member was available on the working Team. Physical cross-member cloud credentials and separate machines remain unverified.

A second run against the preview 315 source used split requester storage and removed the unused test agent after activation. Startup 2.070 s, arithmetic 315 ms (25/16 tokens), read 2.604 s (two steps, 1,454/46 tokens), withdrawal 7 ms. The test took 3.41 s or 6.269 s with setup. The CLI fixtures for the four Team providers also passed. They did not use live cloud accounts.

## Delivery and response times

One network turn previously sent three chunks in a regression test. The sender now yields across nested flushes, handles buffered responses first and retains a single writer. The previous 312 trial had two on-time replies in 13.000 and 18.101 s plus a late result in 20.103 s. Conditions vary and the sample is small.

| Private build | Source | Mac build s | Windows build s | Mac switch s | Windows delivery s | Six version requests under load, s | Median s |
|---|---|---:|---:|---:|---:|---|---:|
| 313 | 2882c87 Mac, 3dfe90b Windows | 67.170 | 22.338 | 3.555 | 243.915 | 5.413, 7.000, 4.990, 4.622, 9.187, 5.722 | 5.568 |
| 314 | a708e90 | 81.720 | 22.333 | 3.996 | 291.500 | 7.108, 7.601, 10.001, 5.802, 7.043, 4.958 | 7.076 |
| 315 | faa2d86 | 72.720 | 22.733 | 3.924 | 265.970 | 7.265, 6.408, 5.502, 6.119, 4.606, 5.505 | 5.812 |

Across 263 samples of the paired link (80, 95 and 88), the monitor recorded no reconnect or unreachable state. The largest observed roster age was 30 seconds. Sampling about every three seconds can miss shorter outages.

All 18 version requests completed during delivery, median 5.961 s. Median observed times to leave the local outbox were 1.868, 2.303 and 1.719 s respectively. Delivery includes restart and background confirmation. The first cold measurement on 313 recorded no request and timed out at 60.048 s. It is excluded. Successful idle controls were 2.218 s after 313, 3.607 s before 314, 1.605 s after 314 3.048 s before 315 and 1.605 s after 315. The clients' clocks differed by roughly 47 s. Avoid subtracting timestamps across hosts.

Only the Windows copies of 313 and 314 enabled the opt-in project trials. After 314, an initial roster snapshot still showed the earlier model state. An inventory check prevented a task start. After confirming the unloaded model, a single NInfer load was acknowledged in 13.100 s (13.126 s on 313). Subsequent checks waited for fresh inventory.

Preview 315 introduced a peer processing interval. All three transfers still had older receivers during upload. After installation the first idle probe took 73 ms on PC-1 and 1.605 s overall. Three subsequent probes measured 70, 75 and 72 ms on the peer and 1.903, 3.706 and 3.105 s overall. The remaining time includes the requester, polling, both queues and delivery. This does not isolate any one broker hop. Retest with a 315 or later receiver under upload load.

## Final paired control

Both clients confirmed the standard 315 build. The Mac reservation digest survived each switch. PC-1 advertised all five runners and the 262,144-token NInfer model. The load acknowledgement took 14.286 s. A fresh Kotel task computed and verified a 51-row SHA256 result on PC-1. The local independent digest matched. It took 5.697 s of worker time and 10.372 s to observe from MacBook. History contained three matched model start/end pairs, two matched command pairs and one report. Input 8,292, cached 5,137, output 1,458. No new task was required on the other computers.

## Verification

[Individual timings](2026-12-15-t509-timings.csv) are in milliseconds. The build column groups measurements by acceptance session. Some development tests used later changes than the already installed build. Owner observations, harness runs, setup, suite and nested test durations overlap. Do not add them. In native runs each bit describes a separate grader check. A finished owner task may still have failed checks. The ledger retains failed regression reproductions and the initial test fixture failure. Go test times below its output precision appear as zero.

- Full check including race tests passed in 1,376.550 s. Started before final edits. Ran additional focused checks on the changed paths.
- Signed transfer, full mailbox and simultaneous poll tests passed in 27.744 s. Version timing and cross-computer checks passed in 16.659 s.
- CLI event checks passed in 8.378 s. Chat work with multiple commands and decline labels passed on Chromium in 5.367 s and WebKit in 6.572 s.
- Targeted review regression passed in 3.209 s. Normal local agent and UI race suites passed together in 27.415 s. Tagged local agent race tests passed in 9.842 s.
- Agent removal and Team provider fixtures passed in 58.891 s. The additional second-project case initially used the machine database for a worker receipt. Correcting the test to use the run's project store verified both running and owner-waiting protection in 13.874 s.
- Cross-build checks passed in 70.743 and 69.150 s. Compilation for other targets gives no runtime coverage on them.
