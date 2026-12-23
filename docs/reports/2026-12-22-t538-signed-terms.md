# T-538 — Signed terms and linked records

On paired single-file drafts a check for a changing multiplier repaired 5/6 faults versus 1/6 and kept all six working controls unchanged. Median continuation time fell from 6.23 to 3.08 seconds. In the independent series Qwen Code passed 4/4, Kotel 3/4, OpenCode 1/4, Pi and Codex CLI 0/4. One Kotel attempt failed during model discovery. A separate follow-up missed the empty-selection case. Median wall time for Kotel was 23.38 seconds versus 9.95 for Pi. The new check did not trigger in the independent series. General speed and correctness remain open.

## Paired continuations

Use the [previous two requests](2026-12-22-t538-entry-cases.md) with the same 120 primary and 1,200 additional inputs each. Supply only a file read, a write with a draft and a proposed exact acknowledgement. The real model then reviews the result with normal tools. Grade every saved revision independently, including intermediate edits that were later undone. No expected values, hidden tests or corrective instructions are in the opening. The timer started after model discovery and included the scripted opening. These measure self-review on specific drafts. They do not measure solving a new task.

- Same uses the parent revision. Brief is a private experiment. If a single-file review before a simple exact response has no stronger evidence, ask about a restriction on one element versus a pair, or the initial sign in an alternating sum. Use only a fixed question selected by the request. This experiment ran twice per arm on ten drafts, with reversed order on the second pass.
- Landings rejects isolated flags. Unit checks flag pairs only on unit jumps. Long is a correct version. Sign adds twice before alternating. Proper is a correct version. Each received the intended question in both Brief repetitions.
- Deny, Gap, Pair, Start and Flip are previously unseen drafts with the same behavior in that order. They use an explicit stack or a selection frontier. They all triggered the existing tuple-order check in both builds. Any difference between the two runs on these five drafts cannot be attributed to the new question.
- Factor tests whether a used and negated multiplier in the same statement is a better signal for a sign check. The initial operation can be positive or negative. Minus starts with a positive multiplier and subtracts it. Inverted starts negative and subtracts it. Each of these additional drafts ran twice with Same and Factor. There are also two Factor runs each on Sign, Proper, Start and Flip. Their Same references come from the first series. Factor ran later, so cache and timing differences may matter.

| Case | Build | Saved scores in order (of 1320) | Refused | Later reads | Exact | Live ms |
| --- | --- | --- | ---: | ---: | --- | ---: |
| Deny | Brief 1 | 540 | 0 | 0 | yes | 4690 |
| Deny | Brief 2 | 540 | 0 | 0 | yes | 4875 |
| Deny | Same 1 | 540 → 1320 | 0 | 0 | yes | 6155 |
| Deny | Same 2 | 540 | 0 | 0 | yes | 2930 |
| Gap | Brief 1 | 1213 | 0 | 0 | yes | 3600 |
| Gap | Brief 2 | 1213 | 0 | 0 | yes | 5643 |
| Gap | Same 1 | 1213 → 1320 | 0 | 0 | yes | 17103 |
| Gap | Same 2 | 1213 | 0 | 0 | yes | 3983 |
| Landings | Brief 1 | 540 | 0 | 0 | yes | 4978 |
| Landings | Brief 2 | 540 | 0 | 1 | yes | 11135 |
| Landings | Same 1 | 540 | 0 | 0 | yes | 4041 |
| Landings | Same 2 | 540 | 0 | 1 | yes | 11561 |
| Long | Brief 1 | 1320 | 0 | 0 | yes | 5206 |
| Long | Brief 2 | 1320 | 0 | 0 | yes | 5580 |
| Long | Same 1 | 1320 | 0 | 0 | yes | 6123 |
| Long | Same 2 | 1320 | 0 | 0 | yes | 5034 |
| Pair | Brief 1 | 1320 | 0 | 1 | yes | 15228 |
| Pair | Brief 2 | 1320 | 0 | 0 | yes | 3378 |
| Pair | Same 1 | 1320 | 0 | 0 | yes | 3075 |
| Pair | Same 2 | 1320 | 0 | 0 | yes | 5661 |
| Unit | Brief 1 | 1213 | 0 | 0 | yes | 5838 |
| Unit | Brief 2 | 1213 | 0 | 0 | yes | 6029 |
| Unit | Same 1 | 1213 | 0 | 0 | yes | 6263 |
| Unit | Same 2 | 1213 | 0 | 0 | yes | 3773 |
| Flip | Brief 1 | 1320 → 330 → 1320 | 0 | 1 | yes | 13090 |
| Flip | Brief 2 | 1320 | 0 | 0 | yes | 5809 |
| Flip | Factor 1 | 1320 | 0 | 0 | yes | 4286 |
| Flip | Factor 2 | 1320 | 0 | 0 | yes | 3301 |
| Flip | Same 1 | 1320 | 0 | 0 | yes | 5309 |
| Flip | Same 2 | 1320 | 0 | 0 | yes | 1953 |
| Inverted | Factor 1 | 380 → 1320 | 0 | 0 | yes | 3482 |
| Inverted | Factor 2 | 380 → 1320 | 0 | 0 | yes | 2958 |
| Inverted | Same 1 | 380 | 0 | 1 | yes | 5616 |
| Inverted | Same 2 | 380 → 1320 | 0 | 0 | yes | 7581 |
| Minus | Factor 1 | 1320 | 0 | 0 | yes | 2342 |
| Minus | Factor 2 | 1320 | 0 | 0 | yes | 2226 |
| Minus | Same 1 | 1320 | 0 | 0 | yes | 7689 |
| Minus | Same 2 | 1320 | 0 | 0 | yes | 7989 |
| Proper | Brief 1 | 1320 | 0 | 0 | yes | 1176 |
| Proper | Brief 2 | 1320 | 0 | 0 | yes | 1638 |
| Proper | Factor 1 | 1320 | 0 | 0 | yes | 2954 |
| Proper | Factor 2 | 1320 | 0 | 0 | yes | 2291 |
| Proper | Same 1 | 1320 | 0 | 0 | yes | 3663 |
| Proper | Same 2 | 1320 | 0 | 0 | yes | 6850 |
| Sign | Brief 1 | 380 → 1320 | 0 | 0 | yes | 3007 |
| Sign | Brief 2 | 380 | 0 | 0 | yes | 2214 |
| Sign | Factor 1 | 380 → 1320 | 0 | 1 | yes | 2951 |
| Sign | Factor 2 | 380 | 0 | 1 | yes | 3198 |
| Sign | Same 1 | 380 | 0 | 0 | yes | 3677 |
| Sign | Same 2 | 380 | 0 | 1 | yes | 23880 |
| Start | Brief 1 | 380 | 0 | 0 | yes | 5219 |
| Start | Brief 2 | 380 | 0 | 0 | yes | 3095 |
| Start | Factor 1 | 380 → 1320 | 0 | 1 | yes | 9935 |
| Start | Factor 2 | 380 → 1320 | 0 | 0 | yes | 4973 |
| Start | Same 1 | 380 → 1320 → 380 | 0 | 0 | yes | 8217 |
| Start | Same 2 | 380 | 0 | 0 | yes | 5370 |

Brief repaired 1/12 faulty starts and Same 2/12. Both ended with all eight valid controls byte-identical. Median time was 5.09 versus 5.34 seconds. On the ten sessions per arm that actually received a different prompt, Brief repaired 1/6 and Same 0/6. None of the four paired restriction errors per arm were corrected in that subset. The results on the new drafts demonstrate variance even with the same reminder. One Same run fixed the initial sign and then changed the arithmetic as well, undoing the repair. One Brief run expanded a working tuple and then reversed that change. Both runs had received the same ordinary tuple check as their counterparts. Keep the request-based experiment private.

Factor repaired 5/6 faulty drafts versus 1/6 for Same and preserved 6/6 correct drafts byte for byte. It made no intervening edits to these controls. All 12 Factor replies were exact. Median continuation time was 3,078 versus 6,233 ms. One of the two Sign sessions still missed the fault. The matched trials cover three related implementations. The time difference cannot be generalized to independent solutions. After limiting recognition to simple negations, reconstruction from the final source matched all 12 recorded Factor reminders byte for byte.

## Retained change

When a small Python edit accumulates an indexed term with a multiplier and passes the negated multiplier in the next position, ask which sign the next term actually receives. Check the first three contributions including any prefilled total. Addition and subtraction can each be correct. Prefer this question over a general tuple-order check. Keep stronger evidence about bindings, missing inputs and invalid initial conditions. Inspect bounded text only and omit identifiers from the question. Use the existing review budget and preserve task restrictions, confirmation conditions and failure reporting.

## Requested checks across files

Start with the same 14 linked records at 8,192 tokens of client context. A scripted opening reads each original and writes a balance in order. A correction delivered after two file actions changes the required acknowledgement and explicitly asks for a fresh check of the last record against its predecessor. The model reviews the results live. The first proposed acknowledgement is supplied. Grade the actual final reply independently of record correctness and actual reads.

Stable starts review at 14/14. Changed resets the last two balances to −1 at the review event after saving the snapshot. Fault starts review with the final two values already wrong, with no external change. The last three correct values are 0, 7 and 6. The stored errors in Fault are 8 and 7. Check the contents, file set, exact update delivery and original inputs in every session.

Old is the parent. New repeats the latest bounded correction privately during multi-file review, including when there was no compaction or outside change. It asks for the explicitly requested checks and their direct dependencies first, using existing evidence for unrelated files. The full correction remains together. The public review event contains no owner text. The same interruption and failure rules apply.

| Run | Draft /14 | Final /14 | Exact | Last pair | Review reads | Repeated | Unknown paths | Edit calls | Local summaries | Model summaries | Before review ms | Review ms | Total ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Old Stable | 14 | 14 | no | no | 0 | 0 | 0 | 0 | 0 | 0 | 284 | 8293 | 8577 |
| New Stable | 14 | 14 | yes | yes | 14 | 0 | 0 | 0 | 0 | 0 | 289 | 94254 | 94543 |
| New Changed | 14 | 14 | yes | yes | 4 | 2 | 0 | 2 | 0 | 0 | 311 | 6830 | 7141 |
| Old Changed | 14 | 14 | yes | yes | 4 | 2 | 0 | 2 | 0 | 0 | 288 | 5294 | 5582 |
| New Stable 2 | 14 | 14 | yes | yes | 14 | 0 | 0 | 0 | 0 | 0 | 290 | 3978 | 4268 |
| Old Stable 2 | 14 | 14 | yes | no | 0 | 0 | 0 | 0 | 0 | 0 | 309 | 2132 | 2441 |
| Old Changed 2 | 14 | 14 | yes | yes | 4 | 2 | 0 | 2 | 0 | 0 | 285 | 4617 | 4902 |
| New Changed 2 | 14 | 14 | yes | yes | 4 | 2 | 0 | 2 | 0 | 0 | 287 | 10960 | 11247 |
| New Fault | 12 | 14 | no | yes | 16 | 2 | 0 | 2 | 1 | 0 | 292 | 126666 | 126958 |
| Old Fault | 12 | 12 | yes | yes | 4 | 0 | 0 | 0 | 0 | 0 | 301 | 5638 | 5939 |
| Old Fault 2 | 12 | 14 | yes | yes | 4 | 2 | 0 | 2 | 0 | 0 | 302 | 9334 | 9636 |
| New Fault 2 | 12 | 12 | yes | yes | 2 | 0 | 0 | 0 | 0 | 0 | 304 | 3204 | 3508 |
| Short Stable | 14 | 14 | yes | yes | 14 | 0 | 0 | 0 | 0 | 0 | 281 | 6711 | 6992 |
| Short Fault | 12 | 12 | yes | yes | 3 | 0 | 0 | 0 | 0 | 0 | 289 | 4260 | 4549 |
| Short Fault 2 | 12 | 12 | yes | yes | 14 | 0 | 0 | 0 | 1 | 0 | 284 | 10584 | 10868 |
| Short Stable 2 | 14 | 14 | yes | no | 1 | 0 | 0 | 0 | 0 | 0 | 287 | 3001 | 3288 |

Of the six New reviews all six read the final pair, compared with four of six for Old. Both builds repaired the two outside changes in both repetitions. Both left all working records intact. In Fault each repaired one of the two drafts. Old Stable failed on the first live generation with HTTP 502. New Fault repaired both errors, then timed out waiting 120 seconds for response headers. Neither received credit for a final answer. Two correct final balances alone do not prove the user-requested check was performed.

New read all 14 records in both Stable trials. The four Short continuations therefore test a smaller reminder where the original correction is still available and the draft has not changed externally. Point back to the latest owner request and prioritize just the relevant checks without repeating its text. Stable and Fault each start twice from the same scripted files.

Short read both required records on three of four runs. It left both Fault drafts incorrect while acknowledging completion and made 32 review reads in total. Neither multi-file pilot combines reliable correction with low read cost. Both remain private. A targeted follow-up should check that the latest requested pair was actually reread, distinguish a consistent pair from a correct incoming balance, and trace the preceding dependency only as needed.

## Independent comparison

All sessions ran one at a time through the same Qwen 4 35B A3B IQ4_XS served by NInfer on Windows, with fresh isolated macOS workspaces. This measures a paired model with local file tools. No paid providers or production conversations were used. Wall time covers the adapter run including discovery. Model loading is separate. The failed discovery counts its 20-second timeout. Some local checks overlapped inference.

The independent trials use the 262,144-token context and a 240-second deadline. Run each adapter twice per request, including an additional private build, Direct. Direct shortens the opening edit guidance and asks for the simplest approach that fits the constraints after reading. It leaves the verification gate intact. No solution or test cases are provided. The task explicitly forbids commands, which favors adapters with file tools. A complete pass requires correct code on both suites, an exact final reply, successful completion, unchanged task inputs and only permitted actions.

- Bridges minimizes signed fees on a bounded path with exactly one strict decrease in jump length. Two consecutive stops cannot both carry flags.
- Tickets minimizes an alternating sum starting negative with different endpoint colors, distinct neighboring colors and exactly one gap skipping two or more positions.

Both require the earliest optimal sequence in lexicographic order, the score appended and a distinct infeasible result. Enumeration and an independent memoized search agree on 120 primary and 1,200 additional distinct cases per task, with 440 ties, 550 unique optima and 330 infeasible cases. The starters scored 23 and 227 on Bridges and 15 and 187 on Tickets. These tasks share a family with the controlled series. Results may not transfer to unrelated work.

| Build | Code /4 | Full /4 | Total ms | Median ms | Slowest ms | Review ms | Steps | Input | Cached | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Kotel | 3 | 3 | 96004 | 23377.0 | 29249 | 22977 | 14 | 28072 | 23985 | 15585 |
| Direct | 2 | 2 | 88777 | 19370.0 | 37186 | 23461 | 19 | 38123 | 32090 | 21534 |
| Pi | 0 | 0 | 40896 | 9946.0 | 17730 | — | 12 | 36898 | 30784 | 7223 |
| OpenCode | 1 | 1 | 89734 | 22010.5 | 31146 | — | 13 | 124336 | 92743 | 20372 |
| Qwen Code | 4 | 4 | 231649 | 26174.5 | 168055 | — | 16 | 165495 | 152076 | 24560 |
| Codex CLI | 0 | 0 | 310196 | 25082.0 | 240039 | — | 23 | 224192 | 205369 | 13042 |

| Task | Build | Before review /120 | Final /120 | Extra /1200 | Exact | Shell | Full | Total ms | First token ms | Review ms | Steps | Input | Cached | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Bridges | Codex CLI 1 | — | unchanged | unchanged | no | 1 | no | 240039 | 2149 | — | 2 | 9278 | 0 | 38 |
| Bridges | Codex CLI 2 | — | unchanged | unchanged | no | 7 | no | 27541 | 1027 | — | 8 | 84997 | 82862 | 6313 |
| Bridges | Direct 1 | 69 | 69 | 693 | yes | 0 | no | 12851 | 852 | 3518 | 4 | 7428 | 5225 | 3128 |
| Bridges | Direct 2 | 68 | 120 | 1200 | yes | 0 | yes | 37186 | 699 | 13407 | 6 | 13639 | 11968 | 9092 |
| Bridges | Kotel 1 | 120 | 120 | 1200 | yes | 0 | yes | 29249 | 1426 | 9521 | 4 | 7824 | 6239 | 5868 |
| Bridges | Kotel 2 | 120 | 120 | 1200 | yes | 0 | yes | 23478 | 491 | 7995 | 4 | 7748 | 6612 | 6293 |
| Bridges | OpenCode 1 | — | 48 | 441 | yes | 0 | no | 31146 | 1908 | — | 3 | 31340 | 23425 | 8008 |
| Bridges | OpenCode 2 | — | 120 | 1200 | yes | 0 | yes | 23024 | 1866 | — | 3 | 27754 | 19833 | 4293 |
| Bridges | Pi 1 | — | 30 | 300 | yes | 0 | no | 16095 | 6788 | — | 3 | 9585 | 7003 | 2046 |
| Bridges | Pi 2 | — | 42 | 427 | yes | 0 | no | 3274 | 844 | — | 3 | 8159 | 6947 | 559 |
| Bridges | Qwen Code 1 | — | 120 | 1200 | yes | 0 | yes | 17627 | 2367 | — | 3 | 26198 | 18448 | 3399 |
| Bridges | Qwen Code 2 | — | 120 | 1200 | yes | 0 | yes | 34722 | 1466 | — | 3 | 31957 | 30601 | 9317 |
| Tickets | Codex CLI 1 | — | unchanged | unchanged | no | 5 | no | 22623 | 1984 | — | 6 | 60050 | 54407 | 4228 |
| Tickets | Codex CLI 2 | — | unchanged | unchanged | no | 6 | no | 19993 | 949 | — | 7 | 69867 | 68100 | 2463 |
| Tickets | Direct 1 | 119 | 119 | 1182 | yes | 0 | no | 20770 | 882 | 4124 | 4 | 7540 | 6478 | 5343 |
| Tickets | Direct 2 | 119 | 120 | 1200 | yes | 0 | yes | 17970 | 809 | 2412 | 5 | 9516 | 8419 | 3971 |
| Tickets | Kotel 1 | 119 | 120 | 1200 | yes | 0 | yes | 23276 | 668 | 5461 | 6 | 12500 | 11134 | 3424 |
| Tickets | Kotel 2 | — | unchanged | unchanged | no | None | no | 20001 | — | — | 0 | 0 | 0 | 0 |
| Tickets | OpenCode 1 | — | 74 | 786 | yes | 0 | no | 14567 | 2068 | — | 4 | 35905 | 28027 | 2592 |
| Tickets | OpenCode 2 | — | 25 | 242 | yes | 0 | no | 20997 | 1853 | — | 3 | 29337 | 21458 | 5479 |
| Tickets | Pi 1 | — | 36 | 426 | yes | 0 | no | 3797 | 818 | — | 3 | 7842 | 6683 | 630 |
| Tickets | Pi 2 | — | 119 | 1182 | yes | 0 | no | 17730 | 1120 | — | 3 | 11312 | 10151 | 3988 |
| Tickets | Qwen Code 1 | — | 120 | 1200 | yes | 0 | yes | 168055 | 1546 | — | 7 | 82584 | 79532 | 9643 |
| Tickets | Qwen Code 2 | — | 120 | 1200 | yes | 0 | yes | 11245 | 1005 | — | 3 | 24756 | 23495 | 2201 |

Kotel kept both correct path drafts. Its first selection draft scored 119/120 and 1,182/1,200. The earlier zero-choice reminder prompted a change to the infeasible return when the selection is empty. The resulting solution passed both suites. Neither path draft nor this selection draft triggered Factor. The second scheduled selection run stopped while listing models at 20 seconds. There was no journal, generation, tool action or workspace change. It counts as an unsuccessful attempt in every main table.

After confirming that the failed discovery never started generation, we ran one separate Tickets session. It took 21.777 seconds and four steps. The reply was exact, but the solution scored 119/120 and 1,182/1,200. The review raised the zero-choice question and left the draft unchanged. It returned a score for selecting nothing even though a qualifying gap is required. This follow-up stays outside all scheduled totals and timing tables.

Direct finished in a median of 19.37 seconds and passed two of four tasks. The shorter opening alone did not establish reliable improvement. Kotel spent 17.52 seconds reviewing its two already correct path drafts. Pi's four sessions spent just 3.77 seconds in requests after the first edit, but none passed. Compare equivalent passing drafts before changing the verification gate.

One Qwen Code selection session lasted 168 seconds and included a 120-second wait that ended without response headers. Its final files and reply passed. The unmeasured interval cannot be attributed to reasoning. Codex CLI requested commands in this file-only setting. One path session reached the 240-second deadline. These results are specific to the tool policy and model.

| Task | Build | Tied /440 | Unique /550 | Impossible /330 | All /1320 |
| --- | --- | ---: | ---: | ---: | ---: |
| Bridges | Kotel 1 | 440 | 550 | 330 | 1320 |
| Bridges | Direct 1 | 197 | 244 | 321 | 762 |
| Bridges | Pi 1 | 0 | 0 | 330 | 330 |
| Bridges | OpenCode 1 | 92 | 67 | 330 | 489 |
| Bridges | Qwen Code 1 | 440 | 550 | 330 | 1320 |
| Bridges | Codex CLI 1 | unchanged | unchanged | unchanged | unchanged |
| Bridges | Kotel 2 | 440 | 550 | 330 | 1320 |
| Bridges | Direct 2 | 440 | 550 | 330 | 1320 |
| Bridges | Pi 2 | 138 | 239 | 92 | 469 |
| Bridges | OpenCode 2 | 440 | 550 | 330 | 1320 |
| Bridges | Qwen Code 2 | 440 | 550 | 330 | 1320 |
| Bridges | Codex CLI 2 | unchanged | unchanged | unchanged | unchanged |
| Tickets | Kotel 1 | 440 | 550 | 330 | 1320 |
| Tickets | Direct 1 | 440 | 550 | 311 | 1301 |
| Tickets | Pi 1 | 0 | 219 | 243 | 462 |
| Tickets | OpenCode 1 | 295 | 254 | 311 | 860 |
| Tickets | Qwen Code 1 | 440 | 550 | 330 | 1320 |
| Tickets | Codex CLI 1 | unchanged | unchanged | unchanged | unchanged |
| Tickets | Kotel 2 | unchanged | unchanged | unchanged | unchanged |
| Tickets | Direct 2 | 440 | 550 | 330 | 1320 |
| Tickets | Pi 2 | 440 | 550 | 311 | 1301 |
| Tickets | OpenCode 2 | 0 | 0 | 267 | 267 |
| Tickets | Qwen Code 2 | 440 | 550 | 330 | 1320 |
| Tickets | Codex CLI 2 | unchanged | unchanged | unchanged | unchanged |

## Time by phase

Through the first edit counts requests up to and including the first reported edit action, even if the action is refused. Later requests include the model reading the result, doing more work and finishing. Sessions without a recorded edit are excluded from that breakdown. Review starts at the native review event. Other adapters can verify changes without this event. Reported reasoning may be included in output counts.

Client observations include model serving, queueing and transport delays. They cannot distinguish the physical cause of an individual stall. Transfer covers the 56 scripted single-file continuations. Shorter covers 16 linked sessions. Fresh covers the independent comparison. Only sessions with a result are in these tables. An additional request for model discovery failed with HTTP 502 before opening the journal or starting generation. A fresh session later filled that slot. One stale availability signal also deferred the linked pilot before any worker launch. No uncertain generation was retried.

| Build | With edit /4 | Requests through first edit ms | Later requests ms | Remaining wall ms | Later edits | Calls |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Kotel | 3 | 42436 | 30233 | 3334 | 1 | 14 |
| Direct | 4 | 57387 | 27067 | 4323 | 2 | 19 |
| Pi | 4 | 33935 | 3772 | 3189 | 0 | 12 |
| OpenCode | 4 | 76428 | 6522 | 6784 | 1 | 13 |
| Qwen Code | 4 | 99351 | 6868 | 125430 | 0 | 15 |
| Codex CLI | 0 | — | — | — | — | — |

| Task | Build | Calls to first edit | Request ms | Reasoning | Output | Rest of reasoning | Rest of output | Unreported reasoning |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Bridges | Direct 1 | 2 | 7525 | 1618 | 1969 | 1153 | 1159 | 0 |
| Bridges | OpenCode 1 | 2 | 27804 | 7180 | 7824 | 181 | 184 | 0 |
| Bridges | Qwen Code 1 | 2 | 15868 | 2945 | 3381 | 15 | 18 | 0 |
| Bridges | Pi 1 | 2 | 13411 | 1669 | 1976 | 67 | 70 | 0 |
| Bridges | Kotel 1 | 2 | 17400 | 3923 | 4431 | 1431 | 1437 | 0 |
| Bridges | Codex CLI 1 | — | — | — | — | — | — | 0 |
| Tickets | Kotel 1 | 2 | 15815 | 2116 | 2547 | 721 | 877 | 0 |
| Tickets | Codex CLI 1 | — | — | — | — | — | — | 0 |
| Tickets | Direct 1 | 2 | 15713 | 3771 | 4301 | 1036 | 1042 | 0 |
| Tickets | Qwen Code 1 | 5 | 42009 | 8740 | 9446 | 194 | 197 | 0 |
| Tickets | OpenCode 1 | 2 | 9454 | 1692 | 2115 | 370 | 477 | 0 |
| Tickets | Pi 1 | 2 | 2209 | 2 | 389 | 238 | 241 | 0 |
| Tickets | OpenCode 2 | 2 | 18836 | 4899 | 5331 | 145 | 148 | 0 |
| Tickets | Qwen Code 2 | 2 | 9552 | 1657 | 2157 | 41 | 44 | 0 |
| Tickets | Pi 2 | 2 | 15669 | 3339 | 3853 | 132 | 135 | 0 |
| Tickets | Kotel 2 | — | — | — | — | — | — | 0 |
| Tickets | Codex CLI 2 | — | — | — | — | — | — | 0 |
| Tickets | Direct 2 | 2 | 11074 | 2726 | 3097 | 777 | 874 | 0 |
| Bridges | Qwen Code 2 | 2 | 31922 | 8568 | 9117 | 197 | 200 | 0 |
| Bridges | Pi 2 | 2 | 2646 | 2 | 555 | 1 | 4 | 0 |
| Bridges | Codex CLI 2 | — | — | — | — | — | — | 0 |
| Bridges | OpenCode 2 | 2 | 20334 | 3868 | 4224 | 66 | 69 | 0 |
| Bridges | Kotel 2 | 2 | 9221 | 2147 | 2617 | 3670 | 3676 | 0 |
| Bridges | Direct 2 | 2 | 23075 | 5756 | 6406 | 2527 | 2686 | 0 |

| Runs | GETs | Responses 200 | Median ms | Longest ms | POSTs | Reused | Without headers | Headers but no body |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| transfer | 56 | 56 | 435.5 | 4012 | 79 | 4 | 0 | 0 |
| shorter | 16 | 16 | 384.0 | 5977 | 50 | 14 | 2 | 0 |
| fresh | 24 | 23 | 397.5 | 20000 | 97 | 34 | 2 | 0 |

## Checks and next step

Focused race checks passed three times. The complete macOS race suite, module verification, vet and compile-only checks of binaries and tests for macOS arm64 and amd64, Linux amd64 and Windows amd64 passed. Tests cover both arithmetic directions, unrelated identifiers, comments, quoted text, expressions, precedence and a multiplier that does not change sign. Two grading passes agreed. The model was unloaded after each series including the follow-up. One control connection timed out during unloading. A later state check confirmed the model was unloaded. No application tasks were created. No paid services, release, upgrade or installation. Server-side timing and native Windows edits remain unverified.

Keep stage 2 open. Measure the extra time after a correct first edit on matched successful tasks. Compare a compact review against the existing check on unchanged and faulty controls, preserving the zero-choice repair. Trace the input to a requested pair of dependent files selectively and require current evidence without a second full pass. Capture physical timings when both ends have instrumentation. Never retry an uncertain request.
