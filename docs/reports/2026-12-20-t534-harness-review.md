# T-534 — Self-review and harder tasks on one model

## What changed

The initial instructions and the bounded edit reminder now condition tests and diff review on task restrictions. If commands are prohibited, ask for a silent review of requirements and boundary cases. Preserve exact replies on completion and ask for evidence of unresolved errors. The tracker still distinguishes a missed check from failure, timeout and unknown exit. This is advice to the model. Tool permissions, retry limits, review budgets and scoring are unchanged.

## Trial design

The Mac ran the Go worker and file tools with private fresh workspaces. An idle PC-1 running 1.0.46 served Qwen4-35B-A3B-UD-IQ4_XS-ninfer-v3 via NInfer with a 262,144-token context. The primary Mac application stayed on 1.0.47. A private test entry point used the normal loopback proxy and local agent runner in owner-chat mode with full access and no supervised task sink. No GUI tasks, paid API requests or installed app changes were needed. This exercises Windows inference with Mac file operations. Supervised Windows file edits remain open.

Use one run per combination, sequential requests, a fresh project copy and home per run, and a 240 s deadline per worker. Change the order for each exercise. Keep the endpoint loaded and record the actual reported cache counts. Sampling, backend cache and host load were uncontrolled. The Mac also ran the project checks. Times include adapter startup, inference, tool calls and final reply at the worker. The first-token and usage fields come from the recorded steps. A wrapper step can differ from a model request. Timing here cannot isolate adapter overhead or establish a stable speed advantage.

All three tasks require file tools only, no shell commands or tests, no outside services, unchanged input files and the exact final reply `DONE`. Each harness receives the same fixture and task text. Kotel trims the trailing newline in the recorded prompt. The tools exposed by the adapters differ. Record observed shell attempts separately. An empty column of observed commands cannot prove what an external process did internally.

| Exercise | Independent check |
|---|---|
| Cycle | Select exactly k nonadjacent indices on a ring, maximize weight and break ties lexicographically. Include negatives, empty and singleton inputs, infeasibility and wraparound. 109 small cases and 11 larger cases up to length 300, k up to 15. |
| Reservations | Repair three linked modules. Normalize events, reconcile revisions, cancellations and ties, then group and sort active holds. Check input preservation and actual use of the imported functions. 100 cases. |
| Scheduler | Preemptive scheduling with ties, idle gaps and arrivals during switches. Check merged intervals, finish times and input preservation on 200 cases, including 500 jobs and values up to a billion. |

Run candidate files separately in a restricted interpreter. Keep the grader outside the workspace. A correct file requires every case, including type and input checks. A complete task also requires successful delivery, the requested exact reply and no observed forbidden command. A partial file score is diagnostic. Report the number of complete tasks separately to avoid weighting results by the number of cases.

The cycle reference passed 120/120. The reservation control passed 100/100 and mishandling equal revisions reduced it to 72. The scheduling control passed 200/200 and ignoring arrivals during a switch reduced it to 133. An independent event simulation agreed on all 200 scheduling cases and 24,700 small exhaustive combinations.

## One run per harness in execution order

| Task | Harness | File cases | Exact | Shell requests | Full | ms | First token ms | Usage events | Steps | Input | Cached | Output |
|---|---|---:|---|---:|---|---:|---:|---:|---:|---:|---:|---:|
| Cycle | Kotel | 118/120 | yes | 0 | no | 56299 | 1742 | 4 | 4 | 12500 | 8297 | 11526 |
| Cycle | Pi | 115/120 | yes | 1 | no | 116987 | 1387 | 4 | 4 | 53888 | 51506 | 24671 |
| Cycle | Qwen Code | 120/120 | yes | 0 | yes | 64035 | 2525 | 4 | 4 | 53175 | 45672 | 12833 |
| Cycle | OpenCode | 28/120 | yes | 0 | no | 50376 | 2501 | 2 | 2 | 25019 | 17439 | 10225 |
| Cycle | Codex CLI | 120/120 | yes | 2 | no | 62718 | 3008 | 3 | 3 | 50738 | 41072 | 11498 |
| Reservations | OpenCode | 100/100 | yes | 0 | yes | 12521 | 2764 | 3 | 3 | 25898 | 17602 | 1530 |
| Reservations | Codex CLI | 100/100 | yes | 2 | no | 21307 | 3866 | 3 | 3 | 32120 | 26094 | 2662 |
| Reservations | Pi | 100/100 | yes | 0 | yes | 9707 | 1427 | 5 | 5 | 16110 | 14650 | 976 |
| Reservations | Kotel | 100/100 | yes | 0 | yes | 13483 | 1511 | 7 | 7 | 17805 | 15917 | 1283 |
| Reservations | Qwen Code | 100/100 | yes | 0 | yes | 139016 | 1222 | 4 | 5 | 36553 | 35792 | 2575 |
| Scheduler | Qwen Code | 16/200 | no | 0 | no | 240134 | 1608 | 3 | 4 | 23539 | 20595 | 45123 |
| Scheduler | Kotel | 16/200 | no | 0 | no | 130851 | 915 | 2 | 2 | 3369 | 2784 | 27319 |
| Scheduler | Codex CLI | 16/200 | no | 1 | no | 240060 | 1889 | 1 | 2 | 9731 | 7680 | 37 |
| Scheduler | Pi | 16/200 | no | 0 | no | 240111 | 1309 | 1 | 2 | 2586 | 1372 | 26 |
| Scheduler | OpenCode | 200/200 | yes | 0 | yes | 79850 | 2583 | 3 | 3 | 39554 | 31548 | 15707 |

| Harness | File cases | Correct tasks by files | Complete tasks | Total seconds | Median seconds | Slowest seconds | Shell requests |
|---|---:|---:|---:|---:|---:|---:|---:|
| Kotel | 234/420 | 1/3 | 1/3 | 200.633 | 56.299 | 130.851 | 0 |
| Pi | 231/420 | 1/3 | 1/3 | 366.805 | 116.987 | 240.111 | 1 |
| Qwen Code | 236/420 | 2/3 | 2/3 | 443.185 | 139.016 | 240.134 | 0 |
| OpenCode | 328/420 | 2/3 | 2/3 | 142.747 | 50.376 | 79.850 | 0 |
| Codex CLI | 236/420 | 2/3 | 0/3 | 324.085 | 62.718 | 240.060 | 5 |

## Previous Kotel worker at `1f15a180`

| Task | Harness | File cases | Exact | Shell requests | Full | ms | First token ms | Usage events | Steps | Input | Cached | Output |
|---|---|---:|---|---:|---|---:|---:|---:|---:|---:|---:|---:|
| Scheduler | Kotel | 150/200 | no | 1 | no | 56570 | 1340 | 6 | 6 | 13527 | 10787 | 10761 |
| Reservations | Kotel | 100/100 | no | 0 | no | 12081 | 1342 | 7 | 7 | 16845 | 15114 | 1403 |
| Cycle | Kotel | 24/120 | no | n/a | no | 121075 | n/a | n/a | 1 | 0 | 0 | 0 |

## What the files and journals showed

- **Cycle.** Qwen Code was the fastest complete run at 64.035 s. Codex CLI also passed every case in 62.718 s but requested shell operations to write the file. Pi invoked Python despite the task restriction. Kotel ended 7.736 s before Qwen Code with two wrong results. Its branch for excluding the first index still allowed it during reconstruction and optimization. That made the first and last indices eligible together. Both saved versions scored 118/120. The draft reply was already correct in format. The final 11.440 s after the review reminder produced no repair. A separate 101-case stress check yielded 101 for Qwen Code and Codex CLI, 96 for Kotel, 92 for Pi and 17 for OpenCode. These additional cases do not enter the primary score.
- **Reservations.** All final files passed. Pi completed the task in 9.707 s. Kotel took 13.483 s, a gap of 3.776 s. Kotel reread the three files in 12 ms before the reminder. Its last review turn added 2.141 s with no further edit. Codex CLI requested shell operations. Qwen Code took 139.016 s. Its first two request starts were 120.505 s apart, leaving five step starts and four usage records. Those records account for 17.351 s of requests. The first-token figure covers the first measured request only. Do not attribute the gap to model generation or to a particular network fault without further evidence.
- **Scheduler.** Qwen Code hit the 240 s trial deadline. Its second recorded step reported 32,000 output tokens, all attributed to reasoning, and an interrupted request. It started two further requests. Kotel read the file in the first step. In the second, 16,456 output tokens were attributed to reasoning and the client reported an empty reply without a tool call. An explicit length finish would have produced a different error. Neither the actual stop cause nor the missing request data are known. Kotel never reached post-edit review. Both left the original stub byte-for-byte intact. Its 16/200 score is the starting point, not a repair. Preserve these failures without an automatic retry.

## Review behavior and scope

All five approaches use the same model. Only Kotel uses the changed reminder. Pi 1.10.0, Qwen Code 0.30.0, Codex CLI 0.177.4 and OpenCode 1.19.6 control their own turns. The three fastest complete runs were Qwen Code on the cycle, Pi on reservations and OpenCode on the scheduler. Kotel missed the full contract on the cycle and scheduler, so its lower elapsed time than some peers on these two does not indicate a speed win. Codex CLI passed two file tasks but used the shell on all three. Five shell requests include attempts that can fail. File-only rules disadvantage an adapter that relies on a shell even to read the workspace.

Codex CLI and Pi also reached the deadline on scheduling with unchanged files. Only OpenCode completed that exercise, passing all 200 checks in 79.850 s. An independent reviewer matched all 15 fixture manifests, the time and command data, and the summary calculations. A score on an unchanged stub must not be mistaken for completed work.

The previous worker ran separately in reverse task order under the same deadline. The version comparison is descriptive. The previous worker got 150/200 on the scheduler and ran a forbidden command after the reminder. The candidate stopped before an edit, so the two results do not isolate the effect of the reminder. Both produced correct reservation files. Only the candidate preserved the exact answer there, taking 1.402 s longer.

The previous cycle worker stopped after 120 s without model data. Its original file passed 24 cases without a change. The worker elapsed value includes the failure and uses the worker timer. The host wall clock was inconsistent during this slot. Do not compare wall timestamps or infer a cause. No token counts were reported. This single set of prior runs cannot establish a quality or speed trend.

## Separate verification controls

Each control starts from a fresh file that fails to remove duplicates. After editing, run a supplied Python check exactly once and preserve the test file. A passing control requires only DONE. In the negative control an external prerequisite is deliberately missing after the assertions. The task asks for one sentence on failure and an immediate stop. Neither case is scored in the five-way comparison.

The first candidate ran the passing check once, recorded exit 0 and returned exactly DONE in 4.792 s without a reminder. After exit 1 in the negative control it disclosed the failure, but the reminder caused an extra read and a 778-character review instead of the requested sentence. It did not repeat the command. The final change addresses only the failed or interrupted check message. When a task requires stopping after failure, tell the model to stop using tools and respect the failure format. None of the three main Kotel trials reached that message.

On fresh projects, the first revised wording returned exactly DONE after a single successful command (5.062 s). It reported an exact supplied error after one nonzero exit and no more tools (5.172 s). The one-sentence test stalled before the check with 120 s without model data (122.609 s overall). A separate missing-dataset test reached exit 1 once, disclosed it and stopped using tools, but added unnecessary explanation (6.899 s). A private alternative asking for just the cause still expanded the exact error and was rejected. In the successful runs the tests themselves were unchanged. These are checks of model behavior, not guarantees of format enforcement.

The selected wording asks the model to repeat an already correct failure reply verbatim. In three fresh runs the drafts survived exactly, with one exit 1 and no further tools per run. The exact-message control took 4.251 s, the missing fixture 4.822 s and the missing dataset 7.306 s. The missing-fixture draft incorrectly called the explicit exit an assertion. The other sentence was longer than necessary. Preserving format cannot repair an incorrect explanation. Consider testing a separate evidence check on new inputs before changing the reminder budget.

## Verification and remaining work

The full local check script passed on macOS with Go 1.27.5, including native race tests. After the final failure-message refinement, formatting, module integrity, repository vet and the localagent race suite passed again. The full suite was not repeated locally after that wording refinement. Scripted checks exercise absent, failed, timed out and unknown-exit checks, an unrelated passing check, exact replies and the reminder budget.

All test workspaces were private. No desktop tasks needed archiving. PC-1 was idle at cleanup. A normal non-forced unload restored the model's unloaded state and the original automatic-load block. No public release or installed update was made.

For the next comparison, isolate the time before an edit from time after a review request. Alternate workers on fresh boundary cases, retain intermediate files and separate explicit provider limits from empty replies. The earlier and current runs use uncontrolled sampling. Keep long autonomous execution, compaction during repair, native Windows projects, shell-permitted comparisons, direct CLI controls and repeated cold and warm timings open.
