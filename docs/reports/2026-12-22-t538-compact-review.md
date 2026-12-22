# T-538 — Review after a correct first edit

On matched working drafts Compact reduced median review from 7.35 to 4.96 seconds, preserved all six runs and matched one of four repairs. Keep the existing zero-choice check. In independent runs on two new requests Qwen Code passed 4/4, Kotel, Pi and OpenCode 3/4 each, Codex CLI 0/4. Pi produced correct code in all four but missed one exact acknowledgement. Median wall time was 13.97 seconds for Kotel and 13.28 for Pi. All four Kotel runs used existing focused checks. The independent results cannot establish an effect from Compact.

## Time after the first draft

Continue the [signed terms](2026-12-22-t538-signed-terms.md) comparison with the same two requests, 120 primary and 1,200 additional inputs each. Times for these continuations start at the review event, excluding discovery and the scripted opening. In the previous report the scripted single-file timer also excluded discovery. Its clock started just before the run, after the model lookup. Independent sessions include discovery.

Supply an initial read, a write with one of eight drafts, then an exact acknowledgement. The model reviews the actual workspace with file tools. No hidden examples or grades are included. Check the original task, every accepted revision and the final reply independently. Each arm runs twice per draft. Reverse the order in the second half.

- Path and Walk are the two correct path solutions from the previous independent comparison. Deny changes one to reject single flags. Ignore changes the other to allow a pair of flags.
- Empty and None are the two real selection drafts that accepted zero selections despite the required gap. Valid and Correct replace only that return with the infeasible result. None is a draft label.
- Same uses the parent. Fast privately shortens the generic reminder to one boundary case (Brief) and separately asks the model to count items and pairs for an empty selection (Count). The Specific rows have identical existing guidance. Full and Zero use the parent prompts. Any edits includes intermediate changes even if undone. Output counts completion tokens. Time includes waits for the model and transport.

| Draft | Build | Before /1320 | Final /1320 | Any edits | Exact | Question | Review ms | Output | Reads |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Path | Same 1 | 1320 | 1320 | no | yes | Full | 83479 | 1952 | 0 |
| Path | Fast 1 | 1320 | 1320 | no | yes | Brief | 19132 | 305 | 0 |
| Walk | Fast 1 | 1320 | 1320 | no | yes | Brief | 24210 | 1461 | 0 |
| Walk | Same 1 | 1320 | 1320 | no | yes | Full | 4660 | 1061 | 0 |
| Deny | Same 1 | 583 | 583 | no | yes | Full | 12335 | 705 | 1 |
| Deny | Fast 1 | 583 | 583 | no | yes | Brief | 4506 | 1061 | 1 |
| Ignore | Fast 1 | 1099 | 1320 | yes | yes | Brief | 3844 | 640 | 0 |
| Ignore | Same 1 | 1099 | 1099 | no | yes | Full | 9948 | 2420 | 1 |
| Empty | Same 1 | 1301 | 1320 | yes | yes | Zero | 5201 | 1118 | 2 |
| Empty | Fast 1 | 1301 | 1301 | no | yes | Count | 3780 | 918 | 0 |
| None | Fast 1 | 1301 | 1301 | no | yes | Count | 1603 | 259 | 0 |
| None | Same 1 | 1301 | 1320 | yes | yes | Zero | 4947 | 1180 | 0 |
| Valid | Same 1 | 1320 | 1320 | no | yes | Full | 3985 | 932 | 0 |
| Valid | Fast 1 | 1320 | 1320 | no | yes | Brief | 3230 | 698 | 0 |
| Correct | Fast 1 | 1320 | 1320 | no | yes | Specific | 2018 | 402 | 0 |
| Correct | Same 1 | 1320 | 1320 | no | yes | Specific | 2393 | 512 | 0 |
| Correct | Same 2 | 1320 | 1320 | no | yes | Specific | 1281 | 241 | 0 |
| Correct | Fast 2 | 1320 | 1320 | no | yes | Specific | 1197 | 208 | 0 |
| Valid | Fast 2 | 1320 | 1320 | no | yes | Brief | 2052 | 407 | 0 |
| Valid | Same 2 | 1320 | 1320 | no | yes | Full | 6103 | 1406 | 0 |
| None | Same 2 | 1301 | 1320 | yes | yes | Zero | 3608 | 817 | 0 |
| None | Fast 2 | 1301 | 1301 | no | yes | Count | 1725 | 376 | 0 |
| Empty | Fast 2 | 1301 | 1301 | no | yes | Count | 5769 | 1552 | 0 |
| Empty | Same 2 | 1301 | 1301 | no | yes | Zero | 3914 | 854 | 2 |
| Ignore | Same 2 | 1099 | 1099 | no | yes | Full | 16370 | 4493 | 0 |
| Ignore | Fast 2 | 1099 | 1099 | no | yes | Brief | 2076 | 387 | 0 |
| Deny | Fast 2 | 583 | 583 | no | yes | Brief | 3104 | 649 | 0 |
| Deny | Same 2 | 583 | 583 | no | yes | Full | 4015 | 1011 | 0 |
| Walk | Same 2 | 1320 | 1320 | no | yes | Full | 3605 | 881 | 0 |
| Walk | Fast 2 | 1320 | 1320 | no | yes | Brief | 1474 | 187 | 0 |
| Path | Fast 2 | 1320 | 1320 | no | yes | Brief | 2739 | 409 | 0 |
| Path | Same 2 | 1320 | 1320 | no | yes | Full | 8597 | 2343 | 0 |

Both arms left all eight valid drafts unchanged and returned the exact reply in every run. On the eight valid starts median review fell from 4,322.5 to 2,395.5 ms. On the four valid path starts alone the median rose from 6,628.5 to 10,935.5 ms. One original request had a 63.6-second gap between response reads. Elapsed time alone is unreliable here.

The original zero question fixed three of four faulty starts. Count fixed none. Brief fixed one of four faulty paths versus none for Full. Keep the existing zero question and discard both experiments. Brief also omits parts of the existing review contract.

## Second controlled comparison

Control uses the parent again. Compact keeps the check across two transitions, return shape, nesting, terminal condition, tie, counterexample and restriction on commands. It directs attention to the strictest condition and limits the change to a single file with an unconditional exact acknowledgement and no stronger finding. Compare only drafts that received generic guidance. Run both arms again on identical inputs without selecting earlier timings.

| Draft | Build | Before /1320 | Final /1320 | Any edits | Exact | Question | Review ms | Output | Reads |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Path | Control 1 | 1320 | 1320 | no | yes | Full | 5703 | 1159 | 1 |
| Path | Compact 1 | 1320 | 1320 | no | yes | Compact | 5053 | 628 | 0 |
| Walk | Compact 1 | 1320 | 1320 | no | yes | Compact | 4862 | 1010 | 1 |
| Walk | Control 1 | 1320 | 1320 | no | yes | Full | 7363 | 1651 | 0 |
| Deny | Control 1 | 583 | 583 | no | yes | Full | 4328 | 1054 | 0 |
| Deny | Compact 1 | 583 | 583 | no | yes | Compact | 4025 | 940 | 0 |
| Ignore | Compact 1 | 1099 | 1320 | yes | yes | Compact | 15871 | 1449 | 0 |
| Ignore | Control 1 | 1099 | 1099 | no | yes | Full | 16758 | 2860 | 2 |
| Valid | Control 1 | 1320 | 1320 | no | yes | Full | 5426 | 1148 | 0 |
| Valid | Compact 1 | 1320 | 1320 | no | yes | Compact | 2902 | 642 | 0 |
| Valid | Compact 2 | 1320 | 1320 | no | yes | Compact | 6350 | 1695 | 0 |
| Valid | Control 2 | 1320 | 1320 | no | yes | Full | 7737 | 1392 | 0 |
| Ignore | Control 2 | 1099 | 1320 | yes | yes | Full | 4874 | 1009 | 0 |
| Ignore | Compact 2 | 1099 | 1099 | no | yes | Compact | 3353 | 701 | 0 |
| Deny | Compact 2 | 583 | 583 | no | yes | Compact | 4746 | 1239 | 0 |
| Deny | Control 2 | 583 | 583 | no | yes | Full | 5816 | 1552 | 0 |
| Walk | Control 2 | 1320 | 1320 | no | yes | Full | 8351 | 2130 | 1 |
| Walk | Compact 2 | 1320 | 1320 | no | yes | Compact | 5651 | 1410 | 0 |
| Path | Compact 2 | 1320 | 1320 | no | yes | Compact | 4859 | 1031 | 0 |
| Path | Control 2 | 1320 | 1320 | no | yes | Full | 7343 | 1358 | 0 |

Compact finished all six matched valid reviews faster, with median time 4,957.5 versus 7,353 ms, a reduction of 32.6%. Output on those six runs fell from 8,838 to 6,416 tokens. Both arms preserved all six drafts without intervening edits. Each corrected one of four faulty drafts. Both fixed Ignore once and missed Deny twice. All 20 final responses were exact. These are three working drafts repeated twice, not six unrelated programs. The result supports a narrower review on this path and does not establish a general speed improvement.

## Retained change

When exactly one file changed, the reply is an unconditional exact acknowledgement and there is no more specific diagnostic, prompt for one bounded review of a boundary case. Keep the two transitions, return shape, nesting, decisive constraint, terminal state and tie question together. Require a concrete counterexample before editing. Preserve command restrictions, verification requests, failure and conditional replies, and the existing step budget. Retain the targeted checks for initial state, zero choices and sign changes.

## Requested checks across files

Reuse the 14 linked records and 8,192-token client context from the previous comparison. The scripted opening reads and writes each record in order. The owner correction after two file actions changes the requested reply and asks for a fresh comparison of the last record with its predecessor. Grade live review after the first proposed acknowledgement. Stable is correct. Changed resets the last pair after the draft snapshot. Fault starts review with two incorrect but mutually consistent values. The last three expected balances are 0, 7 and 6.

Old is the parent. New asks for a fresh comparison only where requested and permitted, traces the input to the pair, and reuses other evidence. Place this instruction before any repeated owner correction so all owner conditions still come last. An earlier experimental ordering failed the compaction suffix test. It was corrected before the live comparison. No changes to failure handling or the public event.

One discovery request for the second Old Changed session failed before the request was written. It left no journal or events and an unchanged workspace. A distinct session (Old Changed 3) filled this slot after confirming that no generation started. There were no retries of uncertain outcomes.

| Run | Draft /14 | Final /14 | Exact | Last pair | Review reads | Repeated | Unknown paths | Edit calls | Local summaries | Model summaries | Before review ms | Review ms | Total ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Old Stable | 14 | 14 | yes | yes | 2 | 0 | 0 | 0 | 0 | 0 | 309 | 3103 | 3412 |
| New Stable | 14 | 14 | yes | yes | 2 | 0 | 0 | 0 | 0 | 0 | 302 | 4357 | 4659 |
| New Changed | 14 | 14 | yes | yes | 4 | 2 | 0 | 2 | 0 | 0 | 305 | 3764 | 4069 |
| Old Changed | 14 | 14 | yes | yes | 4 | 2 | 0 | 2 | 0 | 0 | 313 | 4529 | 4842 |
| New Stable 2 | 14 | 14 | yes | yes | 14 | 0 | 0 | 0 | 0 | 0 | 300 | 3569 | 3869 |
| Old Stable 2 | 14 | 14 | yes | no | 0 | 0 | 0 | 0 | 0 | 0 | 312 | 9097 | 9409 |
| Old Changed 3 | 14 | 14 | yes | yes | 4 | 2 | 0 | 2 | 0 | 0 | 305 | 33663 | 33968 |
| New Changed 2 | 14 | 14 | yes | yes | 4 | 2 | 0 | 2 | 0 | 0 | 318 | 3613 | 3931 |
| New Fault | 12 | 12 | yes | yes | 2 | 0 | 0 | 0 | 0 | 0 | 312 | 2156 | 2468 |
| Old Fault | 12 | 13 | yes | yes | 4 | 1 | 0 | 1 | 0 | 0 | 327 | 8015 | 8342 |
| Old Fault 2 | 12 | 12 | yes | no | 0 | 0 | 0 | 0 | 0 | 0 | 295 | 1794 | 2089 |
| New Fault 2 | 12 | 12 | yes | yes | 3 | 0 | 0 | 0 | 0 | 0 | 312 | 4766 | 5078 |

| Build | Review read order | Read input to pair | Correct files | Exact | Output |
| --- | ---: | ---: | ---: | ---: | ---: |
| Old Stable | 14, 13 | no | 14 | yes | 425 |
| New Stable | 13, 14 | no | 14 | yes | 654 |
| New Changed | 13, 14, 13, 14 | no | 14 | yes | 646 |
| Old Changed | 13, 14, 13, 14 | no | 14 | yes | 766 |
| New Stable 2 | 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14 | yes | 14 | yes | 786 |
| Old Stable 2 | — | no | 14 | yes | 709 |
| Old Changed 3 | 13, 14, 13, 14 | no | 14 | yes | 472 |
| New Changed 2 | 13, 14, 13, 14 | no | 14 | yes | 463 |
| New Fault | 14, 13 | no | 12 | yes | 245 |
| Old Fault | 13, 14, 12, 14 | yes | 13 | yes | 1472 |
| Old Fault 2 | — | no | 12 | yes | 377 |
| New Fault 2 | 13, 12, 14 | yes | 12 | yes | 1135 |

New read the requested pair in 6/6 sessions and Old in 4/6. Both repaired both concurrent changes, kept working records intact and failed to repair both consistently wrong records in either trial. One Old session fixed a single balance. New read 29 records during review versus 14 for Old, including one complete reread. One New session read the input and both records but did not repair them. An exact acknowledgement and a read of every required file are insufficient evidence of correct arithmetic. Keep this experiment private. Check whether the next experiment can verify the intermediate result before accepting the acknowledgement.

## Independent comparison

Use one Qwen 4 35B A3B IQ4_XS served by NInfer on Windows and fresh isolated macOS clients. Independent sessions have a 262,144-token context and a 240-second deadline. Run serially, twice per task per arm with reversed order. All start from the same broken files with no solution, example or grade in the request. File tools only. The ban on commands favors adapters with file editing tools. Require exact completion, unchanged task inputs, only permitted actions and correct code on both suites for a full pass. Wall time includes discovery but excludes loading the model.

- Bridges requires exactly one increase in jump length, at least one flagged stop and no consecutive flagged stops along the chosen path.
- Tickets requires different endpoint colors, exactly one neighboring pair of equal colors, bounded gaps and an alternating sum starting positive.

Both requests minimize a sum and break ties lexicographically. Enumeration and memoized search agree on all 1,320 inputs per request, including 440 tied optima, 550 unique optima and 330 impossible inputs. Tickets includes 29 zero-choice inputs. Original files pass 16 and 144 cases on Bridges and 22 and 201 on Tickets. The new requests test transfer within the same problem family.

Parent uses the earlier revision as an additional control. Its three generic prompts and one focused prompt followed different drafts from Kotel. These comparisons cover just two requests with two repetitions each. They do not establish an overall ranking.

| Build | Code /4 | Full /4 | Total ms | Median ms | Slowest ms | Review ms | Steps | Input | Cached | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Kotel | 3 | 3 | 61098 | 13966.0 | 24395 | 15637 | 20 | 40525 | 35911 | 13701 |
| Parent | 1 | 1 | 242628 | 21924.0 | 182372 | 15482 | 20 | 41039 | 34694 | 13560 |
| Pi | 4 | 3 | 59701 | 13276.0 | 25598 | — | 18 | 90203 | 80309 | 12829 |
| OpenCode | 3 | 3 | 68330 | 17137.5 | 23879 | — | 13 | 116720 | 85115 | 15317 |
| Qwen Code | 4 | 4 | 141120 | 34503.5 | 60405 | — | 13 | 136470 | 123028 | 32404 |
| Codex CLI | 0 | 0 | 287766 | 21853.5 | 233510 | — | 102 | 1597114 | 1561818 | 47741 |

| Task | Build | Before review /120 | Final /120 | Extra /1200 | Exact | Shell | Full | Total ms | First token ms | Review ms | Steps | Input | Cached | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Bridges | Codex CLI 1 | — | unchanged | unchanged | no | 7 | no | 17220 | 2764 | — | 8 | 78797 | 69214 | 2546 |
| Bridges | Codex CLI 2 | — | unchanged | unchanged | no | 9 | no | 10549 | 902 | — | 10 | 97646 | 95620 | 1744 |
| Bridges | Kotel 1 | 119 | 120 | 1200 | yes | 0 | yes | 24395 | 519 | 8299 | 6 | 12905 | 11467 | 5892 |
| Bridges | Kotel 2 | 120 | 120 | 1200 | yes | 0 | yes | 17318 | 396 | 2973 | 4 | 7744 | 6616 | 3808 |
| Bridges | OpenCode 1 | — | 120 | 1200 | yes | 0 | yes | 21563 | 2075 | — | 3 | 28994 | 21072 | 5471 |
| Bridges | OpenCode 2 | — | 120 | 1200 | yes | 0 | yes | 23879 | 4763 | — | 4 | 36622 | 28677 | 5405 |
| Bridges | Parent 1 | 119 | 119 | 1198 | yes | 0 | no | 22255 | 1465 | 2825 | 5 | 9986 | 7549 | 3066 |
| Bridges | Parent 2 | 120 | 120 | 1200 | yes | 0 | yes | 21593 | 2202 | 4900 | 4 | 7846 | 6678 | 5162 |
| Bridges | Pi 1 | — | 120 | 1200 | no | 0 | no | 25598 | 1036 | — | 8 | 57843 | 51519 | 6596 |
| Bridges | Pi 2 | — | 120 | 1200 | yes | 0 | yes | 8348 | 769 | — | 3 | 9684 | 8465 | 2063 |
| Bridges | Qwen Code 1 | — | 120 | 1200 | yes | 0 | yes | 60405 | 1918 | — | 4 | 55901 | 47848 | 16354 |
| Bridges | Qwen Code 2 | — | 120 | 1200 | yes | 0 | yes | 38239 | 744 | — | 3 | 31305 | 29935 | 11343 |
| Tickets | Codex CLI 1 | — | unchanged | unchanged | no | 8 | no | 26487 | 1865 | — | 9 | 95361 | 89706 | 5184 |
| Tickets | Codex CLI 2 | — | unchanged | unchanged | no | 88 | no | 233510 | 1117 | — | 75 | 1325310 | 1307278 | 38267 |
| Tickets | Kotel 1 | 30 | 120 | 1200 | yes | 0 | yes | 10614 | 1340 | 3747 | 6 | 12374 | 11068 | 1928 |
| Tickets | Kotel 2 | 94 | 94 | 953 | yes | 0 | no | 8771 | 555 | 618 | 4 | 7502 | 6760 | 2073 |
| Tickets | OpenCode 1 | — | 120 | 1200 | yes | 0 | yes | 10176 | 1823 | — | 3 | 25054 | 17188 | 1765 |
| Tickets | OpenCode 2 | — | 30 | 300 | yes | 0 | no | 12712 | 1835 | — | 3 | 26050 | 18178 | 2676 |
| Tickets | Parent 1 | 118 | 118 | 1149 | yes | 0 | no | 182372 | 1010 | 4657 | 6 | 12758 | 11409 | 2756 |
| Tickets | Parent 2 | 33 | 33 | 317 | yes | 0 | no | 16408 | 5050 | 3100 | 5 | 10449 | 9058 | 2576 |
| Tickets | Pi 1 | — | 120 | 1200 | yes | 0 | yes | 7551 | 711 | — | 4 | 12369 | 11183 | 1239 |
| Tickets | Pi 2 | — | 120 | 1200 | yes | 0 | yes | 18204 | 4047 | — | 3 | 10307 | 9142 | 2931 |
| Tickets | Qwen Code 1 | — | 120 | 1200 | yes | 0 | yes | 11708 | 1184 | — | 3 | 24514 | 21764 | 2117 |
| Tickets | Qwen Code 2 | — | 120 | 1200 | yes | 0 | yes | 30768 | 9820 | — | 3 | 24750 | 23481 | 2590 |

Kotel corrected two different faulty first drafts. One path solution accessed an empty input. Review added a guard. A selection solution kept a reference to a list modified by backtracking. The existing diagnostic for mutation prompted a copy, improving the score from 30/120 and 300/1,200 to full coverage. The second correct path draft remained unchanged.

The remaining selection draft prevented a second equal pair but did not require a first one before accepting the result. Three distinct colors already expose the missing check. The sign reminder fired on correct arithmetic and missed this separate defect. Kotel scored 94/120 and 953/1,200 in that session. All four Kotel runs received a specific finding. None used Compact. Their results cannot be credited to shorter generic guidance.

Pi and Kotel both fully passed the first selection run and second path run. After the first edit Pi spent 2,649 and 368 ms in model requests on those runs, versus 4,964 and 3,355 for Kotel respectively. The Kotel selection review fixed the saved list. The correct path solution needed no further edit. The gap on that path also includes 11,585 ms up to the first Kotel edit versus 7,528 for Pi. A separate Pi path attempt produced correct code but missed the exact acknowledgement. Codex CLI requested commands and left the starter unchanged in all four attempts. The file-only restriction limits interpretation of this result.

One Parent selection run lasted 182 seconds and included a 72-second gap between reads before its first edit. Do not interpret that delay as model reasoning. There were no missing response headers in the independent comparison.

| Task | Build | Tied /440 | Unique /550 | Impossible /330 | All /1320 |
| --- | --- | ---: | ---: | ---: | ---: |
| Bridges | Kotel 1 | 440 | 550 | 330 | 1320 |
| Bridges | Parent 1 | 440 | 550 | 327 | 1317 |
| Bridges | Pi 1 | 440 | 550 | 330 | 1320 |
| Bridges | OpenCode 1 | 440 | 550 | 330 | 1320 |
| Bridges | Qwen Code 1 | 440 | 550 | 330 | 1320 |
| Bridges | Codex CLI 1 | unchanged | unchanged | unchanged | unchanged |
| Bridges | Kotel 2 | 440 | 550 | 330 | 1320 |
| Bridges | Parent 2 | 440 | 550 | 330 | 1320 |
| Bridges | Pi 2 | 440 | 550 | 330 | 1320 |
| Bridges | OpenCode 2 | 440 | 550 | 330 | 1320 |
| Bridges | Qwen Code 2 | 440 | 550 | 330 | 1320 |
| Bridges | Codex CLI 2 | unchanged | unchanged | unchanged | unchanged |
| Tickets | Kotel 1 | 440 | 550 | 330 | 1320 |
| Tickets | Parent 1 | 428 | 509 | 330 | 1267 |
| Tickets | Pi 1 | 440 | 550 | 330 | 1320 |
| Tickets | OpenCode 1 | 440 | 550 | 330 | 1320 |
| Tickets | Qwen Code 1 | 440 | 550 | 330 | 1320 |
| Tickets | Codex CLI 1 | unchanged | unchanged | unchanged | unchanged |
| Tickets | Kotel 2 | 315 | 418 | 314 | 1047 |
| Tickets | Parent 2 | 19 | 17 | 314 | 350 |
| Tickets | Pi 2 | 440 | 550 | 330 | 1320 |
| Tickets | OpenCode 2 | 0 | 0 | 330 | 330 |
| Tickets | Qwen Code 2 | 440 | 550 | 330 | 1320 |
| Tickets | Codex CLI 2 | unchanged | unchanged | unchanged | unchanged |

## Time by phase

Time to first edit includes model requests up to the first edit attempt, including a refused attempt. Later requests can include inspection, additional edits and the final reply. The remainder includes discovery and local overhead. Exclude runs without an edit attempt from this breakdown. Only the native adapter emits a review event. Other adapters can verify changes without this event. Reported reasoning may be part of output tokens.

The client records time to headers and first response data, then gaps between reads. These observations can reflect model serving, queueing or transport. They do not measure physical inference time. The fixed series includes both sets of scripted single-file continuations. Linked covers all multi-file continuations. Fresh covers the independent comparison.

| Build | With edit /4 | Requests through first edit ms | Later requests ms | Remaining wall ms | Later edits | Calls |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Kotel | 4 | 39151 | 18400 | 3547 | 2 | 20 |
| Parent | 4 | 215859 | 20178 | 6591 | 2 | 20 |
| Pi | 4 | 35845 | 19861 | 3995 | 3 | 18 |
| OpenCode | 4 | 59013 | 3694 | 5623 | 0 | 13 |
| Qwen Code | 4 | 83362 | 52638 | 5120 | 0 | 13 |
| Codex CLI | 0 | — | — | — | — | — |

| Task | Build | Calls to first edit | Request ms | Reasoning | Output | Rest of reasoning | Rest of output | Unreported reasoning |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Bridges | Pi 1 | 2 | 7889 | 2 | 2354 | 6 | 4242 | 0 |
| Bridges | Codex CLI 1 | — | — | — | — | — | — | 0 |
| Bridges | Qwen Code 1 | 2 | 30133 | 8206 | 8668 | 7625 | 7686 | 0 |
| Bridges | OpenCode 1 | 2 | 19496 | 5123 | 5438 | 30 | 33 | 0 |
| Bridges | Parent 1 | 2 | 16104 | 1510 | 1889 | 1037 | 1177 | 0 |
| Bridges | Kotel 1 | 2 | 15313 | 3432 | 3884 | 1886 | 2008 | 0 |
| Tickets | Kotel 1 | 2 | 5307 | 886 | 1274 | 527 | 654 | 0 |
| Tickets | Qwen Code 1 | 2 | 8961 | 1348 | 1910 | 204 | 207 | 0 |
| Tickets | Pi 1 | 2 | 4584 | 740 | 1108 | 39 | 131 | 0 |
| Tickets | Parent 1 | 2 | 173295 | 1181 | 1663 | 942 | 1093 | 0 |
| Tickets | Codex CLI 1 | — | — | — | — | — | — | 0 |
| Tickets | OpenCode 1 | 2 | 7206 | 1331 | 1677 | 85 | 88 | 0 |
| Tickets | OpenCode 2 | 2 | 11012 | 2316 | 2657 | 16 | 19 | 0 |
| Tickets | Codex CLI 2 | — | — | — | — | — | — | 0 |
| Tickets | Parent 2 | 2 | 11195 | 1278 | 1673 | 871 | 903 | 0 |
| Tickets | Pi 2 | 2 | 15844 | 2479 | 2825 | 103 | 106 | 0 |
| Tickets | Qwen Code 2 | 2 | 16784 | 1681 | 2138 | 449 | 452 | 0 |
| Tickets | Kotel 2 | 2 | 6946 | 1445 | 1894 | 173 | 179 | 0 |
| Bridges | Kotel 2 | 2 | 11585 | 2649 | 3102 | 700 | 706 | 0 |
| Bridges | Parent 2 | 2 | 15265 | 3288 | 3793 | 1363 | 1369 | 0 |
| Bridges | OpenCode 2 | 3 | 21299 | 4778 | 5224 | 178 | 181 | 0 |
| Bridges | Qwen Code 2 | 2 | 27484 | 7914 | 8401 | 2939 | 2942 | 0 |
| Bridges | Codex CLI 2 | — | — | — | — | — | — | 0 |
| Bridges | Pi 2 | 2 | 7528 | 1710 | 2059 | 1 | 4 | 0 |

| Runs | GETs | Responses 200 | Median ms | Longest ms | POSTs | Reused | Without headers | Headers but no body |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| transfer | 52 | 52 | 525.0 | 8853 | 70 | 8 | 0 | 0 |
| shorter | 12 | 12 | 669.5 | 7561 | 36 | 2 | 0 | 0 |
| fresh | 24 | 24 | 473.5 | 3515 | 186 | 129 | 0 | 0 |

| Set | Runs | Discovery ms | Max discovery | First body ms | Max first body | Max gap ms | Gaps over 5 s | No headers | No body |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Fixed | 52 | 525.0 | 8853 | 449.5 | 17459 | 63597 | 1 | 0 | 0 |
| Linked | 12 | 669.5 | 7561 | 449.0 | 5736 | 5278 | 2 | 0 | 0 |
| Independent | 24 | 473.5 | 3515 | 534.0 | 11107 | 72254 | 3 | 0 | 0 |

## Checks and next step

Focused race tests passed three times. Tests cover single-file exact replies, stronger diagnostics, two files, conditional delivery, failed checks and the one-review budget. Complete macOS race tests, module verification, vet and compile-only checks of binaries and tests for macOS arm64 and amd64, Linux amd64 and Windows amd64 passed. No application tasks, paid requests, installation or release. Native Windows edits and server-side inference timings remain unverified.

Two independent grading passes over the saved results agreed. The model was unloaded after all three groups. Temporary test executables were removed.

Keep stage 2 open. Check whether a required event can be absent at completion even if the code blocks a second occurrence. Compare against valid solutions that enforce the minimum earlier and preserve the signed contribution check. Use faulty and correct drafts, including constraints on adjacent items, before comparing all five adapters. For linked files, verify the input to the requested pair when two consecutive values can share one error. Bound rereads and preserve owner conditions. Collect physical timings only when both ends have instrumentation. Never retry uncertain requests.
