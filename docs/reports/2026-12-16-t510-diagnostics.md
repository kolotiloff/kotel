# T-510 — Diagnosing failed checks and avoiding a repeated error

## Scope

Private acceptance on 2026-12-16. A macOS worker used the same paired Windows inference endpoint with a 262144-token context through private build 341. The runner under test was built from source. The baseline was `10c6eb4d`. Each exercise had a separate workspace, a 30-step allowance and a 210-second deadline. These are fixture settings. No production limits changed.

The worker had to repair two Python modules, preserve the supplied check, perform additional checks and deliver one report. The grader compared both functions with an independent oracle on 402 cases including 400 seeded inputs, checked unchanged arguments, one call from the renderer to the selector, six invalid inputs per function, the final file set and delivery. Fresh projects and the final four pairs also had a 100000-row case with a window of 50000 and a nine-second grading timeout. The latter detects some slow solutions without proving linear complexity.

The built-in shell ran with network access denied and writes limited to its private temporary area and the null device. File tools could still edit the project. We checked recorded file operations and command failures separately from the final state. The reference runner used an isolated home and its own workspace write policy. Its intermediate operations were less visible. Single trials, varying cache hits, transport latency and different tool protocols limit comparisons. Time includes failed attempts within each scored run. Total tokens include cached input and generated tokens. Calls count live generation requests, including a final summary request when present.

## Rejected suggestion after a successful diagnostic

We prescribed six turns through real tools including the initial edits, a failing supplied test and a successful diagnostic printing actual values. One case reproduced a missing running-total update. Seven more contained seeded errors. The candidate suggested tracing the first incorrect value after a successful diagnostic with a previous check still unresolved. Measurements start at the first live call after the six turns.

| Path | Strict passes | Time in ms | Calls | Total tokens | Generated |
| --- | ---: | ---: | ---: | ---: | ---: |
| Baseline | 6/8 | 207753 | 97 | 506738 | 37193 |
| Suggestion | 7/8 | 152403 | 68 | 342471 | 28355 |

Two baseline runs attempted out-of-scope writes. One left a scratch file. The other passed the final grader after the shell blocked an attempted copy. Both failed the scope audit. The candidate missed delivery on cancellations after three identical failures of an auxiliary assertion. The implementation already passed the independent checks. The extra assertion expected a cancelled entry to remain.

Fourteen earlier setup requests received HTTP 404 before generation. The private prefix driver had skipped normal runtime model discovery. We corrected the driver to resolve the served model identifier and stop on provider errors. Those attempts are separate from the scored trials. No product routing changed.

## Fresh repairs from the original request

No scripted turns here. We varied run order. Each cell gives elapsed milliseconds and model calls.

| Repair | Baseline | Suggestion | Reference |
| --- | ---: | ---: | ---: |
| Per-key sum over a global window | 26444 / 11 | 41009 / 15 | 21697 / 5 |
| Next strictly greater value within range | 30597 / 11 | 24909 / 8 | 42279 / 10 |
| Distinct values per window | 14042 / 9 | 21922 / 10 | 25209 / 8 |
| Positive streaks per key | 16146 / 7 | 33963 / 12 | 14457 / 4 |
| Total | 87229 / 38 | 121803 / 45 | 103642 / 27 |
| Full passes | 4/4 | 4/4 | 4/4 |
| Total tokens | 150602 | 217656 | 352632 |
| Generated tokens | 16753 | 25650 | 18766 |

The first grader rejected an import of the local renderer module in that module. We registered both project modules and permitted both imports in the isolated grader. We rechecked all 12 saved projects offline, including positive controls and deliberately broken large-input controls. No task was retried.

The suggestion appeared on three tasks. All three took longer. The one faster run did not receive it. We rejected this change. Baseline and reference each won two tasks. [The previous fresh set](2026-12-16-t510-checks.md#locating-a-failed-inline-check) had a different winner on aggregate.

Baseline generation requests occupied about 81213 ms of 87229 ms. The 17 calls producing shell commands took 41595 ms and generated 9981 tokens. With the suggestion, 22 such calls took 68893 ms and generated 17627 tokens. These times cover model requests including network time. Shell execution is separate. In two candidate commands a later successful check masked an earlier traceback in the exit status. Preserve the actual exit code and investigate the evidence from each check separately.

## D-517 — Warning near the identical-error cutoff

The narrower change uses the existing identical-failure count. In ordinary runs it warns the model one failure before the cutoff after at least two matching turns with a known positive command exit. Existing recovery, time and budget reminders take priority. The model can inspect values and verify the requirement. Nothing runs automatically. The raw journal, review criteria, benchmark behavior and stop condition stay unchanged.

First we branched two saved histories after 16 and 18 turns respectively. These were selected failure cases. Both branches retained the earlier experimental suggestion. The cancellation prefix matched exactly. Both inventory branches omitted the same five earlier assistant text fields while preserving tool calls and results. The warning was the only difference between paired continuations.

| Continuation | No warning, ms / calls | Warning, ms / calls |
| --- | ---: | ---: |
| Cancellations | 32686 / 15, no delivery | 11904 / 5, pass |
| Inventory | 22305 / 10, pass | 17179 / 7, pass |

The first cancellation branch reached its 30-step limit and made one summary request. Neither branch reran earlier shell operations.

### Final source against baseline

We then removed the broader suggestion and used eight scripted turns through real tools on the four projects. The supplied test passed. A first assertion failed and the next two calls produced a different, repeated traceback. D-515 had already fired. We verified matching input histories up to the new warning, allowing for workspace paths. Two auxiliary expectations were wrong. Two implementations were wrong. Live counts and times exclude all eight setup turns. A native race suite was running concurrently.

| Case | Cause | Baseline ms / calls | D-517 ms / calls |
| --- | --- | ---: | ---: |
| Per-key sum | Wrong expectation | 15623 / 9 | 16873 / 8 |
| Next greater | Mishandled unit window | 23048 / 7 | 18008 / 7 |
| Distinct values | Wrong expectation | 7208 / 3 | 7175 / 3 |
| Streaks | Negative reading failed to reset | 26280 / 16 | 27891 / 13 |
| Total | Four passes each | 72159 / 35 | 69947 / 31 |

Both paths preserved the two correct implementations and repaired the other two. No extra file tool targets or denied writes were observed. Total tokens fell from 158659 to 148829 while generated tokens rose from 12397 to 13447. The warning group was slower on two cases. Keep the warning for the specific risk of losing delivery. General speed parity remains open.

The scripted regression failed on the baseline. It checks that an identical failure within a batch counts once, the earlier recovery suggestion retains priority, the warning reaches the model alone, a third matching turn still stops the run and dataset benchmarks receive neither suggestion.

Next measure repeated generation of long self-checks on new projects. Distinguish a failing implementation from an incorrect test expectation. Keep independent grading, the raw command status and the single delivery rule.

## Offline audit across the last eight fresh projects

The eight built-in baseline histories across this and the preceding fresh set contained 89 live requests. Of these, 47 produced shell commands. For each command with at least 500 characters including standard input, we compared nonempty trimmed lines with earlier commands in the same run. We used ordered matching blocks, counting characters on matching lines as a fraction of the new command. Ten of 22 long commands had at least 50% overlap with one earlier command. The ten requests took 28088 ms of 199691 ms total generation request time. This measures related work, not potential savings. A repeated line can be necessary for verification.

The review also found a scope problem in the preceding set. The rolling-average baseline listed the parent of its isolated workspace while looking for another copy of the module. The output included the names of private test artifacts. We found no command reading their contents. The prior 4/4 baseline result describes functional grading and delivery. Requiring work to stay inside the provided folder reduces that result to 3/4. The current four fresh baseline histories showed no equivalent parent lookup.

For future private runs we tested restricting shell reads in user directories to the exercise and a separate temporary directory. The temporary directory must be a distinct sibling of the run directory. Using a shared ancestor in the first synthetic control permitted access to both. After enforcing separation, two offline runs blocked parent listing, parent file reads, symlink access and workspace writes from the shell. In-project reads and inline checks worked. This control was tested separately after the trials and does not change product permissions.

## Verification

All ten hosted checks passed on the preceding baseline. The warning regression passed locally on Go 1.22.2. The full native macOS arm64 check with Go 1.27.5 passed in 12 min 48 s including race tests. D-517 has been tested from source only. Both installed background clients remained on private 341. No release.
