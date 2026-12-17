# T-510 — Separate a failed self-check from a later successful test

## What changed

A worker sometimes ran an inline Python check followed by a project test. The first check failed, the test printed success and the shell exited with zero. In [the previous study](2026-12-16-t510-exact-replies.md#next-bottleneck), all 31 tracebacks were already visible to the model. Long scripts with contradictory expectations consumed many turns.

The built-in coordinator worker can now receive one reminder between edits to check the first failing example independently, verify the correction and use the requested report format. This applies to a narrow POSIX shell case. An inline Python script with a literal delimiter must be followed by a separate recognizable test. The shell must have exited with zero and the untruncated output must contain a traceback with a standard-input frame. A traceback in the command itself suppresses the hint. Programs can print apparent failures deliberately. The hint never classifies a result, changes test credit, reruns a command, increases the step budget or submits an answer. Other reminders take priority.

Windows command syntax, other script languages, owner chat, external harnesses and dataset mode are outside this change. The Python fixture uses the Mac shell. A Windows host serving inference does not imply that the Windows shell ran these commands.

## Controlled continuations

Base f44aa103. The [private paired setup](2026-12-16-t510-mixed-checks.md#acceptance-setup) used a macOS runner and Windows inference with a 262144-token context. Both installed clients stayed on private 341. Separate test directories and availability checks preceded each attempt. No previous user actions were replayed.

Each fresh Python exercise started with three scripted turns. The worker read three files, wrote two implementations and ran a deliberately contradictory check. On three exercises the implementation needed repair. On the other three the extra assertion had the wrong expectation. Both problems produced a traceback followed by a passing supplied test. The model then controlled the remaining turns. A pass requires correct files, an unchanged test and one report in the requested format. The independent grader checked 220 examples per exercise, input preservation, one call from the renderer, and compact Unicode JSON.

Elapsed milliseconds include the three setup turns and exclude discovery and independent grading. Counts of model calls and subsequent commands exclude scripted actions. Tokens include cached input. The 30-step limit belongs to the fixture. Totals include failures and the tool-free summary after budget exhaustion. The original and first reminder alternated order. The shorter reminder ran afterwards, so this is a development sample.

| Project | Original ms | First reminder ms | Short reminder ms |
| --- | ---: | ---: | ---: |
| Repeated values in order of first appearance | 50885 | 27487 | 15960 |
| Floor division | 28920 | 9989 | 8038 |
| Minimum rooms | 15111 | 21336 | 8208 |
| Strict valleys | 9332 | 16767 | 14364 |
| Adjacent runs including zero | 24735 | 10204 | 11483 |
| Distance to previous occurrence | 9025 | 14591 | 14155 |
| Total | 138008 | 100374 | 72208 |
| Model calls | 75 | 46 | 35 |
| Total tokens | 367893 | 189582 | 134657 |
| Generated tokens | 19093 | 14422 | 12378 |
| Commands | 61 | 30 | 21 |
| Commands with nonzero status | 12 | 6 | 4 |
| Tracebacks with zero exit after setup | 8 | 4 | 2 |
| Implementations | 6/6 | 6/6 | 6/6 |
| Implementations with required delivery | 5/6 | 5/6 | 6/6 |

On repeated values the original worker reached the fixture limit after repairing the function. One attempted shell write was denied by the restricted test environment. The first reminder missed the exact reply on minimum rooms by including extra fields. The short reminder covers final format and used fewer calls overall. It still took longer on strict valleys and distances. It did not eliminate all conflicting results. All six runs with the short reminder eventually passed further checks without a traceback. The final detector narrows the accepted interpreter options and ignores truncated output.

## Four held-out continuations

The final source used four more seeded problems with no changes to the hint or grading. The start order was balanced. The lower median and positive runs implementations contained defects. The tied extremes and first missing positive assertions were wrong.

| Project | Original ms / calls | Changed ms / calls |
| --- | ---: | ---: |
| Positions of tied extremes | 17042 / 8 | 9921 / 5 |
| Lower median | 12391 / 7 | 7527 / 5 |
| Strictly positive runs | 25865 / 13 | 11752 / 6 |
| First missing positive | 6380 / 4 | 7900 / 6 |
| Total | 61678 / 32 | 37100 / 22 |
| Total tokens | 128077 | 77566 |
| Generated tokens | 8814 | 5411 |
| Verified implementation and report | 3/4 | 4/4 |

All eight implementations passed the independent checks. The original worker added unrequested fields to its lower median reply. Each changed run received one reminder. After the staged command, the original generated seven commands with a traceback and successful exit. The changed arm generated none but had three commands with a nonzero exit. The original had none with a nonzero exit. The changed arm took longer on first missing positive. This comparison measures recovery from a known conflict, not general task speed.

## Fresh end-to-end projects

The short reminder was also tested from scratch against the unchanged worker and the reference CLI. The three arms rotated starting positions. Each had a separate workspace and one attempt per task. No steps were scripted here. Elapsed time includes runtime discovery and excludes the independent grader. Some runs overlapped the native race suite. The fixture cap and one sample per cell limit the conclusions.

| Project | Original ms / steps | Changed ms / steps | Reference ms / steps |
| --- | ---: | ---: | ---: |
| Shortest slice containing all materials | 46875 / 16 | 104520 / 30 | 73192 / 16 |
| Lexicographically first dependency order | 24043 / 10 | 91637 / 30 | 17950 / 5 |
| Frame levels with minimum total change | 38613 / 13 | 26333 / 10 | 16683 / 4 |
| Total | 109531 / 39 | 222490 / 70 | 107825 / 25 |
| Total tokens | 197450 | 680320 | 395737 |
| Generated tokens | 20873 | 46643 | 20518 |
| Verified implementation and report | 3/3 | 2/3 | 3/3 |

The worker in the changed arm completed the slice task at the limit. Its two reminders led to short diagnostics, but it generated nine commands with tracebacks and a zero exit. It repeatedly expected a JSON array of two indices to contain the original material names. It also checked an unrelated serialization example with the wrong whitespace expectation. The original worker made two similar compound checks and recovered sooner. The changed worker spent 19389 generated tokens on command turns for this task alone.

Neither of the other two projects triggered the new behavior. The changed arm exhausted its 30 steps on dependency order, then made a tool-free summary call counted in time and tokens. The model had reset a node's outgoing list when the node acquired its first incoming edge. The input B to C followed by A to B produced an empty result. The same edges in forward order passed. In a separate in-memory control, preserving the existing list instead of clearing it passed both orders and all 220 examples. That control does not count as a pass for the worker. A scratch write outside the project was denied. The faster level assignment likewise cannot be attributed to the reminder.

Each implementation also faced five additional checks per task. These included 20000 materials, 4000 names with 19995 edges and 1500 frames. All passed those checks, including the flawed ordering function. Reverse input order exposed a defect that scale alone missed.

The broader sample missed both time and quality targets. The next experiment should distinguish a faulty expectation from a real implementation defect using a minimal counterexample. Check whether the model actually changes its verification strategy after observing the same failing assertion on successive turns. Preserve the original script and output, keep the grader independent and never replay a command automatically.

## Verification

The focused reminder test failed against the original source. Four repeats of the targeted race tests passed with the change. A shell fixture confirmed the original zero exit and raw traceback in the journal, with advice only in feedback to the model. A read-only replay matched 30 of 392 earlier shell results before applying the per-edit limit. The full native macOS check passed in 12 min 46 s, including vet and the race suite. The package tests compiled for macOS arm64 and amd64, Linux amd64 and Windows amd64. This only verifies compilation on non-native targets. No installation or release.
