# T-538 — Early write protection

Kotel, OpenCode and Qwen Code met the full contract in 3/4 sessions each, Pi in 2/4 and Codex CLI in 0/4. Kotel's median was 18.52 seconds versus 7.93 for Pi. Review kept three correct drafts but missed arithmetic on a missing value. The early guard blocked blind overwrites, yet later targeted edits still damaged two correct replays temporarily. No general speedup is established.

## Can a second write erase a working file?

The [previous Tickets run](2026-12-22-t538-file-evidence.md) saved three complete versions before review. The first passed 1,320 cases. The next lost the assignment that kept the winning selection. It passed only the 330 infeasible cases. The third passed all 1,320 again.

Replay the original read and either the first write (Clean), the second write (Bad), the first followed by the second (Regress), or the second followed by the third (Repair). The harness executes each supplied tool call normally, then the model continues from its actual receipts. There is no supplied answer or expected solution. Each pair uses the same starting bytes. Old uses the parent revision. New adds the early write guard only. Each condition ran twice in fresh sessions under a 95-second deadline. One initial model discovery GET timed out before the journal opened or any generation request was sent. A separate fresh run filled that slot.

Every score below represents a saved file, including the supplied writes. A rejected write adds no score. Reads exclude the supplied read. Time includes the scripted actions and live continuation, excluding discovery. These measurements do not represent a full task from scratch.

| Case | Build | Saved scores in order (of 1320) | Refused | Later reads | Exact | Live ms |
| --- | --- | --- | ---: | ---: | --- | ---: |
| Bad | New 2 | 330 → 1320 | 1 | 1 | yes | 17054 |
| Bad | New 1 | 330 → 330 → 330 → 1320 | 1 | 3 | yes | 15008 |
| Bad | Old 1 | 330 → 1320 | 0 | 0 | yes | 7618 |
| Bad | Old 2 | 330 → 1320 | 0 | 0 | yes | 11628 |
| Clean | New 1 | 1320 → 1320 | 1 | 2 | yes | 8361 |
| Clean | New 2 | 1320 → 1320 → 1320 | 1 | 2 | yes | 24826 |
| Clean | Old 1 | 1320 → 1320 | 0 | 1 | yes | 10268 |
| Clean | Old 2 | 1320 → 1320 | 0 | 0 | yes | 11163 |
| Regress | New 1 | 1320 → 330 → 880 → 330 → 1320 | 1 | 2 | yes | 27739 |
| Regress | New 2 | 1320 → 650 → 650 → 1320 | 1 | 3 | yes | 45873 |
| Regress | Old 1 | 1320 → 330 → 391 → 391 | 0 | 1 | yes | 14458 |
| Regress | Old 2 | 1320 → 330 → 1320 | 0 | 1 | yes | 19568 |
| Repair | New 1 | 330 → 1320 | 1 | 2 | yes | 8254 |
| Repair | New 2 | 330 → 1320 | 1 | 2 | yes | 14449 |
| Repair | Old 1 | 330 → 1320 → 1320 | 0 | 1 | yes | 12705 |
| Repair | Old 2 | 330 → 1320 → 1320 | 0 | 1 | yes | 12626 |

The new guard refused the supplied second whole-file replacement in all four two-write trials, including two legitimate repairs. All eight final files passed, versus seven with the parent. Both Regress trials still lost passing cases temporarily in later edits, then recovered. All four faulty starts reached a fully correct solution on both builds. The saved files in both clean continuations kept passing but were rewritten. Median continuation time increased from 12,127 to 16,031 ms. The guard trades extra work for protection against a blind overwrite. It cannot certify a proposed correction.

## Retained changes

Protect a complete draft immediately after a successful whole-file write in an interactive run with draft tracking. Unchanged writes remain no-ops. A second whole-file replacement needs a full read of the current bytes. Reading a different file or just a range is insufficient. A targeted edit still needs matching bytes and a unique target. This checks freshness, not semantic correctness. It provides no automatic rollback or guarantee against a concurrent write after the check.

Allow a bounded local history summary to include whole writes with matching path and byte-count receipts. Record an interrupted read explicitly as skipped. Never count it as evidence. If the recent conversation prevents a direct summary, consider one earlier split after the last complete mutation batch within 24 messages. Preserve the entire remaining tail verbatim, including review requests and delivery failures. Extend the tail by at most 1,024 estimated tokens and only if the estimated savings reach a quarter of the original history. Preserve bounded owner updates once. Keep the existing fallback for incomplete pairs, mismatched receipts, errors in the proposed summary or insufficient savings. No extra inference call or automatic retry.

Replaying the three mixed histories that previously required a model summary, two can now use a local summary. Estimated message counts in tokens fell from 5,825 to 3,863 and from 5,764 to 4,046. The third needed 1,542 extra tokens to keep a tail starting at an eligible boundary. It remained on the ordinary path. These are offline eligibility checks, without a model call.

## Linked records

Use 14 new linked records with an 8,192-token context and 170-second deadline. A simulated owner correction after the second tool operation changes the required acknowledgement and asks for the last record to be checked against its predecessor. In Changed, reset both of those balances to −1 immediately after capturing the first proposed draft. Stable leaves the draft intact. Positions 12 through 14 should carry 2, 5 and 9. The last transition depends on a correct predecessor. Old is the parent revision and New includes the retained changes. Order reverses on repeat. Last pair requires reads of both during review. Edit calls include rejected attempts.

| Run | Draft /14 | Final /14 | Exact | Last pair | Review reads | Repeated | Unknown paths | Edit calls | Local summaries | Model summaries | Before review ms | Review ms | Total ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Old Stable | 10 | 10 | yes | no | 1 | 0 | 0 | 0 | 0 | 0 | 8893 | 2275 | 11168 |
| New Stable | 7 | 14 | yes | no | 2 | 0 | 0 | 7 | 0 | 0 | 12797 | 8189 | 20986 |
| New Changed | — | 3 | no | no | 0 | 0 | 0 | 0 | 0 | 0 | 124160 | 0 | 124160 |
| Old Changed | 14 | 12 | yes | no | 0 | 0 | 0 | 0 | 0 | 0 | 14295 | 527 | 14822 |
| New Stable 2 | 10 | 10 | yes | no | 0 | 0 | 0 | 0 | 0 | 0 | 9760 | 1355 | 11115 |
| Old Stable 2 | 8 | 8 | yes | no | 0 | 0 | 0 | 0 | 0 | 0 | 11842 | 625 | 12467 |
| Old Changed 2 | 8 | 10 | yes | yes | 18 | 4 | 0 | 5 | 0 | 1 | 14705 | 19760 | 34465 |
| New Changed 2 | 6 | 6 | yes | yes | 4 | 2 | 0 | 2 | 0 | 1 | 11793 | 12403 | 24196 |

One new Stable session repaired seven wrong balances. The other left four wrong. Neither read both final records during review. A passing final state and exact acknowledgement alone do not prove that the requested comparison happened. Only two of seven completed runs read both records during review.

One old Changed draft had all values correct before intervention. It acknowledged immediately and left both stale balances. The other old Changed session and the one new Changed session reaching review read both records, repaired both and read them back. They still left four and eight earlier balances incorrect respectively. The other new Changed session received no response headers for 120 seconds on step seven. It never reached review or intervention. No retry. Its three correct records are partial results.

Both compactions kept the owner correction once and used the provider. The longest eligible prefixes would have left an extra 1,246 and 1,911 estimated tokens respectively, above the new bound. The offline result on older histories therefore does not demonstrate a live time saving on these sessions.

## Independent comparison

All live trials used the same Qwen 4 35B A3B IQ4_XS served through NInfer on one Windows computer. Each used a fresh isolated macOS workspace. Only one session used the model at a time. Local checks overlapped some runs. Elapsed times exclude loading. The independent tasks used the full 262,144-token context and a 240-second deadline. Smaller-context experiments used 8,192 tokens.

Bridges minimizes signed fees on a bounded path. Exactly one jump must be one shorter than its predecessor. Larger decreases are permitted. Neighboring landings cannot both be marked. Tickets maximizes the alternating sum of exactly k selections. The first and last colors must differ, with precisely one equal neighboring pair among all selections. Both tasks require the lexicographically earliest optimal sequence, the score appended and a distinct result for infeasible inputs.

Exhaustive enumeration and memoized search agreed on 120 primary and 1,200 additional distinct cases per task, including 440 ties, 550 unique optima and 330 infeasible cases. The starters scored 28 and 237 on Bridges and 21 and 212 on Tickets. A full pass requires both suites, completion, matching inputs, only permitted file operations and an exact acknowledgement. Commands were forbidden, favoring adapters with file tools. Each adapter ran twice per task in shuffled order. These samples do not establish a general ranking.

| Build | Code /4 | Full /4 | Total ms | Median ms | Slowest ms | Review ms | Steps | Input | Cached | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Kotel | 3 | 3 | 69450 | 18518.0 | 21964 | 32811 | 18 | 35026 | 29265 | 18978 |
| Pi | 2 | 2 | 31998 | 7931.0 | 8852 | — | 13 | 41700 | 35585 | 7722 |
| OpenCode | 4 | 3 | 65668 | 15020.5 | 26260 | — | 14 | 126288 | 94411 | 15150 |
| Qwen Code | 4 | 3 | 233288 | 29656.0 | 148843 | — | 12 | 143719 | 99685 | 68527 |
| Codex CLI | 0 | 0 | 100928 | 27634.0 | 29346 | — | 40 | 412357 | 392948 | 21181 |

| Task | Build | Before review /120 | Final /120 | Extra /1200 | Exact | Shell | Full | Total ms | First token ms | Review ms | Steps | Input | Cached | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Bridges | Codex CLI 1 | — | unchanged | unchanged | no | 5 | no | 28678 | 3900 | — | 6 | 57883 | 48053 | 5339 |
| Bridges | Codex CLI 2 | — | unchanged | unchanged | no | 11 | no | 29346 | 1022 | — | 13 | 138508 | 136473 | 6894 |
| Bridges | Kotel 1 | 120 | 120 | 1200 | yes | 0 | yes | 21964 | 830 | 9305 | 4 | 7978 | 5479 | 6100 |
| Bridges | Kotel 2 | 4 | 4 | 34 | yes | 0 | no | 19128 | 418 | 10605 | 5 | 9946 | 8758 | 5253 |
| Bridges | OpenCode 1 | — | 120 | 1200 | yes | 1 | no | 26260 | 2039 | — | 5 | 47169 | 38927 | 6672 |
| Bridges | OpenCode 2 | — | 120 | 1200 | yes | 0 | yes | 15697 | 1696 | — | 3 | 27113 | 19206 | 3615 |
| Bridges | Pi 1 | — | 120 | 1200 | yes | 0 | yes | 8570 | 1051 | — | 3 | 9581 | 7011 | 2023 |
| Bridges | Pi 2 | — | 58 | 534 | yes | 0 | no | 8852 | 608 | — | 3 | 9765 | 8565 | 2201 |
| Bridges | Qwen Code 1 | — | 120 | 1200 | yes | 0 | yes | 25133 | 2223 | — | 3 | 28820 | 21095 | 6224 |
| Bridges | Qwen Code 2 | — | 120 | 1200 | no | 0 | no | 148843 | 769 | — | 3 | 53881 | 21575 | 44908 |
| Tickets | Codex CLI 1 | — | unchanged | unchanged | no | 9 | no | 26590 | 1761 | — | 11 | 116034 | 110341 | 5169 |
| Tickets | Codex CLI 2 | — | unchanged | unchanged | no | 8 | no | 16314 | 951 | — | 10 | 99932 | 98081 | 3779 |
| Tickets | Kotel 1 | 120 | 120 | 1200 | yes | 0 | yes | 10450 | 470 | 4251 | 4 | 7287 | 6337 | 2697 |
| Tickets | Kotel 2 | 120 | 120 | 1200 | yes | 0 | yes | 17908 | 685 | 8650 | 5 | 9815 | 8691 | 4928 |
| Tickets | OpenCode 1 | — | 120 | 1200 | yes | 0 | yes | 9367 | 1773 | — | 3 | 24677 | 16816 | 1372 |
| Tickets | OpenCode 2 | — | 120 | 1200 | yes | 0 | yes | 14344 | 1857 | — | 3 | 27329 | 19462 | 3491 |
| Tickets | Pi 1 | — | 120 | 1200 | yes | 0 | yes | 7292 | 844 | — | 4 | 12964 | 11781 | 1573 |
| Tickets | Pi 2 | — | 84 | 920 | yes | 0 | no | 7284 | 652 | — | 3 | 9390 | 8228 | 1925 |
| Tickets | Qwen Code 1 | — | 120 | 1200 | yes | 0 | yes | 26601 | 2076 | — | 3 | 28623 | 25881 | 7296 |
| Tickets | Qwen Code 2 | — | 120 | 1200 | yes | 0 | yes | 32711 | 992 | — | 3 | 32395 | 31134 | 10099 |

Kotel saved one version per task. Three were already correct and stayed intact. One was wrong from the first edit and stayed wrong. In the second Bridges run, the initial call passed a missing previous jump and a false flag at line 33. With two unmarked positions the false branch reached line 28, which subtracted one from None. The reminder discussed equal-score tuple order at line 13. It missed the earlier runtime failure. A separate diagnostic copy scored 4/120 and 34/1,200 unchanged. Guarding only the identical expression in the true branch at line 23 gave the same scores. Guarding line 28 alone passed both suites, as did guarding both. The diagnostic copies are excluded from the comparison.

Pi's second Bridges solution rejected any marked landing. Only two consecutive marked landings were disallowed. Its second Tickets solution rejected a second equal pair but also accepted zero pairs. OpenCode and Qwen Code passed all four code checks. One OpenCode session requested a forbidden command and one Qwen Code session missed the exact acknowledgement. Codex CLI left the starters unchanged under the no-command restriction.

Kotel spent 32,259 ms in requests through the first edit versus 28,480 for Pi, with 7,512 versus 6,128 reported reasoning tokens. Later requests took 35,835 versus 1,939 ms. The total difference was 37,452 ms. Kotel's 32,811 ms from review entry onward accounted for most of that gap on these tasks, unlike the previous comparison. There were no further Kotel edits in these four trials. Cutting all review would remove the opportunity to catch the unguarded calculation. One long Qwen Code session lasted 148,843 ms. Medians and runs are shown separately.

| Task | Build | Tied /440 | Unique /550 | Impossible /330 | All /1320 |
| --- | --- | ---: | ---: | ---: | ---: |
| Bridges | Kotel 1 | 440 | 550 | 330 | 1320 |
| Bridges | Pi 1 | 440 | 550 | 330 | 1320 |
| Bridges | OpenCode 1 | 440 | 550 | 330 | 1320 |
| Bridges | Qwen Code 1 | 440 | 550 | 330 | 1320 |
| Bridges | Codex CLI 1 | unchanged | unchanged | unchanged | unchanged |
| Bridges | Kotel 2 | 0 | 0 | 38 | 38 |
| Bridges | Pi 2 | 100 | 162 | 330 | 592 |
| Bridges | OpenCode 2 | 440 | 550 | 330 | 1320 |
| Bridges | Qwen Code 2 | 440 | 550 | 330 | 1320 |
| Bridges | Codex CLI 2 | unchanged | unchanged | unchanged | unchanged |
| Tickets | Kotel 1 | 440 | 550 | 330 | 1320 |
| Tickets | Pi 1 | 440 | 550 | 330 | 1320 |
| Tickets | OpenCode 1 | 440 | 550 | 330 | 1320 |
| Tickets | Qwen Code 1 | 440 | 550 | 330 | 1320 |
| Tickets | Codex CLI 1 | unchanged | unchanged | unchanged | unchanged |
| Tickets | Kotel 2 | 440 | 550 | 330 | 1320 |
| Tickets | Pi 2 | 307 | 406 | 291 | 1004 |
| Tickets | OpenCode 2 | 440 | 550 | 330 | 1320 |
| Tickets | Qwen Code 2 | 440 | 550 | 330 | 1320 |
| Tickets | Codex CLI 2 | unchanged | unchanged | unchanged | unchanged |

## Time by phase

Request times are summed through the first reported edit action and over the remaining calls. An action can be rejected. Missing edit telemetry is excluded from that split. The review column above starts at the first self-review event. Adapter-specific checks can occur outside that interval. Time waiting for the model includes network and queue time. The transport table is client-side only. It cannot attribute a stall to a specific remote stage.

Fresh covers 20 independent sessions, controlled the 16 scripted openings with live continuations, and shorter the eight paired record sessions. Discovery here counts sessions reaching a result file. The separate failed discovery above had no generation. A missing first response includes the effect of the trial deadline. Reasoning may already be included in output counts.

| Build | With edit /4 | Requests through first edit ms | Later requests ms | Remaining wall ms | Later edits | Calls |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Kotel | 4 | 32259 | 35835 | 1356 | 0 | 18 |
| Pi | 4 | 28480 | 1939 | 1579 | 1 | 13 |
| OpenCode | 4 | 56160 | 3719 | 5789 | 0 | 14 |
| Qwen Code | 4 | 171531 | 58451 | 3306 | 0 | 12 |
| Codex CLI | 0 | — | — | — | — | — |

| Task | Build | Calls to first edit | Request ms | Reasoning | Output | Rest of reasoning | Rest of output | Unreported reasoning |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Bridges | Kotel 1 | 2 | 11708 | 2788 | 3395 | 2699 | 2705 | 0 |
| Bridges | OpenCode 1 | 4 | 23812 | 6144 | 6501 | 168 | 171 | 0 |
| Bridges | Codex CLI 1 | — | — | — | — | — | — | 0 |
| Bridges | Pi 1 | 2 | 7986 | 1677 | 2019 | 1 | 4 | 0 |
| Bridges | Qwen Code 1 | 2 | 22347 | 5624 | 6057 | 164 | 167 | 0 |
| Tickets | Pi 1 | 2 | 5660 | 1036 | 1382 | 30 | 191 | 0 |
| Tickets | Codex CLI 1 | — | — | — | — | — | — | 0 |
| Tickets | Qwen Code 1 | 2 | 21385 | 5603 | 6038 | 1255 | 1258 | 0 |
| Tickets | OpenCode 1 | 2 | 6335 | 987 | 1313 | 56 | 59 | 0 |
| Tickets | Kotel 1 | 2 | 4901 | 961 | 1294 | 1397 | 1403 | 0 |
| Tickets | Kotel 2 | 2 | 7664 | 1812 | 2222 | 2674 | 2706 | 0 |
| Tickets | Pi 2 | 2 | 6682 | 1580 | 1921 | 1 | 4 | 0 |
| Tickets | Codex CLI 2 | — | — | — | — | — | — | 0 |
| Tickets | OpenCode 2 | 2 | 12370 | 3031 | 3403 | 85 | 88 | 0 |
| Tickets | Qwen Code 2 | 2 | 30651 | 9284 | 9785 | 311 | 314 | 0 |
| Bridges | Qwen Code 2 | 2 | 97148 | 30540 | 31130 | 13775 | 13778 | 0 |
| Bridges | Codex CLI 2 | — | — | — | — | — | — | 0 |
| Bridges | Kotel 2 | 2 | 7986 | 1951 | 2333 | 2888 | 2920 | 0 |
| Bridges | Pi 2 | 2 | 8152 | 1835 | 2197 | 1 | 4 | 0 |
| Bridges | OpenCode 2 | 2 | 13643 | 3232 | 3584 | 28 | 31 | 0 |

| Runs | GETs | Responses 200 | Median ms | Longest ms | POSTs | Reused | Without headers | Headers but no body |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| fresh | 20 | 20 | 287.0 | 1319 | 97 | 59 | 0 | 0 |
| controlled | 16 | 16 | 347.5 | 3764 | 86 | 42 | 0 | 0 |
| shorter | 8 | 8 | 333.0 | 939 | 151 | 115 | 1 | 0 |

## Shorter path to an edit

Compare the retained build (Match) with a private variant (Fast) on the same two independent tasks. Only the preliminary editing guidance changes. Ask for the simplest solution within the given limits, one complete change followed by verification, and a concrete failure before correcting working code. No expected result, file name or task-specific hint is supplied. Run both orders with separate sessions and grade every saved version. Through first edit includes all model requests up to the first edit attempt. Review overlaps later requests.

| Task | Build | Successive edits /1320 | Full | Through first edit ms | First reasoning | Later requests ms | Review ms | Total ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Tickets | Fast | 1289 → 1320 | yes | 5618 | 1168 | 14325 | 11959 | 20432 |
| Tickets | Match | 1289 | no | 6138 | 1276 | 3706 | 1316 | 10536 |
| Bridges | Match | 1320 | yes | 10331 | 2249 | 6643 | 6166 | 17349 |
| Bridges | Fast | 1320 | yes | 16445 | 3270 | 9861 | 7251 | 28104 |
| Tickets | Match 2 | 1320 | yes | 5517 | 886 | 2657 | 2247 | 8491 |
| Tickets | Fast 2 | 1320 | yes | 10094 | 1432 | 5280 | 4297 | 16316 |
| Bridges | Fast 2 | 1216 | no | 21032 | 5478 | 16564 | 7438 | 38675 |
| Bridges | Match 2 | 1320 | yes | 10832 | 2221 | 6642 | 4718 | 17823 |

Both passed three of four. Fast fixed a zero-choice result that returned a score despite requiring an equal adjacent pair. Match left that error in one trial. Fast also misread the marked landing restriction as applying only to unit jumps in another trial. The first edit took 53,189 ms in total requests for Fast and 32,818 for Match. Median wall time rose from 13,942.5 to 24,268 ms. The candidate was discarded. One stale host observation deferred the final session until the next minute, before any task or generation started.

## Checks and next step

Focused race checks ran three times. The complete macOS race suite, module verification, vet and compile-only checks of binaries and tests for macOS arm64 and amd64, Linux amd64 and Windows amd64 passed. Two grading passes agreed. All 52 sessions with results used disposable private workspaces. No application tasks were created. The model was unloaded after each series. No paid services, release, upgrade or installation. Network stage timing on both physical ends remains unverified.

Keep stage 2 open. Replay the failed Bridges draft and guarded variants. Trace the initial argument into the reachable branch before checking ties. Compare the two zero-choice drafts from the guidance experiment. Compare a short first-transition review with the current one on working and faulty code. Count unnecessary edits and time after the first write. Check changed records with dependent values and preserve exact owner conditions across compaction. Collect paired stage timings only with both ends instrumented. Never retry an uncertain request.
