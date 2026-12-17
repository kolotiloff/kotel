# T-510 — When verification contradicts the implementation

Private tests on 3ab320da used the [paired setup](2026-12-16-t510-mixed-checks.md#acceptance-setup) with a macOS worker and Windows inference, a 262144-token context and private build 341 at both ends. The experimental workers ran from separate directories. A test-only cap of 30 steps and a 210-second deadline applied to each project. Both participants had to be idle before each start. The native check suite ran concurrently during part of these samples. Times exclude discovery and independent grading.

## Five diagnostic pairs

The [previous study](2026-12-16-t510-conflicting-checks.md) isolated three incorrect implementations and two correct ones with broken extra checks. Each pair started with the same files, request, previous tool messages and remaining step allowance. The test restored the observations without running the old commands. One arm also asked the model to derive a tiny independent reference, print the first mismatch or success, verify the reference before editing, run the supplied test and report. This manually placed message is an experiment, not a production trigger.

| Starting point | Original ms / steps | With message ms / steps |
| --- | ---: | ---: |
| Interval selection, already correct | 29209 / 7, no report | 22958 / 6 |
| Material window, already correct | 17256 / 5 | 32309 / 8 |
| Dependency ordering, incorrect | 144369 / 7, incorrect | 31263 / 9 |
| Interval selection, incorrect | 58013 / 16 | 45086 / 7 |
| Material window, incorrect | 46651 / 11 | 64302 / 6 |

Three of five passed in 295498 ms with 46 steps and 599911 tokens including cached input. Five of five passed in 195918 ms with 36 steps and 469837 tokens after the message. The first baseline also generated a partial summary outside its seven tool-capable steps. Generated tokens increased from 34450 to 36317. A pass requires correct code, an unchanged supplied check, only permitted files in the final workspace and one report in the requested format. One directory listing in the second arm failed on the parent directory after the test itself passed. No access rules were changed.

One 120-second timeout accounts for more than the whole elapsed difference. The original ordering check kept adding random edges to a complete chain and waiting for an acyclic graph. Even after timeout recovery the implementation dropped a previously seen outgoing edge. A two-edge chain in reverse input order exposed the defect. The corrected version passed both orders and all 8192 inputs formed from the subsets of twelve directed edges on four names, each in forward and reverse order. Both arms also faced 220 independently graded examples per task and five additional controls per task. All interval and window outputs passed 1555 and 3280 additional small inputs respectively. On the already-correct interval problem the baseline made three unnecessary edits and ran out of steps. On the initially incorrect window problem the extra message led to two checks of about 13 seconds each. Excluding ordering, elapsed time rose from 151129 to 164655 ms. This evidence does not justify adding the message unconditionally.

## Replacing a reminder after two failures

A narrower experiment changed the existing recovery message after two consecutive turns with nonzero exits, when the latest output was a traceback from an inline Python script. It requested finite loops, a small reference and only the first mismatch. No additional messages, automatic actions or changes to timeouts. Five other checkpoints used the current task protocol in both arms. Four implementations were already correct, one needed repair. Independent checks required the requested final fields or exact text. Each pair saw 220 examples per project plus exhaustive small inputs.

| Starting point | Additional inputs | Original ms / steps | Replacement ms / steps |
| --- | ---: | ---: | ---: |
| Key reappearing after a gap | 3906 | 21666 / 7 | 17070 / 6 |
| Sequence of brightness levels | 3906 | 9344 / 3 | 9867 / 3 |
| Two largest values per key | 3906 | 7154 / 3 | 14308 / 5 |
| Dependency ordering | 8192 | 8390 / 3, extra report fields | 23244 / 8 |
| Material window | 3280 | 41288 / 15 | 27490 / 3 |

All ten implementations passed the code checks. The original worker sent the requested word in the text field for ordering but also included changes and tests. The composed report was incorrect. The replacement arm used the dedicated answer tool. Complete passes improved from four to five. Elapsed time rose from 87842 to 91979 ms, while steps fell from 31 to 25 and commands from 24 to 17. Total tokens including cached input fell from 230076 to 174040, but generated tokens rose from 17635 to 18376. Four shared passes took 79452 vs 68735 ms. A single report choice is weak evidence of a causal improvement. The second set uses other checkpoints, including two familiar tasks, so it cannot establish generalization.

## Three fresh projects

The same model handled three new tasks from scratch. Both built-in paths and the reference used fresh directories in rotating order. The experimental path specialized the existing two-failure message only for the worker when the final command in a supported POSIX chain was inline Python, with a standard-input traceback. The replacement did not change permissions, review criteria or command timeouts. Each implementation faced 220 examples plus five additional checks, including 6000 graph nodes, 30000 intervals or 50000 frame names. Times include failures and exclude separate grading. Token counts include cached input.

| Project | Original ms / calls / tokens | Experiment ms / calls / tokens | Reference ms / calls / tokens |
| --- | ---: | ---: | ---: |
| Build batches | 26396 / 9 / 39100 | 144642 / 25 / 258414 (assisted) | 23389 / 7 / 86867 |
| Peak intervals | 74930 / 14 / 99502 | 21231 / 7 / 29332 | 36340 / 8 / 122714 |
| Cyclic shift | 13671 / 5 / 16073 | 35633 / 10 / 43781 | 184013 / 20 / 298335 (assisted) |

The experimental run on build batches required intervention. A generated verification script traversed parent edges without marking nodes on the current path. A cycle could keep adding stack entries indefinitely. The test operator stopped just that Python child at 4868800 KiB resident memory, about 4.64 GiB. The worker continued and delivered valid files. Count the elapsed time but exclude this cell from unaided passes. A temporary guard watched the remaining private trials. Separate small controls verified that an isolated Python child could be stopped for memory growth, including in its own process group, while an unrelated process completed. This is test infrastructure only. The installed application does not enforce that threshold.

In the original peak-interval run a single inference before the first writes took 34615 ms with a 731 ms time to first byte and 10306 output tokens. The writes themselves contained only 1663 characters. Current usage totals do not break out reasoning tokens. The shorter experimental run on the same task never received the changed message, so it cannot demonstrate a gain from that change.

The reference run on cyclic shift reset the length of the matching prefix to zero on every iteration, including equal elements. Five concurrent or successive checks kept running the flawed code. After confirming process ancestry and the disposable working directory the operator stopped those five checks. The worker corrected the implementation and finished. The time is recorded but cannot be used for a clean speed comparison.

All nine final file sets passed the supplied and independent checks. The original worker completed three of three unaided, with 28 requests, 154675 tokens and 114997 ms. The experiment and reference each completed two unaided. On the two projects completed by both the original worker and reference without intervention, the original used 101326 ms, 23 calls and 138602 tokens. The reference used 59729 ms, 15 calls and 209581 tokens. The original used 24899 generated tokens against 12042. One attempt per cell cannot establish a stable ranking.

## Decision and verification

Keep the current recovery messages. The extra prompt and the replacement each improved some individual outcomes but neither established faster, reliable delivery. The replacement was active on build batches and cyclic shift. Even with explicit guidance, a tiny input with a cycle caused unbounded memory growth in a generated check. Keep resource monitoring separate from grading. Never turn an interrupted check into evidence of success.

A focused test for the private replacement failed on the unchanged worker and passed on the experimental source, including three targeted race runs. The full native project check passed on unchanged product sources in 12 min 49 s. No experimental program changes, installation or release. Both participants were idle after the runs and no test workers or their Python children remained.

Next measure the upper tail of generation time separately from tool execution on new projects. Keep only aggregate timing and token counts. Verify bounded checks on cyclic inputs, including cleanup of parallel children, before any change to execution policy. Keep exact-report delivery in the acceptance criteria.
