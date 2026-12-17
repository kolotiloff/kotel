# T-510 — Time spent generating and running checks

## What changed

D-528 records an observed request duration in milliseconds and the endpoint's reported reasoning token count. The built-in worker times its HTTP call through decoding. The external monitor uses its existing upstream timer. Both measurements include network time, queueing and streaming. Per-step values survive a journal reload. Aggregates sum recorded calls, including usage on interrupted responses. Requests can overlap. Elapsed time for the entire task remains a separate measurement.

The optional count comes from completion or output token details. It is part of output, so total usage, context occupancy and throughput formulas remain unchanged. A missing, invalid or oversized count contributes nothing. Older records may have incomplete coverage. The change adds no reasoning text, new status messages, UI controls or new model requests.

## Method

Private macOS workers used the [paired setup](2026-12-16-t510-mixed-checks.md#acceptance-setup) with a Windows model host, build 341 at both ends and a 262144-token window. Each fresh workspace contained two Python modules to repair and an immutable supplied check. Workers had to run it, verify extra cases and deliver one report. One project per batch required a single exact word. Other reports had to name the files and the check. Final file checks included the permitted file set, untouched supplied test, input preservation, output order, compact JSON and one conversion call per render.

One attempt per cell. Order rotated by project. Before every start both participants had to be idle. A private 30-step ceiling and 210-second deadline applied. A separate test guard monitored only descendant Python checks for excessive memory or CPU. A guard intervention excludes an unaided pass even when the final files and report are valid. The guard is not an application limit. Native checks overlapped parts of the experiment. Times exclude discovery and independent grading. Tokens include cached input. The proxy observer kept numeric counts and timings without saving reasoning text.

## Current and historical request defaults

The earlier private driver constructed a snapshot directly. That selected medium effort for the built-in worker. Current app snapshots use the independent setting and omit the effort field by default. The first batch used 531c2f7b and confirmed the difference on all 88 requests. Use the current snapshot for comparisons. Keep the historical setting as a control only. No user setting changed.

| Project | Current ms / calls | Historical ms / calls | Reference CLI ms / calls |
| --- | ---: | ---: | ---: |
| Next higher sensor reading | 59478 / 13 assisted | 22781 / 8 | 30726 / 7 |
| Weighted priority intervals | 23653 / 10 | 18524 / 8 | 13571 / 4 |
| Valid single deletions | 45739 / 12 | 38978 / 13 | 75907 / 13 assisted |

All nine delivered one report and passed final file checks. Two generated Python checks in each assisted cell exceeded ten CPU seconds apiece. The current worker and reference each finished two of three unaided. Only priority intervals was an unaided pass for both. This sample cannot establish a benefit from forcing a reasoning setting.

The current worker spent 101834 of 128870 ms in proxy requests and 22788 ms executing commands, including the interrupted checks. It generated 21521 tokens, of which 8469 were reported as reasoning. On valid deletions one request took 9756 ms for 2680 output tokens including 2121 reasoning tokens. The historical configuration used 13758 output tokens, including 4392 reasoning tokens. The reference used 16011 output tokens, including 7632 reasoning tokens.

## Bounded verification experiment

The second batch enabled D-528. A private prompt variant asked for small independent comparisons, invariants on large inputs and the first mismatch on failure. It used the current snapshot, as did the unmodified prompt and reference.

| Project | Original ms / calls | Variant ms / calls | Reference CLI ms / calls |
| --- | ---: | ---: | ---: |
| Backward span | 45219 / 16 | 31931 / 11 | 40757 / 8 |
| Circular tag distance | 33396 / 14 | 36752 / 14 | 31750 / 8 |
| Odd interval coverage | 54808 / 13 | 53010 / 19 | 37979 / 9 |

| Worker | Unaided | Wall ms | Requests ms | Calls | Tokens | Output | Reasoning subset |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Original | 3/3 | 133423 | 125629 | 43 | 233635 | 27161 | 11698 |
| Variant | 3/3 | 121693 | 116428 | 44 | 242133 | 23803 | 8019 |
| Reference CLI | 3/3 | 110486 | 103479 | 25 | 348956 | 20730 | 10101 |

The original spent 78636 ms on calls proposing shell commands and 4405 ms executing those commands. Eleven of its 25 command results included assertion errors. The variant required 23 commands with eleven assertion errors. The total time improvement came mostly from one project. Connection setup through the proxy took about 22.3 s for the original versus 10.9 s for the reference. This is included in request time. No connection or retry policy changed.

## Short output experiment

The third batch suggested printing small results before asserting expected values. It also included the short-lived process cleanup change. No timeout or guard intervention was needed in these nine tasks.

| Project | Original ms / calls | Variant ms / calls | Reference CLI ms / calls |
| --- | ---: | ---: | ---: |
| Match job events in FIFO order | 32871 / 12 | 31812 / 12 | 20715 / 6 |
| Latest revision with deletion markers | 14384 / 8 | 10113 / 5, wrong report | 13831 / 4 |
| Per-account balances | 31513 / 10 | 27130 / 11 | 37047 / 9 |

| Worker | Unaided | Wall ms | Requests ms | Calls | Tokens | Output | Reasoning subset |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Original | 3/3 | 78768 | 73012 | 30 | 140002 | 15546 | 3946 |
| Variant | 2/3 | 69055 | 64208 | 28 | 119376 | 11479 | 2383 |
| Reference CLI | 3/3 | 71593 | 65077 | 19 | 233102 | 10810 | 3831 |

The faster revision variant sent the required word in the main field but added other fields. Grading the composed delivery caught this. Checking only the primary text or the files would have accepted it. Keep both prompt changes experimental.

## Independent checks and interpretation

All 27 final file sets passed 220 checks per project and five extra cases including large inputs. Independent exhaustive small domains added 1365, 1365, 3280, 3280, 3280, 1555, 1365, 3906 and 3906 inputs per implementation in table order. The first two batches used the original cancellation behavior. Only the last batch included the fallback in [D-529](2026-12-17-t510-child-timeout.md).

Across the six fresh projects with D-528 the original worker and reference each passed six unaided. The original used 373637 tokens against 582058 but needed 73 requests against 44 and 42707 generated tokens against 31540. It took 212191 ms against 182079 ms. Request time alone accounted for 198641 ms against 168556 ms. The original spent 125775 ms on calls proposing shell commands and 6380 ms in the commands. Nineteen of 41 command results included assertion errors. An assertion can fail because the check itself is wrong.

For all 189 calls in these two batches, paired output and reasoning token counts matched independent numeric observations. Each recorded step had a positive duration. Journal steps matched final snapshots. The monitor and proxy time different portions of the response, so the two clocks need not be identical. A separate local race test checked that both counters survived storage, forwarding and shared task updates in a fictional network. Prompt variants stayed in private test builds.

## Locating a failing assertion

Eight of the nine original workers had a captured failure pointing directly at a single-line assertion in a literal Python input block. Restore the first such checkpoint for each project in two new directories. Use previous tool observations and the files at the failure, without re-running the old commands. Keep the remaining step allowance, alternate order, and add one diagnostic only in the second arm. The diagnostic quotes the assertion identified by the traceback and asks the model to compare the observed result with the requirement and correct whichever side is wrong. These are controlled continuations. Their times exclude the shared prefix.

At the checkpoint, seven implementations already passed the independent checks. Only odd interval coverage failed. This distinction matters because editing correct code to satisfy an incorrect expectation can introduce a regression.

| Starting point | Original ms / calls | With location ms / calls |
| --- | ---: | ---: |
| Odd interval coverage | 73395 / 14 | 19517 / 6 |
| Backward span | 16794 / 5 | 11647 / 4 |
| Per-account balances | 37270 / 9 | 20768 / 8 |
| FIFO jobs | 23337 / 8 | 28630 / 7 |
| Latest revision | 6993 / 3, wrong report | 8119 / 2 |
| Weighted priority intervals | 15675 / 6 | 18865 / 6 |
| Next higher sensor reading | 29167 / 7 | 14997 / 5 |
| Valid single deletions | 28995 / 8 | 53135 / 11, assisted |

Both arms achieved seven of eight unaided passes. All 16 final file sets passed the independent checks including the extra and exhaustive inputs. The original revision continuation sent the exact word plus unrequested details. In the guided deletion continuation, checking every candidate by scanning the remaining list consumed more than ten CPU seconds. The fixture guard stopped that check. The worker went on to report.

The original used 60 calls, 412787 tokens and 231626 ms. The guided arm used 49 calls, 316673 tokens and 175678 ms. On the six common unaided passes the diagnostic reduced time on four, with 114424 ms total against 195638 ms. About two thirds of the difference came from the one incorrect starting implementation. There was one subsequent write on that task with the diagnostic versus four without it.

A private recognizer matched the eight saved inputs and rejected controls for ambiguous input, mixed diagnostics, unquoted shell substitution, trailing commands, non-assertion lines, timeouts and successful exits. It passed the local agent race suite. The live experiment inserted the message at a known checkpoint. Automatic recognition on fresh projects remains unverified. Keep this diagnostic private until a fresh comparison shows consistent delivery including exact replies and bounded verification.

The original snapshot, bounded instruction, shorter output and assertion location samples are distinct experiments. Do not combine them into one speed ranking. The current implementation still trails the reference on elapsed time across the six fresh instrumented projects.

## Automatic location on three fresh projects

The private variant now ran with the recognizer installed in the worker. No saved continuation or manual insertion was used. The same instrumented setup ran three versions in rotated order, once each. Each entry gives elapsed milliseconds and model calls.

| Project | Original | Private variant | Reference CLI |
| --- | ---: | ---: | ---: |
| Strict interval containment counts | 67546 / 20 | 30779 / 8 | 35871 / 6 |
| Nearest previous lesser or equal value | 21642 / 9 | 40606 / 16 | 21631 / 6 |
| Divisible suffix counts | 11499 / 6 | 12360 / 6 | 15357 / 4 |
| Total | 100687 / 35 | 83745 / 30 | 72859 / 16 |

All nine completed unaided, preserved the supplied tests and met the reporting contract. Each solution passed 220 initial cases, 1365 exhaustive small inputs and five additional cases including four with 50000 elements. Separate controls exercised failures in a supplied test, a faulty expected value, a faulty implementation, a nested function, a successful check and multiple inline scripts. The recognizer identified only the two unambiguous inline failures.

The original used 202178 tokens in total, the variant 154175 and the reference 197759. Observed model request time accounted for 94945, 77084 and 67350 ms respectively. Independent request logs agreed with step totals across all 81 calls.

The diagnostic appeared once each on containment and the nearest previous value. The first task had two failed inline checks in the variant and eight in the original. The second had seven in the variant and one in the original. For three equal values the worker expected indices that included the current element. It later wrote incorrect expectations for both ascending and descending inputs and for the output formatter. The last task triggered no diagnostic. A single sample per version cannot separate prompt effects from generation variance. Keep the variant private. Next compare small independent reference calculations against repeated manual expectations, with unchanged supplied tests and bounded input sizes.
