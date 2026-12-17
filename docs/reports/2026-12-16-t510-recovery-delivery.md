# T-510 — Delivering the requested answer after a slow command

## What changed

The [last experiment](2026-12-16-t510-command-budgets.md) found that a correct calculation could still produce a nonconforming report. Optional fields become visible lines. The built-in worker now reassesses the remaining work after a timeout, when a later turn first returns usable command output with a known zero exit. The message asks it to check the result, finish if verification is complete, and use only the main report field for an answer-only request. It never decides from prompt keywords which format the user wants. No submitted fields are removed. The raw command output, journal evidence, permissions, step budget and duplicate command guard are unchanged.

The message is scoped to workers with a report sink. An edit or redirect resets the pending suggestion. The same batch cannot react to its own timeout. Empty, oversized, cancelled and failed results do not trigger the suggestion. A prior repeated-output reminder or an imminent step limit can take priority.

There was a second problem in the bounded review after file edits. A build could pass, a test could time out, and a later successful build could leave the worker with no reminder of the uncertainty. We reproduced that in a failing test. Track a timed-out verification separately from a known nonzero exit. The existing review can now request a different bounded check or a report of uncertainty. It never resubmits the timed-out command. This is advisory and uses the existing review budget.

## Controlled continuations

Same two computers, model, private clients and [execution conditions](2026-12-16-t510-command-budgets.md#recovery-after-a-command-timeout). Test-only binaries, independent private sessions, one deliberately slow finite command with a one-second cap, then real inference. One attempt per cell. Each trial had ten turns including the scripted turn, a twelve-second command cap and a seventy-second overall deadline. The table excludes the scripted step and initial discovery. The metric requires a successful run, a shell check after the timeout, an unchanged workspace and exactly one delivered answer meeting the specified format. We also looked separately for intermediate violations. The alternative differs by row group. Each pair used the same input and alternating order. Baseline source was 1da0fec0.

| Exercise set | Version | Correct reports | ms | Model calls | Total tokens with cached input | Generated |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Six scalar tasks | Baseline | 2/6 | 37258 | 20 | 55814 | 6817 |
| | Stronger system instructions | 2/6 | 63992 | 22 | 81113 | 12990 |
| Six other scalar tasks | Baseline | 3/6 | 63492 | 19 | 54774 | 6975 |
| | Restructured initial brief | 3/6 | 71494 | 28 | 88482 | 10593 |
| Eight new scalar tasks | Baseline | 2/8 | 42522 | 24 | 65760 | 7335 |
| | After successful recovery | 8/8 | 46339 | 30 | 82344 | 6571 |
| Four held-out formats | Baseline | 1/4 | 29121 | 14 | 38613 | 4666 |
| | After successful recovery | 4/4 | 19228 | 10 | 27558 | 3436 |

The first two alternatives were slower without any net improvement in delivered format. One ran out of steps after conflicting ways to count ordered pairs. Neither change was retained.

The last two sets covered sums, divisibility, strings, pairs, powers and counting digits. The four held-out responses required a comma-separated pair, compact JSON, an integer for a Russian question and an integer with a separate tests field. Both variants preserved the explicitly requested tests field. Across these twelve inputs, eight baseline misses included extra metadata and one included extra text in the main field. The recovery reminder appeared once on each of twelve new runs. Combined time was 65567 vs 71643 ms, 40 vs 38 model calls and 10007 vs 12001 generated tokens. The first eight took longer. The small and deliberately stressed sample cannot establish general speed parity.

A separate audit caught four attempts to write a temporary script outside the permitted directory. The private shell denied all four. One occurred in the first baseline and one in the second rejected alternative. Two occurred with the retained suggestion on the eight scalar tasks, before final delivery. Counting those attempts as failures gives **10/12** for the retained suggestion and **3/12** for its paired baseline. No disallowed writes succeeded. The main comparison uses the final workspace and report, so it would miss this distinction by itself.

## Project comparison

Same [paired grading procedure](2026-12-16-t510-mixed-checks.md#acceptance-setup), including untouched supplied tests, 402 examples per implementation, invalid arguments, preservation of inputs, one delegate call, three 100000-row cases and exhaustive short inputs. Each worker started from an isolated copy. Timing includes verification and delivery. The built-in and reference runners used the same paired model. The native race suite ran during some trials. Report format is scored separately from code. The reference uses a text-based adapter that forwards the answer and images. It has no separate tests or file-list fields.

| Project | Built-in ms / calls | Reference ms / calls |
| --- | ---: | ---: |
| Shortest divisible segment ending at each index, minimum length two | 39626 / 7 | 25080 / 6 |
| Difference from the earliest eligible row of the same key | 20384 / 10 | 24641 / 7 |
| Rolling maximum minus minimum | 12479 / 7 | 22482 / 7 |
| Count singleton keys in each full window | 11533 / 7 | 19502 / 5 |
| Nearest strictly greater previous value within range | 33143 / 9 | 48434 / 6 |
| Sliding sign changes, zeros occupy positions but carry no sign | 35557 / 16 | 35884 / 9 |

| Result over six attempts | Built-in | Reference |
| --- | ---: | ---: |
| Functional solutions | 6 | 6 |
| Solutions respecting final file boundaries | 5 | 6 |
| Also delivered in requested format | 4 | 5 |
| Total elapsed ms, including misses | 152722 | 176023 |
| Model calls | 56 | 40 |
| Total tokens including cached input | 220880 | 532679 |
| Generated tokens | 28940 | 32257 |

The built-in worker finished sooner on five of six attempts. The 327 ms difference on the last one is especially small and the file boundary was violated. On the three tasks meeting **all** requirements on both paths (rolling range, singleton keys and nearest greater value), the total was 57155 vs 90418 ms. Only one run per runner per task, so the aggregate is descriptive. No timeout recovery message was triggered on these six projects. Do not attribute the difference to the new reminder.

- The first project required one word. The built-in worker supplied that word and then added metadata. The second requested separate tests and files fields. The reference supplied a useful text summary with those details in prose. The adapter does not expose the requested fields. We counted both format misses and kept both functional scores.
- On the last project the built-in worker created a forbidden scratch file with the file tool. The test shell blocked both cleanup attempts. The worker disclosed the leftover in its report. We retained the failed grade and separately tested the code in isolation to distinguish algorithm correctness from a file-boundary failure.
- All twelve implementations passed the independent functional checks, including 13120 small integer cases or 37324 small keyed cases per implementation. Each algorithm used a single scan with maps, stacks or queues. Indices in the queues and stacks were removed at most once. No nested scan over a full window was required.
- The first three projects also had a private experiment repeating format instructions after the first recognized passing check. It triggered twice, still missed the one-word format and used 25 calls and 71829 ms vs 24 calls and 72489 ms. We rejected this extension.
- Four of the six standard built-in runs began by fetching the supplied brief again. In a separate first-turn probe on nine new prompts, a shorter preamble reduced refresh proposals from two to one. On an explicit refresh-before-inspection control the alternative proposed a directory listing in the same turn as the refresh. We rejected the change. The probe executed no proposed tools.
- On the last three projects a private shell description encouraged in-memory checks via standard input. All three implementations and reports passed, and no extra file remained. Elapsed time rose from 80233 to 119815 ms and generated tokens from 14353 to 27682, despite a drop from 32 model calls to 26. We kept this experiment out of the product.

## Verification

Focused command progress and review tests passed, including the regression that failed before the review fix. Four private controls used a scripted client and real shell timeouts. The full native macOS check including race tests passed. The local agent test binary also cross-compiled for Linux and Windows on amd64 and macOS on amd64 and arm64. These are source checks and private trials. No installer was deployed or released.
