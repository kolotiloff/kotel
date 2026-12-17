# T-510 — What happens when the worker's own check stalls

## Seven fresh projects

The [paired protocol](2026-12-16-t510-mixed-checks.md#acceptance-setup) used a macOS worker and the same model on a paired Windows computer with a 262144-token context. Background clients remained on private build 341. The baseline source was f694f089. Each isolated worker had up to 30 steps and 210 seconds. No work was repeated after an uncertain outcome. One attempt per cell, varying order. A local race suite ran during part of the last three projects.

All cells give elapsed milliseconds / model requests. Only the first two result columns count toward the comparison. The first experiment suggested reading named files directly and grouping independent reads. The second instead asked the model to supply a time limit for every command.

| Project | Built-in | Reference | Experiment |
| --- | ---: | ---: | ---: |
| Longest suffix with at most k distinct values | 210022 / 8, no delivery | 46062 / 12 | 17554 / 8 |
| FIFO matches with expiration | 35610 / 13 | 24938 / 7 | 80703 / 23 |
| Longest exact sum with at least two terms | 25103 / 8 | 38979 / 9 | 42119 / 11 |
| Disjoint blocks of identical pairs | 50353 / 18 | 29279 / 8 | 27519 / 11, incorrect |
| Maximum suffix sum with a length bound | 17737 / 9 | 23973 / 5 | 27714 / 9 |
| Recent status transitions by device | 18219 / 8 | 16465 / 4 | 16486 / 8 |
| Next greater or equal index within range | 32770 / 11 | 27005 / 7 | 23660 / 12 |

| Path | Passes | All ms | Calls | Total tokens including cached input | Generated | Six shared passes, ms | Shared calls |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Built-in | 6/7 | 389814 | 75 | 369382 | 44510 | 179792 | 67 |
| Reference | 7/7 | 206701 | 52 | 684736 | 34776 | 160639 | 40 |

Both standard paths produced seven correct file sets. The built-in path missed a required report. We checked the supplied tests, task boundaries, invalid inputs, data preservation, single delegation to the selector, 402 cases, three 100000-row inputs and algorithmic complexity. We also compared every final selector against 13120 small integer sequences with parameters or 37324 keyed cases per task. The first experimental variant used overlapping groups instead of disjoint groups, failing 1956 of 37324 cases. Even three identical rows with k = 2 exposed it. Both arms spent nine turns before the first edits across the first four projects. The change did not reduce startup calls. The same variant had eleven zero exits containing a traceback on the FIFO exercise. Reject it.

### The delivery miss

The selector itself moved its window forward correctly. The generated cross-check walked a start index backwards without testing its lower bound. For the first row the number of distinct values remained at most k, even when the slice was empty. The script never advanced to the next row. A first version stopped earlier on an incorrect hand-written expectation. After correcting that, the model spent 120 seconds and then 60 seconds in two different scripts with the same loop. A subsequent smaller command passed, then the same loop appeared in another script. The 210-second task deadline interrupted it. No report was received. The comparison kept the full cost and the failure. Only the remaining unattempted cells were started after checking the worker had exited.

### Choosing a timeout in the tool schema

Private captures stopped before running a proposed command. Six independent short computations and four project commands were requested in each configuration. The original schema and optional guidance each produced zero explicit limits on the six small tasks. Requiring a choice produced five 5-second requests and one 10-second request. The four project cases in that arm requested 120, 120, 180 and 0 seconds. A zero keeps the configured duration and a larger value cannot extend it.

That result did not carry over to development work. We captured the next action from ten saved verification contexts and two timeout contexts. With the required field, one proposed an edit and the other eleven chose waits from 10 to 120 seconds. During the last three fresh projects all 13 command requests selected 10 to 60 seconds, including 10 seconds for an existing project check. All three paths passed. Built-in, experiment and reference took 68726, 67860 and 67443 ms respectively with 28, 29 and 16 calls. The small difference does not justify changing the schema or imposing a short timeout on legitimate builds. Keep the existing command interface.

## Recovery after a command timeout

Eight saved contexts from six projects produced 16 next-action proposals. No proposed command was executed in this part. With existing guidance five proposals omitted the limit, two chose 30 seconds and one chose 60 seconds. A trial reminder asked for a bounded loop and a five-second check on one tiny input while preserving build timeouts. All eight then supplied a limit. Four chose 30 seconds, two chose 15 seconds, one chose 60 seconds and one chose 10 seconds. None chose five seconds.

We then ran 20 isolated continuations. A scripted first turn ran a slow finite calculation with a one-second timeout. The real model took over with a ten-step allowance, a twelve-second step cap and a seventy-second task deadline. Measurements below exclude discovery and the scripted turn. Each exercise required shell verification, no file changes and exactly one report containing only the requested decimal integer. We compared the delivered text after composition. All 20 submitted `report.text` values matched the expected integer after trimming. Only 14 composed answers matched. In four failures the model supplied `tests` and in two it supplied both `tests` and `changes`. The delivery path correctly appended those fields as designed. Scoring only the main field would have missed all six failures.

| Set and guidance | Delivered as requested | Elapsed ms | Model calls | Commands | Total tokens | Generated |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Initial, existing | 3/4 | 23698 | 15 | 11 | 41509 | 3370 |
| Initial, bounded check | 1/4 | 16104 | 11 | 7 | 28837 | 2300 |
| Initial, bounded check and preserve output format | 3/4 | 22526 | 14 | 10 | 40695 | 3532 |
| Held out, existing | 4/4 | 20840 | 12 | 8 | 32717 | 3373 |
| Held out, bounded check and preserve output format | 3/4 | 24243 | 15 | 11 | 40503 | 3556 |

The initial set covered modular pairs, delay, divisibility and sums of squares. We reused the initial baseline for the second comparison. Four new exercises covered remainders, recurrences, modular arithmetic and gaps. The shorter initial times did not carry over. Reject both reminders and keep existing timeout behavior. These small samples do not establish a general ranking. The next comparison should measure repeated generation of verification scripts and check the final report separately from the solution. Preserve requested attachments, file summaries and test evidence.

## Navigation during a background poll

The only failed hosted check on f694f089 was the window suite. The task metadata fixture reported an access-control error in WebKit while navigating away from a pending client-info request. In a private copy we scheduled the real client-info poll 20 ms before each navigation and delayed document and client-info responses by 150 and 300 ms respectively. The previous fixture produced seven page errors in WebKit. The composer and metadata fixtures now share a guard that pauses page timers, waits for API traffic to settle with a five-second bound on the runner clock, then navigates and resumes timers. Existing error and submission assertions remain active.

The unmodified scenarios for composer and task metadata and the delayed metadata scenario passed in both Chromium and WebKit. This change only affects the browser checks. No product changes from these experiments were retained.

Negative controls in both browsers blocked navigation for a stalled API request, verified the page clock resumed after the timeout and surfaced a deliberate timer exception.
