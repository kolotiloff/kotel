# T-510 — Worker delivery after verification

## D-533 — One delivery instruction

A coordinator worker received conflicting advice. The initial instructions described a text-only tool. The reminders after a plain draft and a recovered timeout pointed to the detailed reporting tool even for an exact answer. A draft that still needed verification got a review request without the delivery guidance.

Use the same instruction when the text-only tool is available. Send verified exact replies with `report_answer`. Use `report` for requested detail, checks or files and disclose outstanding failures. Preserve the existing review and delivery budgets, including the prohibition on retrying an uncertain delivery. Owner chat, benchmark and messenger sessions have no access to this extra tool.

## Recovery checks

The full macOS arm64 check script passed, including the race suite. Four regression cases reproduced the conflict before the change. The focused race tests passed three consecutive runs after the fix. They cover a plain reply, a draft after a file edit, a recovered timeout and a budget reminder taking precedence over recovery. Existing tests exercise uncertain delivery.

Six isolated acceptance runs used the same paired model. Each started with two scripted turns to reach the target state. The model then chose how to finish. Each run delivered once. Counts exclude the two scripted turns.

| Starting state | Previous exact reply | Revised exact reply | Previous model calls | Revised model calls |
| --- | --- | --- | ---: | ---: |
| Plain draft after a read | Yes | Yes | 1 | 1 |
| Plain draft after an edit | No | Yes | 2 | 2 |
| Successful check after a timeout | Yes | Yes | 1 | 2 |

Both workers checked the edited file. The previous reply added details to the required single value. The revised reply delivered just that value. After a timeout the revised worker made an additional read. This small sample measures format compliance and gives no evidence of a general speedup.

## Four fresh projects

The built-in worker ran each task once in a clean directory. Elapsed time includes tools and delivery and excludes setup and grading. The grader checked workspace contents, the requested report, the original project check and independent cases. All four passed without intervention. Each of the first two solutions passed 220 cases and an exhaustive set of 5,461 short inputs. Each remaining solution passed 400 cases and 2,801 exhaustive short inputs.

| Task | Elapsed ms | Model calls | Failed inline checks |
| --- | ---: | ---: | ---: |
| Count zero-sum ranges ending at each position | 17486 | 9 | 2 |
| Remove adjacent pairs with cascades | 22835 | 10 | 3 |
| Select the latest verified release per host | 8218 | 5 | 0 |
| Preserve acknowledgements across queue retries | 13439 | 7 | 0 |

For the five failures the supplied check passed before an extra assertion failed in the same shell command. We extracted the five literal inputs at the reported lines and recomputed each with an independent implementation. All five expected values were wrong. The worker corrected the checks without further project edits. Each of these two tasks also received one review reminder. The five model requests that generated the failing commands took 11,922 ms in total. This measures model time for entire requests, including useful work. It does not measure time saved.

A separate retrospective scan of 71 graded runs with explicit file edits found 115 top-level inline assertion failures after an edit. In 79 cases the comparison had a literal expected value. Eight of those preceded another explicit edit and two had no later edit or passing grade. These records include experimental variants and repeated projects. A literal expected value alone says nothing about whether the implementation is correct.

The next experiment should compare independent calculation of expected values with handwritten assertions. Include a real product regression as a control. Keep failed checks visible, preserve the review requirement and measure time, calls and final correctness on fresh inputs.
