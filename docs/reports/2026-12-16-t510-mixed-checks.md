# T-510 — Mixed command results and the cost of verification

## Acceptance setup

Private tests on 2026-12-16 with the same macOS worker, paired Windows model host, 262144-token context and installed background clients on 341. The workers used separate workspaces and a source build, with a 30-step and 210-second allowance per exercise. No changes to the installed clients or their limits. Every run started from the original task. The first eight projects used `c037f057` as baseline. The final two used the updated review tracker. One observation per runner per project. Run order varied. The base and reference paths used the same inference endpoint.

The [previous grading protocol](2026-12-16-t510-diagnostics.md#scope) covered delivery, the final file set, independent checks on 402 cases, invalid arguments, preserving data and one delegated call in the renderer. Built-in shell operations had the additional private read restrictions described in that report. File edits still used the ordinary project tools. We audited file targets, denied operations and command results. The external runner used its own workspace controls. We cannot reconstruct every intermediate external write.

We added two more 100000-row tests per project to the first large case and checked the grader using correct and broken controls. We also compared the selector to a simple independent implementation on **every** sequence of length 0 through 7 over three integers or 0 through 5 over six keyed events, with four parameter choices. That gives 13120 or 37324 additional cases per implementation. We checked the algorithms separately for linear time. Passing a wall-clock threshold alone missed a complexity violation.

All time cells show elapsed milliseconds / generation requests. Totals include misses. Total tokens include cached input. The alternative in each group is a private experiment. The experiments are different and their totals should stay separate.

## First four projects

We changed the general guidance to request a small example with expected and actual values and preservation of failure status when combining checks.

| Exercise | Built-in | Alternative | Reference |
| --- | ---: | ---: | ---: |
| Earliest minimum index per window | 31993 / 13 | 20978 / 8 | 25028 / 6 |
| Closest equal value within range | 25185 / 12 | 40209 / 21 | 22835 / 6 |
| Earliest complementary index | 33858 / 12 | 24578 / 11 | 26098 / 7 |
| Sliding maximum per key | 29271 / 13 | 26545 / 10 | 48848 / 9 |
| All | 120307 / 50 | 112310 / 50 | 122809 / 28 |
| Total tokens | 240007 | 243409 | 389894 |
| Generated tokens | 24567 | 21135 | 23652 |
| Strict passes | 4/4 | 4/4 | 4/4 |

The alternative had eight nonzero command results and six zero exits with earlier tracebacks. The original had fourteen nonzero results and no such zero exits. Long commands of at least 500 characters increased from 17 to 21. The original was quicker than the reference in aggregate but won only one case. Reject this change. It failed to reduce calls and made check failures less visible in the exit codes.

## Second four projects

The other experiment added guidance to the Unix command description to chain checks with `&&` and compare small inputs against an independent implementation before testing scale. The general prompt remained unchanged.

| Exercise | Built-in | Alternative | Reference |
| --- | ---: | ---: | ---: |
| Divisible suffix counts | 15210 / 6 | 10547 / 5 | 13738 / 4 |
| Delete groups of equal values | 36459 / 11 | 57582 / 15 | 63393 / 11 |
| Batches per key | 35325 / 13 | 16807 / 9 | 18127 / 6 |
| Closest earlier smaller value | 29241 / 8 | 11968 / 5 | 69149 / 14 |
| All | 116235 / 38 | 96904 / 34 | 164407 / 35 |
| Total tokens | 176089 | 162163 | 588153 |
| Generated tokens | 25700 | 20804 | 34719 |
| Initial passes | 4/4 | 4/4 | 4/4 |
| Strict passes | 3/4 | 3/4 | 4/4 |

The alternative reduced long commands from 16 to 13 and nonzero exits from ten to eight. One zero exit with an earlier traceback at baseline, none in the experiment. Two different violations on the deletion exercise rule out a quality claim.

- **Baseline complexity.** A slice of the last k retained elements copied k entries on every iteration once the stack was full. On increasing input with k = n/2, a counting list observed 1001000, 4002000, 16004000 and 64008000 copied entries for 2000, 4000, 8000 and 16000 rows. All four outputs were correct. This is quadratic. Timing the much larger case without a counter still passed the original timeout.
- **Alternative correctness.** The model reconstructed original positions from a group's starting offset and length. After deleting intervening values the surviving positions can have gaps. With `[-1, 0, 0, 0, -1]` and k = 3, it returned indices 0 and 1 instead of 0 and 4. The independent checker found 168 misses in 13120 inputs. The reference preserved each original index and passed.

Neither experiment is part of the source change. A faster total does not make up for an unmet requirement.

## D-518 — What a successful shell exit can establish

The earlier rolling-average trial had a project test followed by an echo of the exit code. The shell exited successfully even though the test failed. Splitting on every `&&` also credited examples embedded in quoted text. After an edit, the built-in review now accepts a successful simple command or an unambiguous chain joined by `&&` as possible evidence. A pipeline, fallback, background operation or uncertain sequence leaves the bounded review reminder available. Quoted arguments and a final simple inline script are handled separately. The tracker still retains failures by command and literal input under D-474. It never runs a command, changes its result or classifies a printed traceback as a failed exit.

Eleven regression cases failed against the earlier tracker. The new cases cover quoted data, pipelines, fallback commands, redirection, terminal inline scripts and an earlier failure followed by an ambiguous zero exit. Eight separate local shell exercises confirmed original outputs and statuses alongside the expected review state.

Offline replay used 483 recorded command results with a zero exit from synthetic projects, including experiments. We ran only the recognition logic. Of these results, 66 contained a traceback. The old tracker credited 207 commands, four with a traceback. The new tracker credited 199, none with a traceback. The other four removed credits had no traceback. They included a test followed by an unrelated fallback, which can require clarification even if the check passed. This is a conservative heuristic, not a shell interpreter. A bounded reminder can add work. The replay does not measure that cost.

## Fresh queue exercises with D-518

The same review change was present in both built-in variants. The alternative retained the second experimental tool description for these two trials only. The local race suite was running concurrently.

| Exercise | Built-in | Alternative | Reference |
| --- | ---: | ---: | ---: |
| Fair dispatch across customers | 94476 / 30 | 27875 / 11 | 49338 / 11 |
| Bounded queues with a reset signal | 19536 / 10 | 20224 / 10 | 21585 / 5 |
| All | 114012 / 40 | 48099 / 21 | 70923 / 16 |
| Total tokens | 275887 | 89117 | 248842 |
| Generated tokens | 23758 | 9211 | 12870 |
| Strict passes | 2/2 | 2/2 | 2/2 |

For dispatch the standard runner produced eleven distinct versions of the selector. Rechecking each against the final renderer and original 402 cases found that only the last version passed. The worker delivered at step 30. It used no extra steps. The command description experiment saved time here, but the deletion error above remains and two zero exits still contained tracebacks. Do not infer that the new review logic sped up dispatch. There was no paired comparison of this task before and after D-518.

## Overall findings

| Path | Strict passes | All ms | All calls | Total tokens | Generated | Nine shared passes, ms | Shared calls |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Built-in | 9/10 | 350554 | 128 | 691983 | 74025 | 314095 | 117 |
| Reference | 10/10 | 358139 | 79 | 1226889 | 71241 | 294746 | 68 |

These are descriptive totals spanning two source revisions, excluding the alternative prompts. Faster time across all attempts conceals a quality miss. Among shared successes the standard runner took 19349 ms longer. The next work should focus on choosing a simple data structure, verifying retained indices across gaps, and checking how much work an operation performs on adversarial inputs. Keep exhaustive small-input checks and count repeated operations when an implementation can pass the timeout despite a complexity violation.

## Where the built-in runner spent time

The ten standard runs reported **145065 ms** to first streamed content across 128 requests (41% of elapsed time). This client-side measurement includes inference and transport. It cannot isolate broker delays. Non-overlapping command start/end intervals totaled **8781 ms** (2.5%). Steps labeled as shell commands accounted for 43303 of 74025 generated tokens, including deliberation and any other calls in the same turn. Reducing the number of times the model generates long checks is worth testing. Speeding up tool execution alone could not recover the 19349 ms gap on shared passes.

Dispatch alone took 45138 ms longer than the reference. Excluding it, the other eight shared passes took 219619 ms against 245408 ms. In dispatch:

- The first implementation drained each customer before advancing. A later version removed a drained customer by swapping in the last one. That broke ordering even though the supplied example passed.
- Four whole-file writes at steps 16, 17, 19 and 20 accounted for 10330 of 20575 generated tokens. Two consecutive linked-list versions omitted enqueuing the input indices. Switching to retaining nonempty queues after each round worked once the runner guarded against indexing the newly empty list.
- After the last fix one generated test still expected job IDs instead of row indices. Only the test needed a correction. Keep the distinction between a project failure and an incorrect expectation in a temporary check.

For a separate experiment, measure whether a short failing example and a simple order-preserving strategy reduce repeated rewrites on unseen projects. Check the unchanged external grading criteria first. Do not hard-code a queue solution, skip project tests or infer a speedup from the timing split.

## Verification

The full local check script passed on macOS arm64 with Go 1.27.5 including native race tests. The focused review, progress and command-failure tests also passed on Go 1.22.2 with external linking because this Mac rejected the older internally linked test binary. The Windows test binary cross-compiled but was not executed locally. This change is in source only. No client update or public release.
