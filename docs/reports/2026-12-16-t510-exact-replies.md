# T-510 — Delivery of exact answers after project checks

## Scope

Follow-up to the [answer-only experiment](2026-12-16-t510-disposition.md#answer-only-tool-experiment). Base revision 3823cc70. The [same private setup](2026-12-16-t510-mixed-checks.md#acceptance-setup) used macOS for the harnesses and paired inference on Windows. Both installed clients stayed on private 341, context 262144. The driver checked availability before each run. Each variant had a separate folder and one attempt per project. Timings include failed runs and exclude the outer grader. Some runs overlapped local checks. Totals include cached input. Steps count model calls within the task budget. The run that exhausted its budget also generated a separate tool-free summary. One observation per arm is insufficient to infer a general speed ranking.

For each Python project, independent controls checked the grader against good and bad implementations. The initial functional gate used 220 examples, checked input preservation, required one call from the renderer to the implementation, checked compact Unicode JSON and verified that the supplied test was unchanged. A full pass also requires the requested output after composing the report, exactly one delivery and a successful driver exit. The final file list alone cannot establish every intermediate action.

## Separate text-only report

The experiment gives the model a choice between an ordinary report and a text-only one. During review the original choice remains visible and a reminder says to preserve the requested format after verification. The worker can change its mind, perform checks and disclose failures. It must still deliver an explicit report or question. There is no keyword matching, silent removal of fields or automatic forwarding of an earlier draft.

In the first trial, a private adapter remembered the choice for subsequent model requests and passed the draft to ordinary report validation. Runtime discovery preceded the timer on both sides. Four projects asked for an exact reply after verification. Two required separate fields naming the changed files and the test.

| Six fresh projects | Original | Experiment |
| --- | ---: | ---: |
| Implementations | 6/6 | 6/6 |
| Exact answers | 0/4 | 2/4 |
| Requested fields | 2/2 | 2/2 |
| Elapsed ms | 82115 | 71849 |
| Calls | 50 | 43 |
| Total tokens | 179966 | 138168 |
| Generated tokens | 13863 | 11400 |

The experiment succeeded on floor means and the top two values per key. It missed the exact Russian word for maximum rises and the English word for first nonzero values. Both arms passed the explicit field checks for returning keys and distinct values. Both successful exact drafts used the new choice directly. These runs alone did not exercise the second choice after review.

The second trial exposed the option directly in the built-in worker. The grading rules were identical except that the two descriptive replies required both file names and the test name anywhere in the report, allowing comparison with a reference CLI. Runtime discovery was inside the driver timing. Each cell gives elapsed milliseconds and calls.

| Project | Original | Changed | Reference |
| --- | ---: | ---: | ---: |
| Signed subtitle times | 19568 / 11 | 22000 / 10 | 29235 / 10 |
| Normalize and deduplicate labels | 8254 / 5 | 16510 / 9 | 22232 / 8 |
| Maximal ID ranges | 8401 / 5 | 7918 / 5 | 7592 / 3 |
| Escaped field delimiters | 16021 / 8 | 10186 / 6 | 11728 / 4 |
| Total | 52244 / 29 | 56614 / 30 | 70787 / 25 |
| Total tokens | 95295 | 105361 | 295347 |
| Generated tokens | 8462 | 9246 | 9947 |
| Full passes | 2/4 | 3/4 | 4/4 |

All arms passed the original functional checks and 590 additional examples per arm. These included large time offsets, Unicode variants, enumeration of short escape sequences and all subsets of seven adjacent IDs. The changed worker fixed the ID range answer. Both built-in arms included extra lines on the time conversion project. The reference completed more tasks correctly and used fewer calls in this set.

## Rejected alternatives

Ten private histories supplied the messages immediately before the last report. Four menus or reminders produced one proposal each. No action was executed. Six histories required exact answers, two requested named files and two required specific fields. Using the existing tool gave one exact proposal, adding a format example to its description gave zero, appending guidance to the final tool response gave zero and grouping the additional fields under an optional object gave four. One grouped proposal mixed flat and nested fields. Another used only legacy fields. A proposal alone cannot prove valid delivery.

A separate pilot tested grouped fields through delivery on six more projects. The original and grouped arms passed 0/4 and 1/4 exact requests. Both delivered both requested field sets. The original failed one functional check by ordering keys by their first odd value instead of their first occurrence. Full scores were 1/6 and 3/6. Total time was 116618 vs 91724 ms, with 59 vs 47 calls. Three successful shell exits in the grouped arm contained a traceback compared with one in the original. Grouping would add a second way to encode files, checks and attachments. It remains outside the product.

## Six further projects

The private driver rotated all six orders of the three arms. It collected the reference command event counts without saving the commands in the UI. All 18 implementations passed the independent functional checks. They also passed 1022 new examples per arm, including 511 short runs of two keys, 216 small lists of tags, 256 combinations of scores, and boundaries for large offsets, columns and versions. These are implementation checks, distinct from a model's own claims about its tests.

| Project | Original ms / calls | Changed ms / calls | Reference ms / calls |
| --- | ---: | ---: | ---: |
| Spreadsheet columns | 12941 / 7 | 16504 / 11 | 16136 / 6 |
| Adjacent key runs | 8595 / 6 | 10279 / 6 | 11871 / 4 |
| Tile coordinates | 7771 / 5 | 15730 / 10 | 13539 / 5 |
| Numeric version sort | 18401 / 11 | 27729 / 10 | 15042 / 5 |
| Tag lookup | 6937 / 5 | 16287 / 9 | 11854 / 5 |
| Dense ranking | 20105 / 11 | 32008 / 13 | 31913 / 10 |
| Total | 74750 / 45 | 118537 / 59 | 100355 / 35 |
| Total tokens | 139800 | 219397 | 396555 |
| Generated tokens | 10707 | 19280 | 12183 |
| Implementation and composed reply | 3/6 | 5/6 | 6/6 |

On spreadsheet columns the worker chose the text-only tool twice, before and after verification feedback. Only the final answer reached the recipient. On tag lookup it used the tool once. On tile coordinates the model put the requested Russian word in an ordinary report and included extra lines. All three arms named the requested files and test on the three descriptive tasks.

The changed worker was slower than its baseline on all six projects. It spent 13681 generated tokens on command turns vs 6543 at baseline. Eleven of its commands failed vs six at baseline. Requests generating those eleven commands took about 33 seconds before the commands ran. The reference had ten unsuccessful shell events across 29 commands. Command events do not prove what every assertion checked. Connection setup accounted for 24.8 seconds on the changed path vs 18.1 at baseline and 14.7 on the reference. These times are already included. Work on failed generated checks and redundant turns before drawing conclusions about parity.

The private audit found an attempted directory change outside the supplied workspace in the original dense ranking run. Its check failed there and later passed in the workspace. Count this as a scope miss even though implementation and report passed. The changed worker's tag lookup verification had a malformed expected value for a quoted string. It inspected the escaped result and repeated the supplied test but did not rerun the whole extra assertion script successfully. The table scores final artifacts and delivery only. It does not establish equally thorough self-verification.

## Two more difficult projects

The first full native check found that the new prompt had dropped an explicit requirement about using just the text field. Restored that wording for workers and left the existing assertion intact. The next two projects used this revised instruction. Each worker was given a fresh workspace, the same supplied check and a 210-second driver deadline. The private built-in fixture limits a trial to 30 steps. This is not the product default.

| Project | Original ms / steps | Changed ms / steps | Reference ms / steps |
| --- | ---: | ---: | ---: |
| Weighted shot scheduling | 172662 / 25 | 158123 / 30 | 39813 / 5 |
| Directed dependency cycles | 21691 / 8 | 35091 / 16 | 16526 / 5 |
| Total | 194353 / 33 | 193214 / 46 | 56339 / 10 |
| Total tokens | 245005 | 516319 | 134128 |
| Generated tokens | 45919 | 46831 | 10252 |
| Correct implementations | 1/2 | 2/2 | 2/2 |
| Implementation and composed reply | 0/2 | 1/2 | 2/2 |

The scheduling project required maximizing the score of disjoint half-open intervals, breaking ties by number of shots and then by original indices in chronological order. An independent enumerator checked small cases. Seven additional checks included 200 rows and a negative starting time. The original worker delivered a report but skipped negative starts. A single shot from −1 to 0 worth five points reproduced the issue. The changed worker passed the functional and additional checks but reached the fixture limit without a report. Its 30 steps were followed by one tool-free summary (2937 generated tokens). Time and tokens include this call. The summary could not deliver the required report. The worker spent many turns debugging its own verification. One assertion expected a zero-value shot to win against the empty schedule despite the tie-break. Other checks disagreed on the score of the same schedule.

The dependency project required all and only the names on directed cycles. Six additional checks included 2500 names, up to 5000 edges and a path between two cycles. All implementations passed. Only the original worker added unrequested report fields. The changed worker used the text-only tool and delivered one exact answer.

## Next bottleneck

Across 92 isolated built-in project runs in this study and the [preceding study](2026-12-16-t510-disposition.md), 31 of 392 shell results had both exit zero and a Python traceback. All 31 had a later command on a separate line at the end of the same script running the supplied test. Another 17 commands ended in the same test without that symptom. Sixteen of those 31 cases occurred on the changed path in the two difficult projects. These numbers are clustered observations. They do not estimate a user-wide failure rate.

All 31 tracebacks reached the model in full. The problem is interpreting the result and choosing a useful next check. Of the 31, 29 contained an assertion error and 28 were followed by another command turn. In the two harder projects the changed worker generated 22122 tokens on the 16 affected turns. About 71.5 seconds elapsed between the preceding tool messages and those model responses, compared with 3.9 seconds between command intent and result. These intervals include overhead. They cannot all be recovered by skipping redundant work.

Keep the raw shell result. A later successful check cannot establish that the earlier assertion passed. Test a focused response to repeated contradictory results. Compare with independent expected answers, negative controls for printed examples, and ordinary successes. Do not rerun submissions after an uncertain outcome, rewrite commands or bypass self-review. Speed and full task parity are still open.

## Isolating the first failing check

For each of the 12 affected histories, a private probe stopped at the first successful exit with a traceback. It sampled one continuation with the existing tool result and another with a reminder to isolate the first failure, derive the expectation independently and verify the fix. The order alternated. Neither proposed action was executed.

| Next proposal | Original | Reminder |
| --- | ---: | ---: |
| Command proposals | 11 | 12 |
| Reports | 1 | 0 |
| Commands of at most 500 characters | 2 | 10 |
| Commands ending with another separate invocation of the supplied test | 7 | 0 |
| Generated tokens | 7720 | 5520 |

The proposed scheduling check became a 264-character diagnostic instead of a 3104-character script. It now expected the empty schedule for a zero-score shot. Shorter commands alone cannot prove correctness. On one cycle history the proposal tested 20000 nodes for a 2500-node requirement.

A private detector matched 30 of 392 command results before applying any per-run limit. It looked for a Python inline script followed by a test, a successful shell exit and a traceback with a standard-input frame. Controls included ordinary output, failed exits, a standalone script, a printed example and an incomplete traceback. Printed output can imitate any marker. This is a test of when to offer advice, never an override of the observed command status.

## Two fresh projects with a private reminder

The baseline here includes the revised text-only option. A private variant could show the reminder once between edits, subject to existing warnings. Neither variant run actually triggered it. Differences in time between the built-in runs cannot be attributed to the reminder.

| Project | Baseline ms / steps | Private variant ms / steps | Reference ms / steps |
| --- | ---: | ---: | ---: |
| Frame selection with minimum spacing | 59582 / 17 | 30438 / 7 | 55326 / 10 |
| Peak simultaneous distinct actors | 24192 / 9 | 21518 / 10 | 53878 / 8 |
| Total | 83774 / 26 | 51956 / 17 | 109204 / 18 |
| Total tokens | 129867 | 72489 | 315224 |
| Generated tokens | 14391 | 11262 | 23401 |

All six runs delivered the required reports and passed 220 examples each. All arms passed seven additional frame checks including 1500 frames. All passed five more actor checks. All exceeded the independent nine-second limit on the sixth actor check, with 20000 distinct actors starting in order and sharing a common end time. Each solution sorted the growing set on every new peak. A separate control recorded only the peak time during the sweep and collected the names once afterwards. It passed the same large check in 0.23 seconds. Count only one fully verified task per arm. The reminder remains experimental. Assess it on controlled continuations and include worst-case input shapes in future quality checks.

## Verification

The worker regression failed on the original implementation. Focused tests cover tool availability, invalid drafts, review history, switching to a normal report when a check remains unresolved and a transport failure after submission. Two independent store fixtures confirmed one accepted report and rejection of subsequent delivery with the same closed receipt. One started with a plain answer, the other with a disallowed extra field on the text-only draft. The local agent package passed its race suite after the wording correction. The full native macOS check passed, including vet and race tests. Package test binaries compiled for macOS arm64 and amd64, Windows amd64 and Linux amd64. Cross-compilation did not exercise those systems. No installation or release.
