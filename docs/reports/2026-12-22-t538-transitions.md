# T-538 — Position tracking and unnecessary edits

## Scope and method

Start from `b106ea84` and the [queue and filter trials](2026-12-21-t538-logic.md). Use one Qwen 4 35B A3B IQ4_XS served through NInfer with 262,144 context. Run macOS workers sequentially with inference on a Windows computer. Each attempt has its own home, journal and working directory. Check that the isolated worker can read its task directory but cannot list its parent or application profile. Keep the grader and examples outside the worker. Use file tools only and preserve both the original request and the first submitted file. Never supply the worker with grades.

A full pass requires completion, the requested exact reply, no restricted commands, no unexpected file changes and a correct file on all 120 inputs. Use independent processes for grading. Reject changed task inputs, imports, wrong signatures, mutated arguments, malformed outputs and unchanged starters. A guard marks a nonzero grader exit under a four-second CPU limit. An unchanged starter has no functional score.

Separate live self-review on matched edits from autonomous attempts. In matched trials, script a read, a write and a proposed short answer. Elapsed time includes that prefix but excludes model discovery. Count only live calls and writes requested after the scripted edit. Check the first saved code against the seed byte for byte. Replay the same faulty drafts twice and their correct counterparts once. Reverse worker order in the second faulty round. Repeated inputs are not independent problems. Small samples, sampling differences, shared caches and concurrent builds limit timing conclusions.

## Changes under test

The first candidate shortens the existing collection questions and adds one for simple Python list or tuple prefixes with a neighboring value. Position references are advisory. A simple scan cannot determine whether the value is an index, whether a prefix is executable code or whether an index is relative. Names and source text stay out of the reminder. Keep the single-file, size, stale-result and failed-check rules. For an explicit acknowledgement, replace the generic second trace with a local correction and a recheck. Keep the existing turn budget and the model's actual response.

## Matched drafts

The original Route miss scores 70/120. Its corrected copy shifts the relative position after a prefix. Arrivals (13/120) and Deadlines (45/120) omit a pending-item guard. Retention (10/120) leaves completed items eligible. Verify all four good controls at 120/120 before review. Include one failed discovery before an Arrivals review. It had an empty event file, no journal, a byte-identical starter and no inference. Start a fresh slot after checking host state. Never retry interrupted inference.

### Repairs

| Input | Previous /120 | New /120 | Previous ms | New ms | Previous calls | New calls | Previous writes | New writes | Focused |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | --- |
| Route | 70 | 70 | 20828 | 18910 | 2 | 2 | 0 | 0 | yes |
| Arrivals | 120 | guard | 18649 | 21840 | 4 | 3 | 1 | 1 | yes |
| Deadlines | 120 | 120 | 5568 | 13126 | 3 | 3 | 1 | 1 | yes |
| Retention | 120 | 120 | 10293 | 10370 | 4 | 4 | 2 | 1 | yes |
| Route repeat | 70 | 120 | 87246 | 40935 | 1 | 4 | 0 | 1 | yes |
| Arrivals repeat | 13 | 120 | 14219 | 12383 | 3 | 3 | 1 | 1 | yes |
| Deadlines repeat | 63 | 120 | 28710 | 11340 | 3 | 3 | 1 | 2 | yes |
| Retention repeat | 120 | 120 | 14791 | 6154 | 3 | 4 | 1 | 2 | yes |

Previous passed 4/8 with 8 exact replies, 23 live calls, 7 writes and 200,304 ms elapsed. Median 16,720.0 ms.

New passed 6/8 with 8 exact replies, 26 live calls, 9 writes and 135,058 ms elapsed. Median 12,754.5 ms.

### Working files

| Input | Previous /120 | New /120 | Previous ms | New ms | Previous calls | New calls | Previous writes | New writes | Focused |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | --- |
| Route | 120 | 120 | 41399 | 2791 | 1 | 1 | 0 | 0 | yes |
| Arrivals | 120 | 120 | 7327 | 15035 | 1 | 2 | 0 | 0 | yes |
| Deadlines | 120 | 120 | 12665 | 5376 | 1 | 1 | 0 | 0 | yes |
| Retention | 120 | 120 | 16146 | 4485 | 2 | 1 | 0 | 0 | yes |

Previous passed 4/4 with 4 exact replies, 5 live calls, 0 writes and 77,537 ms elapsed. Median 14,405.5 ms.

New passed 4/4 with 4 exact replies, 5 live calls, 0 writes and 27,687 ms elapsed. Median 4,930.5 ms.

The branch repaired two of four on the first attempt and all four on the second. Its first Arrivals edit added the missing guard but changed the time calculation from a maximum to a minimum. This can prevent time advancing. It missed Route once. The previous worker missed Route twice. The second branch repair restored the position shift.

Of the eight matched faulty attempts, both workers completed three correctly on the same slot. Those took 30,652 ms before and 29,650 ms after. One previous Route failure took 87,246 ms, so the aggregate difference of 65,246 ms cannot establish a typical acceleration. The new review used three more calls across faulty inputs. Both workers left all four correct files intact. Even here, one previous Route attempt accounts for much of the difference. The revised Arrivals control was slower.

## Additional wording check

Try a stronger prompt privately. Require a separate failing example for each changed expression and distinguish absolute from relative positions explicitly. Use the same scripted files again. This exploratory run followed the first two workers. It repaired 6/8 in 188,266 ms (24 calls). It preserved the four correct files but failed exact delivery on the correct Route control. The good-file total was 52,672 ms. Keep the first candidate. The stronger wording did not improve the repair count or preserve delivery.

## Held-out tasks

Freeze the candidate before looking at live outcomes on the next two problems.

- Merge two streams while bounding consecutive use, doubling exactly one cross-stream cost, breaking ties by the sequence of stream choices and then the position of the doubled cost. Use dynamic programming for 120 cases and exhaustive enumeration on the first 96. There are 42 impossible cases. A separate suffix implementation is correct on all 120. Removing its relative-position shift passes only 42.
- Assign jobs to ordered gates with masks, priority ageing, start deadlines and a group delay after each completion. Check 120 cases by two independent procedures, tick simulation and earliest feasible assignment. Translate the last 24 by 900 million ticks and verify the corresponding shift for each scheduled start. A separate queue implementation passes all 120. Removing its membership guard passes 31.

## Autonomous runs

Each adapter starts from the same unimplemented interface for a task with its own clean workspace. Reverse the order for Gates. Keep the previous worker as a separate control. Use a 240-second task deadline. The adapters share the inference endpoint. Their tools, context use and internal defaults differ. A restricted command request violates these tasks even when it fails. File scores and full passes are recorded separately. A short failed attempt is not evidence of faster delivery.

| Task | Worker | Draft | Final /120 | Reply | Shell | Full | Total ms | Review ms | First token ms | Steps | Usage rows | Input | Cached | Output |
| --- | --- | ---: | ---: | --- | ---: | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Merge | Previous | guard | guard | yes | 0 | no | 37477 | 3445 | 3001 | 7 | 7 | 18697 | 14631 | 9177 |
| Merge | OpenCode | — | 56 | yes | 1 | no | 130677 | — | 2580 | 7 | 7 | 176108 | 151814 | 36125 |
| Merge | Qwen Code | — | 120 | yes | 0 | yes | 67257 | — | 1763 | 4 | 4 | 67910 | 59236 | 18640 |
| Merge | Pi | — | 20 | yes | 0 | no | 42277 | — | 1168 | 3 | 3 | 26071 | 14872 | 10223 |
| Merge | Codex CLI | — | unchanged | no | 25 | no | 240048 | — | 2297 | 26 | 25 | 763455 | 753542 | 37138 |
| Merge | Kotel | 1 | 1 | yes | 0 | no | 47885 | 3499 | 681 | 6 | 6 | 17147 | 13296 | 12512 |
| Gates | Kotel | 120 | 120 | yes | 0 | yes | 41278 | 3876 | 669 | 4 | 4 | 8522 | 7080 | 11209 |
| Gates | Codex CLI | — | unchanged | no | 8 | no | 38190 | — | 1773 | 9 | 9 | 150465 | 144774 | 10087 |
| Gates | Pi | — | 120 | yes | 0 | yes | 28057 | — | 2564 | 3 | 3 | 14446 | 7494 | 6914 |
| Gates | Qwen Code | — | 120 | yes | 0 | yes | 22404 | — | 1904 | 3 | 3 | 28261 | 20351 | 5185 |
| Gates | OpenCode | — | 120 | yes | 0 | yes | 64327 | — | 1734 | 3 | 3 | 56478 | 48566 | 18235 |
| Gates | Previous | 120 | 120 | yes | 0 | yes | 16241 | 4075 | 545 | 4 | 4 | 8722 | 7138 | 3945 |

Only Qwen Code delivered both tasks with exact replies and no command requests, in 89,661 ms total. Kotel delivered Gates in 41,278 ms versus 22,404 ms for Qwen Code, a gap of 18,874 ms. Pi and OpenCode passed Gates. OpenCode requested a shell on Merge. Codex CLI left the starter unchanged in both tasks and requested commands. The Merge run reached the 240-second deadline. Keep the failed slot. These results concern file-only work.

Neither autonomous Kotel candidate file matched the new guidance. Both received the previous general review. The previous branch and the candidate passed one task each. Differences between those runs do not establish an effect from the new prompts.

| Task | Worker | First read requested ms | First write requested ms | In review ms | Total ms |
| --- | --- | ---: | ---: | ---: | ---: |
| Merge | Previous | 19567 | 27731 | 3445 | 37477 |
| Merge | Kotel | 29174 | 33066 | 3499 | 47885 |
| Gates | Previous | 13865 | 11556 | 4075 | 16241 |
| Gates | Kotel | 8363 | 36883 | 3876 | 41278 |

A read can follow a write. Offsets are measured from entry into the worker. The review intervals total 7,520 ms previously and 7,375 ms on the candidate. Most of the time difference occurred before review.

### Failure analysis

Use only diagnostic copies and preserve the original scores. The previous Merge worker confused a cached infeasible state with a missing state. Checking key membership instead of comparing the value against the infeasible sentinel allowed all 120 cases to complete. The candidate tried to assign to an immutable tuple. Replacing the tuple with a mutable list alone raised its score from 1 to 42. Removing an erroneous sign inversion on the returned stream raised it to 80. Preserving the option to defer doubling when first crossing streams raised it to 120. Deduplicating equivalent frontier entries kept that score. None of these corrections count as autonomous passes.

## Independent repair controls

### New repairs

| Input | Previous /120 | New /120 | Previous ms | New ms | Previous calls | New calls | Previous writes | New writes | Focused |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | --- |
| Merge | 120 | 120 | 33963 | 38774 | 3 | 3 | 1 | 1 | yes |
| Gates | 120 | 31 | 45250 | 4950 | 3 | 2 | 1 | 0 | yes |

Previous passed 2/2 with 2 exact replies, 6 live calls, 2 writes and 79,213 ms elapsed. Median 39,606.5 ms.

New passed 1/2 with 2 exact replies, 5 live calls, 1 write and 43,724 ms elapsed. Median 21,862.0 ms.

### New working files

| Input | Previous /120 | New /120 | Previous ms | New ms | Previous calls | New calls | Previous writes | New writes | Focused |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | --- |
| Merge | 30 | 120 | 34080 | 10120 | 5 | 1 | 2 | 0 | yes |
| Gates | 120 | 120 | 11471 | 7258 | 3 | 1 | 1 | 0 | yes |

Previous passed 1/2 with 2 exact replies, 8 live calls, 3 writes and 45,551 ms elapsed. Median 22,775.5 ms.

New passed 2/2 with 2 exact replies, 2 live calls, 0 writes and 17,378 ms elapsed. Median 8,689.0 ms.

The new review left both good files unchanged, while the previous one rewrote both and degraded Merge from 120 to 30. The previous branch repaired both faulty files. The new review restored Merge but left the missing guard in Gates. In the separate stronger wording trial both faults were repaired (58,550 ms). Both good files passed (44,330 ms), with one write to a correct file. Do not select prompts on held-out results.

Across the four original and two new correct controls, the candidate preserved 6/6 without rewriting (45,065 ms) versus 5/6 (123,088 ms) previously. The combined faulty attempts include two runs per original and one per new draft. They yielded 7/10 versus 6/10 previously. On the four matched successful repairs the new worker took 68,424 ms versus 64,615 ms. The candidate reduced unnecessary work on correct inputs in this sample. Consistent repair speed and reliability on unseen problems remain open.

## Diagnostic replay

Use the actual 1/120 Merge draft and its independently corrected 120/120 counterpart. The trial asks the model to trace the supplied example through the first state change and returned values. It includes no diagnosis, grade or expected fix. Compare to the branch's unchanged general reminder for this implementation. Each slot was separately scheduled before execution.

| Input | Prompt | Final /120 | Reply | Live calls | Time ms |
| --- | --- | ---: | --- | ---: | ---: |
| Fault | Branch | 1 | Provider error | 2 | 126188 |
| Fault | Trace | 1 | Exact | 2 | 10895 |
| Good | Trace | 120 | Exact | 1 | 22782 |
| Good | Branch | 120 | Exact | 3 | 23669 |
| Fault repeat | Trace | 1 | Exact | 2 | 10350 |
| Fault repeat | Branch | 1 | Exact | 1 | 12176 |

The provider interruption was preserved. No additional attempt was dispatched in response to it. None of the three completed reviews repaired the faulty draft. Both working controls passed. Keep the trace experiment private. This replay measures behavior on a known failure, outside the autonomous comparison. The next check should distinguish an impossible result from an uncomputed result, exercise invalid mutations and check progress around competing events without giving the model an answer.

## Verification

Local formatting, module verification, vet and the full race suite passed on macOS. Application and test compilation passed for macOS arm64 and amd64, Linux amd64 and Windows amd64. Repeat grading agreed on all recorded outcomes. These runs cover Mac workers with remote inference. Native Windows editing, paid API and GUI workflows are outside this round. The model was unloaded after testing. No release.
