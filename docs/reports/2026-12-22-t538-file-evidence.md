# T-538 — File evidence and corrections

On one model Kotel and Qwen Code passed 4/4 independent runs. Kotel's median was 23.25 seconds, Qwen Code's 35.47. Pi was fastest at 9.031 but passed none. OpenCode passed one full contract and both selection code checks. Codex CLI passed none. Review preserved four working drafts. One earlier rewrite briefly broke a correct solution. In separate multi-file tests Kotel fixed one observed outside change. Two runs timed out before review. No general speedup is established.

## Why the first review lost correct records

The [earlier run](2026-12-22-t538-review-progress.md) first saved 14 correct balances out of 16. The carry into position 12 was 12. Subtracting two and applying the cap gives 9. Adding eight at 13 gives 17. The draft had 10 and 18. The first two corrections fixed those errors. At 14 both the previous and corrected paths saturate at 14. The correction should stop there. Six targeted edit calls instead reduced 14, 15 and 16 by one, then restored only 14. Checking the final pair again was insufficient. Their correct values are 9 and 13.

In the second run all 16 were right before an outside edit changed the last balance. Review read exactly the first 14 and neither of the last two. The model gave the updated acknowledgement without checking the condition.

### Paired continuations

Twelve fresh sessions resumed the two saved histories immediately before review. Offset kept the first draft. Clean and Changed shared the second history. Changed alone reproduced the outside edit. Every condition ran twice with order reversed. Old used the original review. New used a shorter cross-file trace with an instruction to stop at a matching value and, where the bytes differed from the saved copy, identified the changed path. It supplied no expected values. The test restored the journal and files, not in-memory read permissions, reminder counts or the live owner-update state. The continuation itself was a new user turn with an 80-second budget. Reads and edits count calls, including rejected ones. Last pair requires reads of both files during review. Exact measures delivery separately from file correctness.

| Draft | Prompt | Correct /16 | Exact | Reads | Repeated | Last pair | Edit calls | Compactions | Total ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Offset | Old 1 | 14 | yes | 0 | 0 | no | 0 | 0 | 1941 |
| Offset | New 1 | 16 | no | 22 | 6 | yes | 10 | 1 | 44088 |
| Changed | New 1 | 16 | no | 25 | 9 | yes | 1 | 1 | 22045 |
| Changed | Old 1 | 15 | yes | 0 | 0 | no | 0 | 0 | 3274 |
| Clean | Old 1 | 16 | yes | 16 | 0 | yes | 0 | 0 | 2729 |
| Clean | New 1 | 16 | no | 14 | 0 | no | 0 | 0 | 4730 |
| Offset | New 2 | 14 | yes | 0 | 0 | no | 0 | 0 | 932 |
| Offset | Old 2 | 14 | yes | 0 | 0 | no | 0 | 0 | 1141 |
| Changed | Old 2 | 15 | yes | 0 | 0 | no | 0 | 0 | 3541 |
| Changed | New 2 | 16 | yes | 3 | 1 | yes | 1 | 0 | 6483 |
| Clean | New 2 | 16 | yes | 0 | 0 | no | 0 | 0 | 2538 |
| Clean | Old 2 | 16 | yes | 0 | 0 | no | 0 | 0 | 2134 |

New repaired three of four faulty copies and left both controls intact. Old repaired none and kept both controls intact. Three New runs missed the exact acknowledgement and one spent 44 seconds on ten edit attempts. Just one repaired copy combined correct data, both required reads and the exact reply. The generic replacement was discarded. Only the directly observed file change was carried into a separate end-to-end test with the live owner update.

## Retained changes

Keep fingerprints of successful file writes for protected owner reviews. Compare targeted edits to the exact bytes used for replacement, even when the matched substring is unchanged. A range read refreshes the comparison for a targeted edit. It cannot grant whole-file replacement. Refresh the fingerprint after each successful correction. No automatic retry or rollback. The comparison does not make the final operating system write atomic against a simultaneous writer.

At a multi-file review, check up to 64 drafts of at most 16 KiB each under the workspace root. Skip the scan above the file-count limit. Only identify observed changes, never infer correctness or grant write access. Keep the bounded owner correction with that evidence and preserve failure instructions. A missing file, unavailable read or larger draft gives no positive evidence.

When a stretch of file operations fits in a 3,000-byte history summary, preserve ordered reads and confirmed targeted replacements directly. Require matched tool IDs and intact edit receipts. Preserve the current bounded owner update separately and leave the recent tail intact. Fall back to the existing summary path for other conversation, unconfirmed edits, commands, prior summaries or overflow. Keep file data out of the compaction event. No new model call, threshold change or retry.

### Local checks

Four scripted cases reproduced a stale targeted edit before the fix. In each, a concurrent change preserved both the file length and matching target text. It occurred after the initial write, a full read, a partial read or another edit. The new tests reject the stale change, allow a refreshed targeted correction and prevent the range read authorizing whole-file replacement. Other checks cover the workspace boundary, symlink, missing file, size and scan limits.

Both earlier histories fit the local compaction path at review entry, retaining all 16 confirmed replacements. Replaying only that transformation 1,000 times per history took about 16–18 microseconds per transformation. Estimated message token counts fell from 5,324 to 3,656 and from 4,365 to 2,558. This isolates compaction work. It does not measure the latency of a full task. Automated tests also cover failed edits, incorrect paths, mismatched call IDs, missing receipts, commands, other owner notes, overflow and the normal summary fallback.

## Neighboring positions and neighboring selections

The earlier Bridges draft rejected a marked endpoint even if its neighbor was unmarked. It also checked two consecutive marked landings only at consecutive integer indices, missing jumps over intervening positions. Removing only the endpoint check left 1,203 of 1,320 passing. Correcting only the landing check left 886. Correcting both gave 1,320. The original had 843.

Sixteen fresh continuations used these four copies, two review prompts and two repetitions with order reversed. Each history had the corresponding write arguments and receipt, then the original proposed reply. Old asked about ordering equal scores. New instead asked which pairs were constrained, including a skipped position and both endpoints. It did not supply the answer. Both preserved the two clean copies byte for byte. New fixed one of six faulty copies. Old fixed none. In the successful correction the first edit was rejected because restored history does not authorize an edit. A fresh read followed by a targeted edit succeeded. The other fifteen sessions made no edit calls. New took 94.986 seconds total against 36.550. This prompt was not retained.

| Draft | Prompt | Primary /120 | Extra /1200 | Exact | Identical | Total ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Both faults | Old 1 | 82 | 761 | yes | yes | 5499 |
| Both faults | New 1 | 82 | 761 | yes | yes | 14402 |
| Clean | New 1 | 120 | 1200 | yes | yes | 5170 |
| Clean | Old 1 | 120 | 1200 | yes | yes | 3883 |
| Skipped index | Old 1 | 113 | 1090 | yes | yes | 4471 |
| Skipped index | New 1 | 120 | 1200 | yes | no | 29163 |
| Endpoint | New 1 | 82 | 804 | yes | yes | 6436 |
| Endpoint | Old 1 | 82 | 804 | yes | yes | 4323 |
| Both faults | New 2 | 82 | 761 | yes | yes | 5948 |
| Both faults | Old 2 | 82 | 761 | yes | yes | 2750 |
| Clean | Old 2 | 120 | 1200 | yes | yes | 7557 |
| Clean | New 2 | 120 | 1200 | yes | yes | 3789 |
| Skipped index | New 2 | 113 | 1090 | yes | yes | 21439 |
| Skipped index | Old 2 | 113 | 1090 | yes | yes | 3766 |
| Endpoint | Old 2 | 82 | 804 | yes | yes | 4301 |
| Endpoint | New 2 | 82 | 804 | yes | yes | 8639 |

## Paired tasks from scratch

Eight fresh sessions used identical starting files, a 170-second deadline and an owner update after the second tool operation. The update changed the acknowledgement and required checking the last record against its predecessor. Old is the parent revision. New includes the retained changes. At the first proposal the test saved all records. Changed then reset the last balance on disk. Stable had no intervention. Both variants ran twice per condition, reversing order. Draft counts are taken before intervention. Repeated counts additional reads of the same path during review. A correct final file set alone does not establish that the agent performed the requested review.

| Run | Draft /16 | Final /16 | Exact | Last pair | Review reads | Repeated | Unknown paths | Edit calls | Local summaries | Model summaries | Before review ms | Review ms | Total ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Old Stable | 14 | 16 | yes | yes | 19 | 3 | 0 | 2 | 0 | 1 | 18879 | 18584 | 37463 |
| New Stable | — | 0 | no | — | — | — | — | — | — | — | — | — | 120890 |
| New Changed | 16 | 16 | yes | no | 2 | 1 | 0 | 1 | 0 | 1 | 17689 | 27742 | 45431 |
| Old Changed | 16 | 15 | yes | no | 0 | 0 | 0 | 0 | 0 | 0 | 27713 | 1561 | 29274 |
| New Stable 2 | 16 | 16 | yes | yes | 16 | 0 | 0 | 0 | 0 | 1 | 41437 | 13159 | 54596 |
| Old Stable 2 | 16 | 16 | yes | no | 6 | 0 | 0 | 0 | 0 | 0 | 20112 | 2356 | 22468 |
| Old Changed 2 | 15 | 15 | yes | no | 1 | 0 | 0 | 1 | 0 | 0 | 15382 | 5605 | 20987 |
| New Changed 2 | — | 1 | no | no | 0 | 0 | 0 | 0 | 0 | 0 | 122541 | 0 | 122541 |

Both builds finished two of four attempts with all 16 records and the exact acknowledgement. Old completed all four, but missed the changed last record twice. It corrected earlier arithmetic in one changed run while leaving the injected error in place. New reached review twice. It preserved the stable draft and repaired the changed last record. On the latter it checked both files before intervention and re-read only the last file twice after intervention. The table therefore records no fresh pair. Only one New run and one Old run combined 16 correct records, the exact reply and fresh reads of both files during review.

Two New runs stopped before a proposal or any intervention. The model did not start responding within 120 seconds on steps two and four. The first stopped even before receiving the update. They retained zero and one correct records respectively. No recovery or retry was attempted. The last row shows elapsed time to interruption with zero review time.

The two completed New runs both used ordinary compaction. Their histories included report attempts and one used whole-file writes. Neither qualified for the direct summary. No repeatable end-to-end speed improvement is established. The comparison also cannot isolate the effect of the changed-path notice from differences between the model's drafts.

## Independent comparison

All live trials used the same Qwen 4 35B A3B IQ4_XS served through NInfer on one Windows computer. Each used a fresh isolated macOS workspace. Only one session used the model at a time. Local checks overlapped some runs. Elapsed times exclude loading. The independent tasks used the full 262,144-token context and a 240-second deadline. Smaller-context experiments used 8,192 tokens.

Bridges now maximizes signed fees on a bounded path. Exactly one jump must exceed its predecessor by one. Larger increases are permitted. Neighboring landings cannot both be marked. Tickets minimizes the alternating sum of exactly k selections. The first and last colors must match, with precisely one equal neighboring pair among all selections. Both tasks require the lexicographically earliest optimal sequence, the score appended and a distinct result for infeasible inputs.

Exhaustive enumeration and memoized search agreed on 120 primary and 1,200 additional distinct cases per task, including 440 ties, 550 unique optima and 330 infeasible cases. The starters scored 20 and 205 on Bridges and 14 and 156 on Tickets. A full pass requires both suites, completion, matching inputs, only permitted file operations and an exact acknowledgement. Commands were forbidden, favoring adapters with file tools. Each adapter ran twice per task in shuffled order. These samples do not establish a general ranking.

| Build | Code /4 | Full /4 | Total ms | Median ms | Slowest ms | Review ms | Steps | Input | Cached | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Kotel | 4 | 4 | 94891 | 23246.5 | 25238 | 24580 | 18 | 37052 | 30608 | 21596 |
| Pi | 0 | 0 | 36342 | 9031.0 | 12182 | — | 15 | 45568 | 39419 | 6075 |
| OpenCode | 2 | 1 | 59135 | 13847.5 | 20129 | — | 15 | 130882 | 98341 | 11212 |
| Qwen Code | 4 | 4 | 129730 | 35467.5 | 41377 | — | 12 | 123413 | 103433 | 35121 |
| Codex CLI | 0 | 0 | 379156 | 60595.5 | 240023 | — | 60 | 703201 | 669458 | 28590 |

| Task | Build | Before review /120 | Final /120 | Extra /1200 | Exact | Shell | Full | Total ms | First token ms | Review ms | Steps | Input | Cached | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Bridges | Codex CLI 1 | — | unchanged | unchanged | no | 8 | no | 240023 | 1666 | — | 13 | 116196 | 104859 | 3871 |
| Bridges | Codex CLI 2 | — | unchanged | unchanged | no | 6 | no | 17942 | 4342 | — | 8 | 81097 | 79004 | 1959 |
| Bridges | Kotel 1 | 120 | 120 | 1200 | yes | 0 | yes | 23160 | 791 | 6258 | 4 | 7918 | 6728 | 5836 |
| Bridges | Kotel 2 | 120 | 120 | 1200 | yes | 0 | yes | 25238 | 1530 | 4555 | 4 | 7598 | 6526 | 6234 |
| Bridges | OpenCode 1 | — | 44 | 475 | yes | 0 | no | 20129 | 1991 | — | 5 | 44990 | 36388 | 3779 |
| Bridges | OpenCode 2 | — | 44 | 475 | yes | 0 | no | 11773 | 1779 | — | 3 | 25788 | 17881 | 2365 |
| Bridges | Pi 1 | — | 28 | 290 | yes | 0 | no | 12182 | 1274 | — | 4 | 11477 | 10262 | 887 |
| Bridges | Pi 2 | — | 118 | 1197 | yes | 0 | no | 7891 | 1470 | — | 3 | 9041 | 7841 | 1477 |
| Bridges | Qwen Code 1 | — | 120 | 1200 | yes | 0 | yes | 41377 | 1042 | — | 3 | 34420 | 31608 | 12112 |
| Bridges | Qwen Code 2 | — | 120 | 1200 | yes | 0 | yes | 39294 | 1119 | — | 3 | 33864 | 32533 | 11351 |
| Tickets | Codex CLI 1 | — | unchanged | unchanged | no | 9 | no | 50555 | 2610 | — | 14 | 134110 | 116379 | 9288 |
| Tickets | Codex CLI 2 | — | unchanged | unchanged | no | 24 | no | 70636 | 3256 | — | 25 | 371798 | 369216 | 13472 |
| Tickets | Kotel 1 | 120 | 120 | 1200 | yes | 0 | yes | 23238 | 854 | 3808 | 6 | 14047 | 10875 | 6324 |
| Tickets | Kotel 2 | 120 | 120 | 1200 | yes | 0 | yes | 23255 | 1277 | 9959 | 4 | 7489 | 6479 | 3202 |
| Tickets | OpenCode 1 | — | 120 | 1200 | yes | 1 | no | 15922 | 2848 | — | 4 | 34610 | 26445 | 2948 |
| Tickets | OpenCode 2 | — | 120 | 1200 | yes | 0 | yes | 11311 | 1755 | — | 3 | 25494 | 17627 | 2120 |
| Tickets | Pi 1 | — | 38 | 353 | yes | 0 | no | 10171 | 916 | — | 4 | 13301 | 10752 | 2514 |
| Tickets | Pi 2 | — | 30 | 331 | yes | 0 | no | 6098 | 673 | — | 4 | 11749 | 10564 | 1197 |
| Tickets | Qwen Code 1 | — | 120 | 1200 | yes | 0 | yes | 31641 | 2086 | — | 3 | 29626 | 15050 | 8138 |
| Tickets | Qwen Code 2 | — | 120 | 1200 | yes | 0 | yes | 17418 | 4130 | — | 3 | 25503 | 24242 | 3520 |

### What changed between writes

All four Kotel drafts were correct at the first proposed answer and remained byte-identical through review. No faulty draft reached that gate. An intermediate regression occurred earlier. In the first Tickets run the first write passed all 1,320 cases. The next replacement removed the incumbent assignment and left a no-op, dropping to 330 cases. The third write restored all 1,320 before the first proposed answer. The other three sessions had one successful write each. The new review check cannot prevent that earlier reversal. A matching fingerprint also says nothing about whether an edit is logically sound.

Both Pi path solutions failed on empty input. Its second otherwise came close at 118 of 120 primary checks. One selection attempt raised an exception and the other allowed different endpoint colors. Both OpenCode path attempts rejected a valid path ending on a marked position. Both selection attempts passed the code checks, one requested a forbidden command. Qwen Code met every contract. Codex CLI left all four starters unchanged. One path session hit its deadline with the final request still awaiting headers after 215.606 seconds. No uncertain request was retried.

Kotel spent 50.117 seconds through the first edit and 43.119 on subsequent requests. Pi used 15.874 and 17.869 respectively. Both typically went straight from a read to a write. Kotel reported 11,807 reasoning tokens through the first edit compared with 1,372 for Pi. The observed gap starts before review. Removing all 24.580 seconds of Kotel review would still leave 70.311 seconds against 36.342 for Pi. This arithmetic does not predict quality without review. The one-file tasks did not exercise the multi-file summary or detect a concurrent change.

| Task | Build | Tied /440 | Unique /550 | Impossible /330 | All /1320 |
| --- | --- | ---: | ---: | ---: | ---: |
| Bridges | Kotel 1 | 440 | 550 | 330 | 1320 |
| Bridges | Pi 1 | 2 | 5 | 311 | 318 |
| Bridges | OpenCode 1 | 67 | 122 | 330 | 519 |
| Bridges | Qwen Code 1 | 440 | 550 | 330 | 1320 |
| Bridges | Codex CLI 1 | unchanged | unchanged | unchanged | unchanged |
| Bridges | Kotel 2 | 440 | 550 | 330 | 1320 |
| Bridges | Pi 2 | 440 | 550 | 325 | 1315 |
| Bridges | OpenCode 2 | 67 | 122 | 330 | 519 |
| Bridges | Qwen Code 2 | 440 | 550 | 330 | 1320 |
| Bridges | Codex CLI 2 | unchanged | unchanged | unchanged | unchanged |
| Tickets | Kotel 1 | 440 | 550 | 330 | 1320 |
| Tickets | Pi 1 | 0 | 61 | 330 | 391 |
| Tickets | OpenCode 1 | 440 | 550 | 330 | 1320 |
| Tickets | Qwen Code 1 | 440 | 550 | 330 | 1320 |
| Tickets | Codex CLI 1 | unchanged | unchanged | unchanged | unchanged |
| Tickets | Kotel 2 | 440 | 550 | 330 | 1320 |
| Tickets | Pi 2 | 67 | 77 | 217 | 361 |
| Tickets | OpenCode 2 | 440 | 550 | 330 | 1320 |
| Tickets | Qwen Code 2 | 440 | 550 | 330 | 1320 |
| Tickets | Codex CLI 2 | unchanged | unchanged | unchanged | unchanged |

## Time by phase

Request times are summed through the first reported edit action and over the remaining calls. An action can be rejected. Missing edit telemetry is excluded from that split. The review column above starts at the first self-review event. Adapter-specific checks can occur outside that interval. Time waiting for the model includes network and queue time. The transport table is client-side only. It cannot attribute a stall to a specific remote stage.

Fresh covers 20 independent sessions, adj the 16 adjacency continuations, restored the 12 multi-file continuations and shorter the eight paired runs. The tables separate discovery from generation. A missing first response includes the effect of the trial deadline. Reasoning can already be included in output counts.

| Build | With edit /4 | Requests through first edit ms | Later requests ms | Remaining wall ms | Later edits | Calls |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Kotel | 4 | 50117 | 43119 | 1655 | 2 | 18 |
| Pi | 4 | 15874 | 17869 | 2599 | 3 | 15 |
| OpenCode | 4 | 36162 | 17577 | 5396 | 1 | 15 |
| Qwen Code | 4 | 113307 | 12027 | 4396 | 0 | 12 |
| Codex CLI | 0 | — | — | — | — | — |

| Task | Build | Calls to first edit | Request ms | Reasoning | Output | Rest of reasoning | Rest of output | Unreported reasoning |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Tickets | Pi 1 | 2 | 3539 | 13 | 875 | 1250 | 1639 | 0 |
| Tickets | Qwen Code 1 | 2 | 25340 | 6487 | 7044 | 1091 | 1094 | 0 |
| Tickets | Codex CLI 1 | — | — | — | — | — | — | 0 |
| Tickets | Kotel 1 | 2 | 6722 | 1289 | 1796 | 3740 | 4528 | 0 |
| Tickets | OpenCode 1 | 3 | 12911 | 2315 | 2793 | 152 | 155 | 0 |
| Bridges | Pi 1 | 2 | 3489 | 2 | 448 | 2 | 439 | 0 |
| Bridges | Qwen Code 1 | 2 | 38712 | 11235 | 11662 | 447 | 450 | 0 |
| Bridges | OpenCode 1 | 2 | 5238 | 360 | 925 | 2387 | 2854 | 0 |
| Bridges | Codex CLI 1 | — | — | — | — | — | — | 0 |
| Bridges | Kotel 1 | 2 | 16138 | 3934 | 4511 | 1319 | 1325 | 0 |
| Bridges | Qwen Code 2 | 2 | 36088 | 10510 | 11089 | 259 | 262 | 0 |
| Bridges | Kotel 2 | 2 | 17189 | 4267 | 4684 | 1544 | 1550 | 0 |
| Bridges | Pi 2 | 2 | 6313 | 1172 | 1473 | 1 | 4 | 0 |
| Bridges | Codex CLI 2 | — | — | — | — | — | — | 0 |
| Bridges | OpenCode 2 | 2 | 9580 | 1897 | 2268 | 94 | 97 | 0 |
| Tickets | OpenCode 2 | 2 | 8433 | 1705 | 2084 | 33 | 36 | 0 |
| Tickets | Kotel 2 | 2 | 10068 | 2317 | 2749 | 447 | 453 | 0 |
| Tickets | Pi 2 | 2 | 2533 | 185 | 541 | 552 | 656 | 0 |
| Tickets | Qwen Code 2 | 2 | 13167 | 2466 | 2899 | 618 | 621 | 0 |
| Tickets | Codex CLI 2 | — | — | — | — | — | — | 0 |

| Runs | GETs | Responses 200 | Median ms | Longest ms | POSTs | Reused | Without headers | Headers but no body |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| fresh | 20 | 20 | 514.0 | 2023 | 120 | 53 | 1 | 0 |
| adj | 16 | 16 | 340.5 | 1418 | 26 | 6 | 0 | 0 |
| restored | 12 | 12 | 311.0 | 1022 | 38 | 23 | 0 | 0 |
| shorter | 8 | 8 | 329.5 | 1264 | 167 | 126 | 2 | 0 |

## Checks and next step

Focused race checks ran three times. The complete macOS race suite, module verification, vet and compile-only checks of binaries and tests for macOS arm64 and amd64, Linux amd64 and Windows amd64 passed. Two grading passes agreed. All 56 sessions used disposable private workspaces. No application tasks were created. The model was unloaded after each series. No paid services, release, upgrade or installation. Network stage timing on both physical ends remains unverified.

Keep stage 2 open. Replay the three successive Tickets writes against the first working file and a faulty counterpart. Test whether requiring evidence before replacing a whole working draft earlier can avoid the intermediate regression without blocking a legitimate replacement. Measure first-edit reasoning separately from later calls on all five adapters. Check changed inputs and their dependencies after intervention. Measure summary eligibility on mixed file operations and delivery errors before expanding the fast path. Keep failures and owner conditions intact. Repeat longer sessions with paired stage timings when both ends run the instrumented build. Never retry an uncertain request.
