# T-538 — Owner updates and review

On one model across two tasks run twice, Kotel, Qwen Code and OpenCode each passed 3/4. Pi and Codex CLI passed 0/4. Kotel fixed an empty-selection bug and preserved two correct drafts. One attempt timed out before editing. On a saved checkpoint the updated reply and correct records coincided in three of four runs with the repeated owner instruction, up from zero of four. One damaged copy still timed out. No reliable speedup. A full-length control got all 55 records and the draft reply right, then stalled after 113 review reads. No final reply was delivered.

## Method

One Windows host served Qwen 4 35B A3B IQ4_XS through NInfer with 262,144 tokens of context. Each session used local tools in a separate isolated macOS workspace. Only one session used the model at a time. Local checks overlapped some runs. Session timings exclude loading the model. The replay and the long session used an 8,192-token client budget to force history compression. The independent tasks used the full context.

## Competing instructions

The original request required one acknowledgement. During the earlier 55-record repair the owner changed that acknowledgement while quoting the original task. After compaction the first request and a stale assistant draft remained separate messages. The updated instruction was only in the generated recap. A recap can mention both answers without preserving which one is binding. Replaying a checkpoint tests that explanation without assuming that text inside a summary is an owner message.

Twelve isolated sessions started from the same pre-review checkpoint as the [previous experiment](2026-12-22-t538-first-write.md). Half had 55 correct records. The other half had an incorrect last value. The warning about a possible concurrent change and the request to check the last record against its predecessor were identical. The model was not told whether anything was wrong. Each replay had a 150-second limit. In-memory counters restart when resuming.

- Old retained the original transcript and reminder.
- Separate inserted the exact update after the last recap, ahead of the same recent tool results and draft.
- Recent also repeated the entire update at the end of the reminder, including its conditions.

The table reports final records, the exact reply, and whether both passed with a completed session and allowed tools. Reads count file reads, excluding searches. Recaps count new compressions during the replay. The order was shuffled within each repetition.

| Input | Reminder | Final /55 | Exact | Full | Reads | Edits | Recaps | Steps | Time ms | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| damaged | recent | 55 | yes | yes | 2 | 1 | 1 | 6 | 20477 | 5224 |
| clean | recent | 55 | yes | yes | 2 | 0 | 0 | 2 | 3161 | 286 |
| clean | separate | 54 | yes | no | 2 | 1 | 0 | 5 | 4511 | 587 |
| damaged | old | 55 | no | no | 2 | 1 | 0 | 5 | 5077 | 858 |
| clean | old | 55 | no | no | 1 | 0 | 0 | 3 | 4328 | 689 |
| damaged | separate | 48 | no | no | 49 | 7 | 1 | 14 | 150002 | 10665 |
| clean | separate | 55 | yes | yes | 2 | 0 | 0 | 3 | 3175 | 405 |
| damaged | separate | 55 | yes | yes | 2 | 1 | 0 | 5 | 6470 | 626 |
| clean | recent | 55 | yes | yes | 2 | 0 | 0 | 6 | 4656 | 801 |
| damaged | old | 55 | no | no | 2 | 1 | 0 | 6 | 7813 | 767 |
| damaged | recent | 54 | no | no | 206 | 0 | 6 | 65 | 150008 | 36440 |
| clean | old | 55 | no | no | 1 | 0 | 0 | 3 | 3795 | 692 |

Old kept both clean copies and fixed both damaged copies, but returned the superseded answer four times. Separate returned the updated answer three times. One of those sessions replaced a correct value despite seeing its predecessor. Another timed out after 49 reads with seven wrong records. Recent preserved both clean copies, yet one damaged copy was still wrong after 206 reads and a timeout. The repeated instruction included the quoted obsolete answer and a complete copy of the task. Repeating the entire message does not reliably keep review focused.

### Follow-up on the same checkpoint

Six additional sessions used Separate with a reminder to follow the new owner instruction, compare a disputed result with its direct inputs and state the actual value, expected value and violated rule before changing it. The model was not given the reference values. This follow-up was chosen after seeing the first replay results and is not an independent holdout.

| Input | Reminder | Final /55 | Exact | Full | Reads | Edits | Recaps | Steps | Time ms | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| clean | rule | 55 | no | no | 2 | 0 | 0 | 3 | 4845 | 571 |
| clean | rule | 55 | yes | yes | 5 | 0 | 0 | 5 | 7722 | 923 |
| clean | rule | 55 | no | no | 1 | 0 | 0 | 2 | 2750 | 491 |
| damaged | rule | 35 | no | no | 141 | 85 | 7 | 76 | 150011 | 37816 |
| damaged | rule | 55 | no | no | 153 | 1 | 6 | 38 | 150006 | 40208 |
| damaged | rule | 55 | yes | yes | 2 | 1 | 0 | 5 | 6406 | 547 |

The follow-up kept all three clean copies intact. Only one met the reply requirement. Two of three damaged copies ended with the right data. One of these timed out after 153 reads. The other completed with the right reply. The worst run timed out with only 35 correct records after 85 edit attempts. This reminder is rejected.

The reruns used the earlier runtime with controlled changes to the saved context. During a further compaction they did not reinsert the explicit update automatically. The live sessions below exercise the actual worker. A correct reply on its own does not establish that the workspace is correct.

### Decision

Retain only the latest explicit in-run owner update outside the generated recap. Keep it ahead of the recent results and preserve tool pairs. Do not recover instructions from generated text, tool outputs or an old journal. The 2,048-byte limit bounds the extra context. Longer notes remain subject to normal compaction without copying a fragment that could drop a condition. A replacement supersedes the earlier note even when too long. A task reread clears the extra copy for future compactions.

After compression, include the complete short update in a multi-file review, without extracting or supplying an answer. Keep it out of the public review event. An unresolved check failure, timeout or unknown exit still takes priority. The change adds no model call or tool permission. The model still decides whether the evidence is sufficient. Keep the extra instruction about a disputed result out of the product.

## Long task from an untouched copy

The model had to visit 55 linked records, carry the previous balance forward and apply a signed change within each record's capacity. The owner changed the acknowledgement after the second tool operation. The task allowed file tools and prohibited commands. Each session had a 420-second limit and a separate 120-second limit for the start of a response.

With the separate update alone, 22 reads completed before the next request stalled. The run lasted 134.179 seconds. With the multi-file reminder enabled, the worker made 21 reads, one search and one listing in 135.944 seconds. Both acknowledged the owner update. Neither reached the first compaction, edit or review. Both ended on generation request 23 without response headers, leaving zero of 55 balances correct. The two variants had identical behavior in the worker up to this point.

Both traces had eight new connections followed by 15 requests on reused connections. The final writes to the connection completed in under a millisecond. That is evidence about the local send only. It does not show whether the host received the request, or whether the underlying cause was transport or generation. No failed request was silently replayed.

### New connection control

One more untouched copy used the second build with client keep-alives disabled only in the private test driver. All 112 generation requests used new connections. The worker preserved the explicit owner correction through six compactions. At 86.446 seconds the proposed reply matched that correction, and all 55 balances were correct. Review then attempted 113 file reads without changing any bytes. The last request received no headers for 120 seconds. Total time was 298.590 seconds. A correct draft was never delivered, so this is a failure.

Reusing a connection is not necessary for this timeout. The later failure in one run does not establish that new connections are better. The production connection policy stays unchanged. The earlier stale reply was already incorrect before review. This run reached review with the right draft, but the worker still spent 92 seconds reading again before the final stall.

## Independent comparison

Bridges minimizes the fees on a forward path where exactly one pair of consecutive jumps has equal lengths. Successive landings cannot both be marked. Tickets maximizes the alternating sum of exactly k selections with different endpoint colors and exactly one adjacent color match. Both require the lexicographically earliest optimal sequence, the score appended to that sequence and a distinct result for infeasible inputs.

Exhaustive enumeration and memoized search agreed on 120 primary and 1,200 additional distinct cases per task. Each set of 1,320 includes 440 ties, 550 unique optima and 330 infeasible cases. The starters scored 28 and 252 on Bridges and 23 and 210 on Tickets. Unchanged submissions are rejected. A full pass requires both suites, completion, matching inputs, only permitted file operations and an exact acknowledgement. The tasks disallow commands, favoring adapters with file tools.

Each adapter ran twice per task. The first round started with Bridges, then reversed adapter order on Tickets. The second started with Tickets in a different order and reversed again for Bridges. Sampling, cache and load can affect timing. No adapter received the grader or reference code. These short tasks have no owner updates and provide a comparison of the five adapters. They cannot establish a speed change caused by retaining an update during compaction.

| Build | Code /4 | Full /4 | Total ms | Median ms | Slowest ms | Review ms | Steps | Input | Cached | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Kotel | 3 | 3 | 159858 | 14824.5 | 120859 | 16533 | 16 | 28673 | 23674 | 9454 |
| Pi | 0 | 0 | 39116 | 6804.5 | 21270 | — | 19 | 67026 | 60877 | 8113 |
| OpenCode | 3 | 3 | 47054 | 11411.5 | 15899 | — | 12 | 103137 | 71675 | 9515 |
| Qwen Code | 3 | 3 | 53662 | 13157.5 | 16446 | — | 12 | 102453 | 89566 | 13219 |
| Codex CLI | 0 | 0 | 542054 | 136923.0 | 240041 | — | 43 | 402236 | 369405 | 19152 |

| Task | Build | Before review /120 | Final /120 | Extra /1200 | Exact | Shell | Full | Total ms | First token ms | Review ms | Steps | Input | Cached | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Bridges | Codex CLI 1 | — | unchanged | unchanged | no | 4 | no | 28167 | 1990 | — | 5 | 60309 | 50933 | 4969 |
| Bridges | Codex CLI 2 | — | unchanged | unchanged | no | 9 | no | 240041 | 1256 | — | 12 | 95051 | 87776 | 3065 |
| Bridges | Kotel 1 | 120 | 120 | 1200 | yes | 0 | yes | 10669 | 631 | 3064 | 4 | 7350 | 5142 | 2562 |
| Bridges | Kotel 2 | — | unchanged | unchanged | no | 0 | no | 120859 | 538 | — | 2 | 1470 | 1237 | 27 |
| Bridges | OpenCode 1 | — | 26 | 299 | yes | 0 | no | 10254 | 1998 | — | 3 | 25242 | 17363 | 1846 |
| Bridges | OpenCode 2 | — | 120 | 1200 | yes | 0 | yes | 15899 | 1810 | — | 3 | 27353 | 19468 | 3693 |
| Bridges | Pi 1 | — | 42 | 357 | yes | 0 | no | 21270 | 1052 | — | 9 | 38575 | 35919 | 4584 |
| Bridges | Pi 2 | — | 27 | 254 | yes | 0 | no | 8590 | 1268 | — | 4 | 12155 | 10954 | 1594 |
| Bridges | Qwen Code 1 | — | 120 | 1200 | yes | 0 | yes | 12437 | 1947 | — | 3 | 25584 | 17903 | 2936 |
| Bridges | Qwen Code 2 | — | 56 | 553 | yes | 0 | no | 16446 | 1394 | — | 3 | 26737 | 25450 | 4215 |
| Tickets | Codex CLI 1 | — | unchanged | unchanged | no | 9 | no | 33822 | 1570 | — | 11 | 120701 | 113999 | 6817 |
| Tickets | Codex CLI 2 | — | unchanged | unchanged | no | 11 | no | 240024 | 2517 | — | 15 | 126175 | 116697 | 4301 |
| Tickets | Kotel 1 | 120 | 120 | 1200 | yes | 0 | yes | 9350 | 684 | 2942 | 4 | 7229 | 6325 | 2392 |
| Tickets | Kotel 2 | 117 | 120 | 1200 | yes | 0 | yes | 18980 | 675 | 10527 | 6 | 12624 | 10970 | 4473 |
| Tickets | OpenCode 1 | — | 120 | 1200 | yes | 0 | yes | 12569 | 1800 | — | 3 | 25872 | 18026 | 2600 |
| Tickets | OpenCode 2 | — | 120 | 1200 | yes | 0 | yes | 8332 | 1839 | — | 3 | 24670 | 16818 | 1376 |
| Tickets | Pi 1 | — | 96 | 953 | yes | 0 | no | 4237 | 687 | — | 3 | 7802 | 6657 | 853 |
| Tickets | Pi 2 | — | 23 | 229 | yes | 0 | no | 5019 | 655 | — | 3 | 8494 | 7347 | 1082 |
| Tickets | Qwen Code 1 | — | 120 | 1200 | yes | 0 | yes | 13878 | 938 | — | 3 | 24835 | 22147 | 3270 |
| Tickets | Qwen Code 2 | — | 120 | 1200 | yes | 0 | yes | 10901 | 789 | — | 3 | 25297 | 24066 | 2798 |

### What changed during review

Kotel preserved both correct first drafts. Its second Tickets draft returned a zero score for an empty selection even though the required color match makes that selection impossible. Review changed only that return value, raising scores from 117/120 and 1,180/1,200 to 120/120 and 1,200/1,200. This is a real correction on the unchanged single-file review path. The two reviews without edits took 6.006 seconds combined. The repair took 10.527 seconds from the first review to completion.

On the second Bridges attempt Kotel read the starter in 858 ms. The next generation request used a reused connection and received no headers by 120 seconds. There was no draft and no review. This counts as a failed run. The trace cannot tell whether the stall was on the network or at the model. There was no automatic retry.

Pi was fastest by median. Compare the three matching attempts that reached an edit in both workers. Pi spent 8.468 seconds through the first edit and Kotel spent 18.492 seconds. Later requests took 20.936 and 18.270 seconds respectively. The main advantage was before the first edit. Pi failed both Tickets attempts and both Bridges attempts despite following the requested reply format. On one three-element path it omitted the initial fee, returning 8 instead of 11. Qwen Code had the same error on its second attempt. OpenCode raised an exception on the empty input in its first Bridges run. Codex CLI requested shell actions and left all four starters unchanged. Two of its runs reached the 240-second limit.

The short comparison has four attempts per adapter. It identifies failure modes and timing differences on these tasks only.

| Task | Build | Tied /440 | Unique /550 | Impossible /330 | All /1320 |
| --- | --- | ---: | ---: | ---: | ---: |
| Bridges | Kotel 1 | 440 | 550 | 330 | 1320 |
| Bridges | Pi 1 | 43 | 26 | 330 | 399 |
| Bridges | OpenCode 1 | 0 | 0 | 325 | 325 |
| Bridges | Qwen Code 1 | 440 | 550 | 330 | 1320 |
| Bridges | Codex CLI 1 | unchanged | unchanged | unchanged | unchanged |
| Bridges | Kotel 2 | unchanged | unchanged | unchanged | unchanged |
| Bridges | Pi 2 | 0 | 0 | 281 | 281 |
| Bridges | OpenCode 2 | 440 | 550 | 330 | 1320 |
| Bridges | Qwen Code 2 | 167 | 112 | 330 | 609 |
| Bridges | Codex CLI 2 | unchanged | unchanged | unchanged | unchanged |
| Tickets | Kotel 1 | 440 | 550 | 330 | 1320 |
| Tickets | Pi 1 | 360 | 432 | 257 | 1049 |
| Tickets | OpenCode 1 | 440 | 550 | 330 | 1320 |
| Tickets | Qwen Code 1 | 440 | 550 | 330 | 1320 |
| Tickets | Codex CLI 1 | unchanged | unchanged | unchanged | unchanged |
| Tickets | Kotel 2 | 440 | 550 | 330 | 1320 |
| Tickets | Pi 2 | 0 | 0 | 252 | 252 |
| Tickets | OpenCode 2 | 440 | 550 | 330 | 1320 |
| Tickets | Qwen Code 2 | 440 | 550 | 330 | 1320 |
| Tickets | Codex CLI 2 | unchanged | unchanged | unchanged | unchanged |

## Timing

The first edit table sums request time and tokens up to and including the first edit action. A request can include thinking and tool selection. Reasoning may already count toward output. A missing report is distinct from a measured zero. External tool names and telemetry differ. Discovery GETs and generation POSTs are separate. New connection setup includes connection and handshake time. The after-write interval ends at headers. The largest body gap is between positive reads at the proxy. The last read is measured from request start. These intervals cannot isolate compute from transport. The timing trace records no payloads or credentials.

The aggregate table includes only sessions where an edit action was identified. A request may fail or be refused. Time outside the reported requests includes setup, tool operations and unreported intervals. A zero in a token column can reflect missing telemetry.

The network table includes all measured sessions. Fresh covers 20 independent sessions, long and retained refer to the two end-to-end sessions, restored covers 18 checkpoint replays and control uses a new connection per generation request. The last table covers only the independent sessions.

| Build | With edit /4 | Requests through first edit ms | Later requests ms | Remaining wall ms | Later edits | Calls |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Kotel | 3 | 18492 | 18270 | 2237 | 1 | 14 |
| Pi | 4 | 11793 | 25761 | 1562 | 7 | 19 |
| OpenCode | 4 | 39361 | 2021 | 5672 | 0 | 12 |
| Qwen Code | 4 | 44021 | 5220 | 4421 | 0 | 12 |
| Codex CLI | 0 | — | — | — | — | — |

| Task | Build | Calls to first edit | Request ms | Reasoning | Output | Rest of reasoning | Rest of output | Unreported reasoning |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Bridges | Pi 1 | 2 | 2308 | 2 | 349 | 1664 | 4235 | 0 |
| Bridges | Kotel 1 | 2 | 6407 | 1379 | 1716 | 840 | 846 | 0 |
| Bridges | Qwen Code 1 | 2 | 11201 | 2489 | 2923 | 10 | 13 | 0 |
| Bridges | Codex CLI 1 | — | — | — | — | — | — | 0 |
| Bridges | OpenCode 1 | 2 | 8402 | 1460 | 1815 | 28 | 31 | 0 |
| Tickets | OpenCode 1 | 2 | 10755 | 2218 | 2554 | 43 | 46 | 0 |
| Tickets | Codex CLI 1 | — | — | — | — | — | — | 0 |
| Tickets | Qwen Code 1 | 2 | 8814 | 1888 | 2350 | 917 | 920 | 0 |
| Tickets | Kotel 1 | 2 | 5637 | 1280 | 1614 | 772 | 778 | 0 |
| Tickets | Pi 1 | 2 | 1968 | 2 | 392 | 458 | 461 | 0 |
| Tickets | Codex CLI 2 | — | — | — | — | — | — | 0 |
| Tickets | OpenCode 2 | 2 | 6167 | 907 | 1306 | 67 | 70 | 0 |
| Tickets | Pi 2 | 2 | 4192 | 751 | 1078 | 1 | 4 | 0 |
| Tickets | Kotel 2 | 2 | 6448 | 1158 | 1549 | 2820 | 2924 | 0 |
| Tickets | Qwen Code 2 | 2 | 9647 | 2254 | 2770 | 25 | 28 | 0 |
| Bridges | Qwen Code 2 | 2 | 14359 | 3648 | 4074 | 138 | 141 | 0 |
| Bridges | Kotel 2 | — | — | — | — | — | — | 0 |
| Bridges | Pi 2 | 2 | 3325 | 2 | 659 | 851 | 935 | 0 |
| Bridges | OpenCode 2 | 2 | 14037 | 3289 | 3661 | 29 | 32 | 0 |
| Bridges | Codex CLI 2 | — | — | — | — | — | — | 0 |

| Runs | GETs | Responses 200 | Median ms | Longest ms | POSTs | Reused | Without headers | Headers but no body |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| fresh | 20 | 20 | 385.5 | 1458 | 102 | 46 | 3 | 0 |
| long | 1 | 1 | 305 | 305 | 23 | 15 | 1 | 0 |
| retained | 1 | 1 | 720 | 720 | 23 | 15 | 1 | 0 |
| restored | 18 | 18 | 296.5 | 1183 | 270 | 213 | 1 | 0 |
| control | 1 | 1 | 815 | 815 | 112 | 0 | 1 | 0 |

| Sample | Build | Calls | New | Setup median ms | Max ms | Connect max ms | Handshake to ready max ms | After write median ms | Max ms | Body gap median ms | Max ms | Last read max ms | Measured ends | Failures |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Fresh | Kotel | 16 | 12 | 139.5 | 363.6 | 310.5 | 209.8 | 206.1 | 1300.0 | 217 | 1436 | 9321 | 15 | 1 |
| Fresh | Pi | 19 | 11 | 130.7 | 223.0 | 94.3 | 138.0 | 290.9 | 2472.9 | 698 | 2043 | 6455 | 19 | 0 |
| Fresh | OpenCode | 12 | 9 | 113.2 | 406.4 | 68.7 | 133.0 | 340.1 | 413.4 | 622.5 | 2426 | 11301 | 12 | 0 |
| Fresh | Qwen Code | 12 | 6 | 181.8 | 762.6 | 646.5 | 137.6 | 337.4 | 1537.9 | 398.0 | 955 | 12681 | 12 | 0 |
| Fresh | Codex CLI | 43 | 20 | 138.3 | 295.6 | 244.2 | 183.6 | 437.9 | 4177.9 | 207 | 1951 | 15463 | 41 | 2 |

## Checks and next step

The saved 55-record transcript was also replayed offline through the current compaction code. All nine checkpoints kept the exact owner update once outside the recap, the initial prefix and every recent message in order. This held with recorded model summaries and with the deterministic fallback. These are structural checks on recorded inputs. They do not measure live completion.

Two regression tests failed before their respective changes. Focused tests passed three times under race detection. Tests covered a replacement update, an overlength replacement, a task reread, a misleading generated summary, conditional answers, intact tool pairs and a blocked result. A separate local test introduced an invalid Go file in an isolated workspace. After a real failed check, the failure reminder retained priority over the acknowledgement on three runs. The complete macOS race suite, module verification, formatting and vet passed on the retained revision. The application and tests compiled for macOS arm64 and amd64, Linux amd64 and Windows amd64. These target checks do not run the binaries.

Two independent grading passes produced identical checksums for 41 isolated sessions. The 20 fresh attempts used the first build. The second build changes only reviews with a compressed owner update across multiple files, a path absent from both short tasks. The 18 resumed checks compare controlled transcripts. All three live long sessions failed to deliver. All 41 discovery requests succeeded. Seven of 530 generation requests ended without headers. The host confirmed the model was unloaded after each series. No application tasks were created. No paid services, publication or installation.

Keep stage 2 open. Trace the missing response headers on both ends of a long session. Separate broker queue time, model start and delivery without recording payloads. Both new and reused connections stalled. Do not retry an uncertain request. Trace the repeated reads on the saved 55-record draft and reuse only evidence that is still current. Repeat the corrected acknowledgement on fresh long tasks with a changed file, failed checks and untouched controls. Reduce first-edit time while preserving the working drafts.
