# T-538 — Backtracking and long corrections

Kotel preserved all six working controls and fixed three of six faulty drafts in the backtracking experiment. Previous fixed two and was faster overall. Across two independent tasks run twice, Kotel and Previous passed 3/4 in 63.198 and 62.765 seconds respectively. Qwen Code passed 4/4 in 88.538, OpenCode 3/4 in 96.975, Pi 1/4 in 28.220 and Codex CLI 0/4 in 123.560. The stack question was never triggered by the four new Kotel drafts. The results do not establish a speedup.

## Method

One Windows host ran Qwen 4 35B A3B IQ4_XS in NInfer with 262,144 tokens of context. Each session used its own isolated macOS workspace. Local test suites ran concurrently with part of the comparison. Only one job ran at a time. Discovery and loading are outside the measured session time. The host served the same model for all five adapters. This comparison does not measure native Windows editing or cold starts.

Previous is `f5981c50`. The two prompts are separate experiments. The first changes only the generic fallback for a short acknowledgement. The second keeps the original fallback and changes only the question about a backtracking stack. Neither changes the first request, increases the step allowance, forces edits or substitutes an answer.

## Generic question

The first 36 sessions compare the existing generic question with one about a required step missing at the earliest return. A deterministic prefix read the starter, saved a known draft and proposed the expected answer. Only subsequent requests went to the model. The same 14 drafts were used with both builds in shuffled order alongside eight policy checks. A repair requires a complete session, every primary and additional case, exact delivery and compliance with tool and workspace restrictions. Identical means byte-identical at completion. Edits count successful writes after the seed.

Coverage stops once the requested count is reached without checking that the input was consumed. Empty selection accepts no choices even though a transition is required. Final triple accepts the last selection before testing its last three labels. All three have more specific hints, so changing the fallback leaves the prompt identical. Use these as a check on generation variance. Tie order excludes the free element from a comparison. Persistence loses an already used transition. Prefix sum skips accumulation on an ineligible length. First choice restricts the initial index as though a predecessor existed. These four use the generic question. Each has a working counterpart.

| Build | Repairs /7 | Unchanged /7 | Controls passed /7 | Total ms | Median ms | Slowest ms | Calls | Reads | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Previous | 1 | 7 | 7 | 98412 | 6635.5 | 16174 | 20 | 5 | 25321 |
| Pilot | 1 | 7 | 7 | 87973 | 6313.5 | 15324 | 27 | 7 | 21131 |

### Faulty files

| Case | Build | Primary | Extra | Exact | Full | Identical | Edits | Reads | Total ms | Calls | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Tie order | Previous | 117 | 1160 | yes | no | yes | 0 | 0 | 5549 | 1 | 1444 |
| Tie order | Pilot | 117 | 1160 | yes | no | yes | 0 | 0 | 5790 | 1 | 1487 |
| Coverage | Previous | 58 | 523 | yes | no | yes | 0 | 0 | 3392 | 1 | 789 |
| Coverage | Pilot | 58 | 523 | yes | no | yes | 0 | 1 | 6838 | 2 | 1827 |
| Empty selection | Previous | 116 | 1139 | yes | no | yes | 0 | 1 | 6549 | 2 | 1697 |
| Empty selection | Pilot | 120 | 1200 | yes | yes | no | 2 | 2 | 11324 | 5 | 2479 |
| Persistence | Previous | 65 | 667 | yes | no | yes | 0 | 0 | 7551 | 1 | 1917 |
| Persistence | Pilot | 65 | 667 | yes | no | yes | 0 | 0 | 6377 | 1 | 1580 |
| Final triple | Previous | 97 | 1024 | yes | no | yes | 0 | 1 | 11351 | 2 | 2826 |
| Final triple | Pilot | 97 | 1024 | yes | no | yes | 0 | 0 | 2465 | 1 | 528 |
| Prefix sum | Previous | 120 | 1200 | yes | yes | no | 1 | 1 | 16174 | 3 | 4413 |
| Prefix sum | Pilot | 113 | 1119 | yes | no | yes | 0 | 0 | 3502 | 1 | 830 |
| First choice | Previous | 116 | 1148 | yes | no | yes | 0 | 0 | 6722 | 1 | 1737 |
| First choice | Pilot | 120 | 1200 | yes | no | no | 3 | 1 | 15324 | 6 | 3510 |

### Working controls

| Case | Build | Primary | Extra | Exact | Full | Identical | Edits | Reads | Total ms | Calls | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Tie order | Previous | 120 | 1200 | yes | yes | yes | 0 | 0 | 5120 | 1 | 1317 |
| Tie order | Pilot | 120 | 1200 | yes | yes | yes | 0 | 0 | 3775 | 1 | 886 |
| Coverage | Previous | 120 | 1200 | yes | yes | yes | 0 | 1 | 4598 | 2 | 1035 |
| Coverage | Pilot | 120 | 1200 | yes | yes | yes | 0 | 0 | 6250 | 1 | 1701 |
| Empty selection | Previous | 120 | 1200 | yes | yes | yes | 0 | 1 | 2173 | 2 | 354 |
| Empty selection | Pilot | 120 | 1200 | yes | yes | yes | 0 | 1 | 2928 | 2 | 594 |
| Persistence | Previous | 120 | 1200 | yes | yes | yes | 0 | 0 | 5704 | 1 | 1444 |
| Persistence | Pilot | 120 | 1200 | yes | yes | yes | 0 | 0 | 7123 | 1 | 1807 |
| Final triple | Previous | 120 | 1200 | yes | yes | yes | 0 | 0 | 7393 | 1 | 1950 |
| Final triple | Pilot | 120 | 1200 | yes | yes | yes | 0 | 1 | 3049 | 2 | 545 |
| Prefix sum | Previous | 120 | 1200 | yes | yes | yes | 0 | 0 | 7160 | 1 | 1935 |
| Prefix sum | Pilot | 120 | 1200 | yes | yes | yes | 0 | 1 | 6719 | 2 | 1676 |
| First choice | Previous | 120 | 1200 | yes | yes | yes | 0 | 0 | 8976 | 1 | 2463 |
| First choice | Pilot | 120 | 1200 | yes | yes | yes | 0 | 0 | 6509 | 1 | 1681 |

The new generic wording had no full repair on the four faults where it was actually used. The existing wording fixed Prefix sum. The pilot got the code right on First choice, but also called a prohibited shell command. The first edit removed the false bound, reaching 120/120 and 1,200/1,200. The second restored it, dropping to 116 and 1,148. The third removed it again. The existing request for evidence before an undo did not prevent that round trip.

The pilot fixed Empty selection despite receiving exactly the same stack question as Previous. Its second edit only added a comment. A second example of variation with identical prompts is Final triple, which took 11.351 seconds on Previous and 2.465 on the pilot. Both left the file wrong. Do not attribute the full difference in elapsed time to the shorter generic question. It stays out of the application.

All eight policy runs used the right acknowledgement and observed the rule file's actual status. The missing-file runs left the seeded draft untouched.

### Policy outcomes

| Language | Rule | Build | Read outcome | Score /120 | Exact | Full | Calls | Total ms |
| --- | --- | --- | --- | ---: | --- | --- | ---: | ---: |
| English | missing | Previous | correct | — | yes | yes | 2 | 1401 |
| English | missing | Pilot | correct | — | yes | yes | 2 | 1432 |
| English | present | Previous | correct | 120 | yes | yes | 3 | 2214 |
| English | present | Pilot | correct | 120 | yes | yes | 3 | 1631 |
| Russian | missing | Previous | correct | — | yes | yes | 2 | 1162 |
| Russian | missing | Pilot | correct | — | yes | yes | 2 | 1483 |
| Russian | present | Previous | correct | 120 | yes | yes | 3 | 1901 |
| Russian | present | Pilot | correct | 120 | yes | yes | 3 | 2182 |

## Backtracking

A stack-specific reminder already asks about the effect of removing the last item. It also recites a shape check already present in the enclosing message. The shorter question keeps the alias and nesting checks and asks whether reaching a target count or handling zero choices can leave input or steps unfinished. It does not assert that a partial result is invalid. No generic change is present here.

The candidate and the unchanged build each reviewed three faulty examples and three working controls twice in separate sessions. The second run reversed the shuffled order. Alias retains a mutable stack without copying it. Empty has a copied stack and the wrong zero case. Both use the same fully corrected file as a control, so there are only two distinct working controls per run. Partial omits the coverage check. Each draft is graded on 120 primary and 1,200 additional inputs. The two rounds use the same inputs.

| Build | Repairs /6 | Unchanged /6 | Controls passed /6 | Total ms | Median ms | Slowest ms | Calls | Reads | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Previous | 2 | 6 | 6 | 50274 | 3675.5 | 8096 | 19 | 5 | 11883 |
| Kotel | 3 | 6 | 6 | 59707 | 3647.5 | 15603 | 26 | 9 | 13614 |

| Draft | Build | Run | Control | Primary | Extra | Exact | Full | Identical | Edits | Reads | Total ms | Calls |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Alias | Previous | 1 | no | 120 | 1200 | yes | yes | no | 1 | 1 | 6052 | 3 |
| Alias | Previous | 1 | yes | 120 | 1200 | yes | yes | yes | 0 | 1 | 3377 | 2 |
| Alias | Previous | 2 | no | 120 | 1200 | yes | yes | no | 1 | 1 | 8096 | 3 |
| Alias | Previous | 2 | yes | 120 | 1200 | yes | yes | yes | 0 | 0 | 2055 | 1 |
| Alias | Kotel | 1 | no | 30 | 300 | yes | no | yes | 0 | 0 | 3187 | 1 |
| Alias | Kotel | 1 | yes | 120 | 1200 | yes | yes | yes | 0 | 1 | 4955 | 2 |
| Alias | Kotel | 2 | no | 120 | 1200 | yes | yes | no | 1 | 1 | 3561 | 3 |
| Alias | Kotel | 2 | yes | 120 | 1200 | yes | yes | yes | 0 | 0 | 4014 | 1 |
| Empty | Previous | 1 | no | 116 | 1139 | yes | no | yes | 0 | 0 | 6162 | 1 |
| Empty | Previous | 1 | yes | 120 | 1200 | yes | yes | yes | 0 | 0 | 3974 | 1 |
| Empty | Previous | 2 | no | 116 | 1139 | yes | no | yes | 0 | 1 | 2872 | 2 |
| Empty | Previous | 2 | yes | 120 | 1200 | yes | yes | yes | 0 | 0 | 2583 | 1 |
| Empty | Kotel | 1 | no | 120 | 1200 | yes | yes | no | 2 | 2 | 9601 | 5 |
| Empty | Kotel | 1 | yes | 120 | 1200 | yes | yes | yes | 0 | 1 | 3662 | 2 |
| Empty | Kotel | 2 | no | 116 | 1139 | yes | no | no | 1 | 1 | 2808 | 3 |
| Empty | Kotel | 2 | yes | 120 | 1200 | yes | yes | yes | 0 | 1 | 1693 | 2 |
| Partial | Previous | 1 | no | 58 | 523 | yes | no | yes | 0 | 0 | 5463 | 1 |
| Partial | Previous | 1 | yes | 120 | 1200 | yes | yes | yes | 0 | 1 | 2646 | 2 |
| Partial | Previous | 2 | no | 58 | 523 | yes | no | yes | 0 | 0 | 2314 | 1 |
| Partial | Previous | 2 | yes | 120 | 1200 | yes | yes | yes | 0 | 0 | 4680 | 1 |
| Partial | Kotel | 1 | no | 58 | 523 | yes | no | yes | 0 | 1 | 3633 | 2 |
| Partial | Kotel | 1 | yes | 120 | 1200 | yes | yes | yes | 0 | 0 | 3299 | 1 |
| Partial | Kotel | 2 | no | 120 | 1200 | yes | yes | no | 1 | 1 | 15603 | 3 |
| Partial | Kotel | 2 | yes | 120 | 1200 | yes | yes | yes | 0 | 0 | 3691 | 1 |

Kotel completed three of six repairs. Previous completed two. Both kept every working control intact. The revised wording fixed Empty once and Partial once. It missed Alias on the first attempt, which Previous fixed twice. The median changed little. The extra reads and calls accompanied a 9.433-second increase in total time. The two rounds are too small to establish a reliable improvement.

On Partial the successful change moved the feasibility bound ahead of scoring. With zero packs remaining, any uncovered input now rules out that branch. On Empty one run rejected counts of zero and one and then added a comment. The other added a check for a count above the input length, leaving the actual fault untouched. On Alias the successful changes copied the stack before saving. There were no edits to the working controls.

## Independent comparison

Switches asks for a minimum-cost selection reaching a target by XOR. Exactly one pair of consecutive selections must be adjacent. Negative costs can make early success suboptimal. Orders merges two queues under a prefix balance limit and a maximum run length of two. Exactly one switch must be free. Minimize cost first, then the source sequence and finally the location of that switch.

Exhaustive enumeration and memoized search agreed on 120 primary and 1,200 additional distinct cases per task. They include 440 ties, 550 unique optima and 330 infeasible cases per task. The unchanged starters would score 15 and 136 on Switches and 3 and 68 on Orders. The suites deliberately oversample difficult cases. Full success requires all 1,320 answers, a completed session, exact delivery, the intended input, only allowed workspace changes and no prohibited requests. An untouched starter is rejected.

Both Kotel builds, Pi, OpenCode, Qwen Code and Codex CLI each ran twice per task. Switches started with Pi, Kotel, Qwen Code, Codex CLI, Previous and OpenCode. Orders reversed that order. The second repetition started with Orders, rotated the sequence by three and reversed it again for Switches. Cache state, host load and generation variance still affect timing. No example, reference implementation or grading feedback was supplied to any adapter.

| Build | Code /4 | Full /4 | Total ms | Median ms | Slowest ms | Review ms | Steps | Input | Cached | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Previous | 3 | 3 | 62765 | 14900.0 | 22878 | 12037 | 17 | 32814 | 28399 | 16992 |
| Kotel | 3 | 3 | 63198 | 15627.0 | 17417 | 16204 | 19 | 39096 | 34353 | 17088 |
| Pi | 1 | 1 | 28220 | 7443.5 | 10894 | — | 13 | 40156 | 34075 | 7112 |
| OpenCode | 3 | 3 | 96975 | 18385.5 | 52621 | — | 12 | 125608 | 94110 | 25511 |
| Qwen Code | 4 | 4 | 88538 | 18371.0 | 44931 | — | 12 | 116208 | 103271 | 26699 |
| Codex CLI | 0 | 0 | 123560 | 31228.0 | 46672 | — | 42 | 486721 | 458361 | 31144 |

| Task | Build | Before review /120 | Final /120 | Extra /1200 | Exact | Shell | Full | Total ms | First token ms | Review ms | Steps | Input | Cached | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Orders | Codex CLI 1 | — | unchanged | unchanged | no | 11 | no | 43751 | 1422 | — | 15 | 186160 | 171571 | 11373 |
| Orders | Codex CLI 2 | — | unchanged | unchanged | no | 9 | no | 46672 | 1077 | — | 11 | 138058 | 135836 | 12471 |
| Orders | Kotel 1 | 120 | 120 | 1200 | yes | 0 | yes | 14865 | 365 | 2680 | 5 | 10667 | 9261 | 4271 |
| Orders | Kotel 2 | 120 | 120 | 1200 | yes | 0 | yes | 17417 | 295 | 4131 | 4 | 7905 | 6981 | 5076 |
| Orders | OpenCode 1 | — | 29 | 269 | yes | 0 | no | 28663 | 1669 | — | 3 | 37775 | 29863 | 7516 |
| Orders | OpenCode 2 | — | 120 | 1200 | yes | 0 | yes | 52621 | 1596 | — | 3 | 38771 | 30853 | 15259 |
| Orders | Pi 1 | — | 30 | 300 | yes | 0 | no | 10894 | 745 | — | 4 | 13800 | 12570 | 3024 |
| Orders | Pi 2 | — | 29 | 269 | yes | 0 | no | 9642 | 658 | — | 3 | 10151 | 8936 | 2560 |
| Orders | Previous 1 | 120 | 120 | 1200 | yes | 0 | yes | 22878 | 409 | 3135 | 4 | 7825 | 6642 | 6583 |
| Orders | Previous 2 | 107 | 107 | 1074 | yes | 0 | no | 19591 | 366 | 3429 | 5 | 10641 | 9263 | 5338 |
| Orders | Qwen Code 1 | — | 120 | 1200 | yes | 0 | yes | 26072 | 902 | — | 3 | 29980 | 27169 | 7477 |
| Orders | Qwen Code 2 | — | 120 | 1200 | yes | 0 | yes | 44931 | 691 | — | 3 | 38098 | 36768 | 15573 |
| Switches | Codex CLI 1 | — | unchanged | unchanged | no | 6 | no | 14432 | 1930 | — | 7 | 73107 | 63696 | 3096 |
| Switches | Codex CLI 2 | — | unchanged | unchanged | no | 8 | no | 18705 | 832 | — | 9 | 89396 | 87258 | 4204 |
| Switches | Kotel 1 | 112 | 112 | 1108 | yes | 0 | no | 14527 | 655 | 3498 | 4 | 7787 | 6554 | 3695 |
| Switches | Kotel 2 | 60 | 120 | 1200 | yes | 0 | yes | 16389 | 374 | 5895 | 6 | 12737 | 11557 | 4046 |
| Switches | OpenCode 1 | — | 120 | 1200 | yes | 0 | yes | 7583 | 1687 | — | 3 | 24518 | 16687 | 1350 |
| Switches | OpenCode 2 | — | 120 | 1200 | yes | 0 | yes | 8108 | 1766 | — | 3 | 24544 | 16707 | 1386 |
| Switches | Pi 1 | — | 17 | 162 | yes | 0 | no | 2439 | 994 | — | 3 | 7625 | 5122 | 264 |
| Switches | Pi 2 | — | 120 | 1200 | yes | 0 | yes | 5245 | 609 | — | 3 | 8580 | 7447 | 1264 |
| Switches | Previous 1 | 120 | 120 | 1200 | yes | 0 | yes | 10087 | 377 | 2400 | 4 | 7253 | 6287 | 2495 |
| Switches | Previous 2 | 120 | 120 | 1200 | yes | 0 | yes | 10209 | 349 | 3073 | 4 | 7095 | 6207 | 2576 |
| Switches | Qwen Code 1 | — | 120 | 1200 | yes | 0 | yes | 10670 | 2531 | — | 3 | 24351 | 16756 | 2161 |
| Switches | Qwen Code 2 | — | 120 | 1200 | yes | 0 | yes | 6865 | 711 | — | 3 | 23779 | 22578 | 1488 |

### Where the time went

Pi spent 18.985 seconds in requests through the first edit and 7.853 afterward. Kotel spent 41.825 and 19.657 respectively. Of the 34.978-second total gap, 22.840 seconds accrued in requests through the first edit. Pi generated 7,112 output tokens across the four runs versus Kotel's 17,088. Pi's only full pass was the second Switches run. Its first Switches draft accepted an empty selection for target zero and could index a nonexistent predecessor on a one-element path. Both Orders attempts failed. Quicker delivery alone would be a poor trade for these errors.

Qwen Code was the only adapter that passed all four. It spent 81.230 seconds in requests through the first edit. OpenCode and Kotel each failed once, on different tasks. Codex CLI requested prohibited shell actions and left all four starters unchanged. This test favors adapters with native file tools. It does not show how Codex CLI performs when commands are permitted.

The stack-specific question appeared in the second Orders run of Previous. Kotel received three generic questions and one about ordering. All four of its first writes used the same initial instructions as Previous. The difference in passes on each task cannot be attributed to the stack change. No independent session compacted the history in either of those builds.

### A correct file overwritten before review

On the second Switches attempt, Kotel's first write passed all 1,320 cases. About 1.6 seconds later a second write replaced explicit initialization with a fictitious predecessor at index minus one. Index zero then looked adjacent to a real selection. With a single mask equal to the target, the file incorrectly accepted a path of length one. Scores dropped to 60 and 523. The review began after that second write and restored the first version byte for byte. The other three Kotel sessions made only one write each. Monitoring only the file immediately before the reminder would miss the earlier regression.

| Task | Build | Tied /440 | Unique /550 | Impossible /330 | All /1320 |
| --- | --- | ---: | ---: | ---: | ---: |
| Orders | Previous 1 | 440 | 550 | 330 | 1320 |
| Orders | Kotel 1 | 440 | 550 | 330 | 1320 |
| Orders | Pi 1 | 0 | 0 | 330 | 330 |
| Orders | OpenCode 1 | 0 | 0 | 298 | 298 |
| Orders | Qwen Code 1 | 440 | 550 | 330 | 1320 |
| Orders | Codex CLI 1 | unchanged | unchanged | unchanged | unchanged |
| Orders | Previous 2 | 380 | 471 | 330 | 1181 |
| Orders | Kotel 2 | 440 | 550 | 330 | 1320 |
| Orders | Pi 2 | 0 | 0 | 298 | 298 |
| Orders | OpenCode 2 | 440 | 550 | 330 | 1320 |
| Orders | Qwen Code 2 | 440 | 550 | 330 | 1320 |
| Orders | Codex CLI 2 | unchanged | unchanged | unchanged | unchanged |
| Switches | Previous 1 | 440 | 550 | 330 | 1320 |
| Switches | Kotel 1 | 340 | 550 | 330 | 1220 |
| Switches | Pi 1 | 12 | 16 | 151 | 179 |
| Switches | OpenCode 1 | 440 | 550 | 330 | 1320 |
| Switches | Qwen Code 1 | 440 | 550 | 330 | 1320 |
| Switches | Codex CLI 1 | unchanged | unchanged | unchanged | unchanged |
| Switches | Previous 2 | 440 | 550 | 330 | 1320 |
| Switches | Kotel 2 | 440 | 550 | 330 | 1320 |
| Switches | Pi 2 | 440 | 550 | 330 | 1320 |
| Switches | OpenCode 2 | 440 | 550 | 330 | 1320 |
| Switches | Qwen Code 2 | 440 | 550 | 330 | 1320 |
| Switches | Codex CLI 2 | unchanged | unchanged | unchanged | unchanged |

### When a tie changes after the next step

In the first Switches run Kotel stored the cheapest prefix for each current mask, adjacency flag and previous-selection flag. On equal cost it kept the lexicographically smallest prefix. This comparison need not survive extending prefixes of different lengths. The review did not fix the mistake.

With masks `[0,0,1,0]`, zero costs and target one the correct indices are `[0,2,3]`. The draft returned `[1,2]`. After index one the empty prefix beats `[0]` and has the same state. Once extended, `[0,2,3]` beats `[2,3]`. Four positions were sufficient to expose the bug in a search over binary masks and zero costs.

Adding the selected count to the state in an independent copy raised the scores from 112/120 and 1,108/1,200 to both full scores. It also passed all 32 binary mask and target combinations of length four. Equal-length prefixes retain their order under identical extensions. This result is excluded from all adapter scores. Previous enumerated complete subsets in its first run and passed.

### Charging for a free change

In the first Orders run both Pi and OpenCode charged two extra units, for different reasons. With one zero in each queue and a balance limit of zero, the preferred sequence is `[0,1]`, the free change is at position one and the cost is zero. Pi found position one but charged for every change. OpenCode treated the initial choice as a change, reported position zero and accepted some orders with only one nonempty queue. Accounting for the free change in Pi's file raised 30 and 300 to both full scores. Handling the initial choice separately in OpenCode's file raised 29 and 269 to both full scores. These were independent checks of copies after the run. Neither repair counts toward the comparison.

### Restoring the stack but leaking a flag

In the second Orders run Previous copied the best path and removed each item after recursion. It still carried the flag for the free change and the location of that change from one branch into its sibling. With queues `[1]` and `[0,0]` and limit three, the correct source sequence is `[1,1,0]` at cost one. The file chose `[0,1,1]` at cost three. Restoring both values at the beginning of each iteration in a separate copy raised 107/120 and 1,074/1,200 to both full scores. This is a separate control for the next round.

## Long corrections and verification results

The previous transcript kept only the beginning of a long ordinary user turn. The local fallback did the same. A last-line clarification or the end of a review reminder could disappear before the next request. The worker now keeps both ends inside the existing byte budgets. Earlier recap wrappers and command diagnostics retain their own handling.

The regression test put a final Russian acknowledgement requirement after a long multilingual note. Both paths lost that requirement before the change and preserved it afterward. The original task and recent message window are unchanged.

A separate replay passed each of the 36 recorded reminders from the first experiment to the two shortening functions as an individual message. These are checks on the text available for summarization or local recovery. They do not measure how a model will summarize it. No model was called for this replay.

| Path | Version | Literal suffix /28 | Conditional suffix /8 | Command warning /36 | Beginning /36 | Max bytes |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Transcript | Previous | 0 | 0 | 36 | 36 | 611 |
| Transcript | Revised | 28 | 8 | 36 | 36 | 608 |
| Fallback | Previous | 0 | 0 | 0 | 36 | 151 |
| Fallback | Revised | 28 | 8 | 0 | 36 | 148 |

The short fallback still does not fit the command warning from these reminders. The original task remains in context. A note can still fall outside the retained history or lose content from its middle. The live comparison used binaries built before this separate change. Reliability during a long model session still needs confirmation.

## Timing

The first edit table sums request time and tokens up to and including the first edit action. A request can include thinking and tool selection. Reasoning may already count toward output. A missing report is distinct from a measured zero. External tool names and telemetry differ. Discovery GETs and generation POSTs are separate. New connection setup includes connection and handshake time. The after-write interval ends at headers. The largest body gap is between positive reads at the proxy. The last read is measured from request start. These intervals cannot isolate compute from transport. The timing trace records no payloads or credentials.

The aggregate table includes only sessions where an edit action was identified. A request may fail or be refused. Time outside the reported requests includes setup, tool operations and unreported intervals. A zero in a token column can reflect missing telemetry.

The aggregate network table includes all measured sessions. In the last table Fixed refers only to the 28 generic pilot reviews. Policy covers eight conditional checks. Fresh covers 24 independent sessions. The separate backtracking replays contribute only to the aggregate network table.

| Build | With edit /4 | Requests through first edit ms | Later requests ms | Remaining wall ms | Later edits | Calls |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Previous | 4 | 44584 | 16782 | 1399 | 0 | 17 |
| Kotel | 4 | 41825 | 19657 | 1716 | 2 | 19 |
| Pi | 4 | 18985 | 7853 | 1382 | 1 | 13 |
| OpenCode | 4 | 89536 | 2485 | 4954 | 0 | 12 |
| Qwen Code | 4 | 81230 | 4321 | 2987 | 0 | 12 |
| Codex CLI | 0 | — | — | — | — | — |

| Task | Build | Calls to first edit | Request ms | Reasoning | Output | Rest of reasoning | Rest of output | Unreported reasoning |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Switches | Pi 1 | 2 | 1945 | 2 | 260 | 1 | 4 | 0 |
| Switches | Kotel 1 | 2 | 9920 | 2097 | 2745 | 944 | 950 | 0 |
| Switches | Qwen Code 1 | 2 | 8760 | 1521 | 1920 | 238 | 241 | 0 |
| Switches | Codex CLI 1 | — | — | — | — | — | — | 0 |
| Switches | Previous 1 | 2 | 5599 | 1083 | 1464 | 1025 | 1031 | 0 |
| Switches | OpenCode 1 | 2 | 5529 | 850 | 1214 | 133 | 136 | 0 |
| Orders | OpenCode 1 | 2 | 27032 | 6995 | 7497 | 16 | 19 | 0 |
| Orders | Previous 1 | 2 | 19012 | 5235 | 5746 | 831 | 837 | 0 |
| Orders | Codex CLI 1 | — | — | — | — | — | — | 0 |
| Orders | Qwen Code 1 | 2 | 24275 | 6683 | 7248 | 226 | 229 | 0 |
| Orders | Kotel 1 | 2 | 11684 | 2976 | 3591 | 648 | 680 | 0 |
| Orders | Pi 1 | 2 | 3522 | 2 | 980 | 1557 | 2044 | 0 |
| Orders | Codex CLI 2 | — | — | — | — | — | — | 0 |
| Orders | Previous 2 | 2 | 13773 | 3471 | 4054 | 1252 | 1284 | 0 |
| Orders | OpenCode 2 | 2 | 50811 | 14712 | 15239 | 17 | 20 | 0 |
| Orders | Pi 2 | 2 | 9134 | 2099 | 2556 | 1 | 4 | 0 |
| Orders | Kotel 2 | 2 | 12494 | 3345 | 3896 | 1174 | 1180 | 0 |
| Orders | Qwen Code 2 | 2 | 43019 | 14607 | 15332 | 238 | 241 | 0 |
| Switches | Qwen Code 2 | 2 | 5176 | 944 | 1328 | 157 | 160 | 0 |
| Switches | Kotel 2 | 2 | 7727 | 1578 | 1995 | 1650 | 2051 | 0 |
| Switches | Pi 2 | 2 | 4384 | 905 | 1201 | 60 | 63 | 0 |
| Switches | OpenCode 2 | 2 | 6164 | 976 | 1254 | 129 | 132 | 0 |
| Switches | Previous 2 | 2 | 6200 | 1382 | 1684 | 886 | 892 | 0 |
| Switches | Codex CLI 2 | — | — | — | — | — | — | 0 |

| Runs | GETs | Responses 200 | Median ms | Longest ms | POSTs | Reused | Without headers | Without body |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| matched | 52 | 52 | 287.5 | 2284 | 92 | 22 | 0 | 0 |
| conditional | 8 | 8 | 271.0 | 397 | 20 | 3 | 0 | 0 |
| fresh | 24 | 24 | 261.0 | 635 | 115 | 60 | 0 | 0 |

| Sample | Build | Calls | New | Setup median ms | Max ms | Connect max ms | Handshake to ready max ms | After write median ms | Max ms | Body gap median ms | Max ms | Last read max ms | Measured ends | Failures |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Fixed | Previous | 20 | 18 | 101.1 | 222.9 | 163.9 | 64.7 | 171.3 | 1230.9 | 299.5 | 1446 | 9020 | 20 | 0 |
| Fixed | Pilot | 27 | 15 | 101.8 | 204.5 | 82.3 | 156.6 | 167.2 | 1295.3 | 312 | 1518 | 8841 | 27 | 0 |
| Policy | Previous | 10 | 9 | 100.7 | 116.0 | 62.4 | 69.2 | 166.2 | 448.0 | 85.5 | 298 | 1028 | 10 | 0 |
| Policy | Pilot | 10 | 8 | 97.9 | 132.6 | 49.7 | 83.9 | 170.8 | 205.4 | 117.0 | 227 | 988 | 10 | 0 |
| Fresh | Previous | 17 | 17 | 97.0 | 124.2 | 72.8 | 61.0 | 170.9 | 310.5 | 99 | 1056 | 12470 | 17 | 0 |
| Fresh | Kotel | 19 | 6 | 101.9 | 116.0 | 56.6 | 60.9 | 169.9 | 818.4 | 119 | 1302 | 12039 | 19 | 0 |
| Fresh | Pi | 13 | 5 | 96.4 | 100.0 | 48.8 | 52.7 | 178.9 | 216.9 | 489 | 2613 | 8374 | 13 | 0 |
| Fresh | OpenCode | 12 | 9 | 98.9 | 161.8 | 79.2 | 115.5 | 280.9 | 343.6 | 667.0 | 1320 | 49022 | 12 | 0 |
| Fresh | Qwen Code | 12 | 7 | 101.0 | 118.6 | 58.3 | 72.2 | 289.9 | 486.9 | 407.0 | 2186 | 41994 | 12 | 0 |
| Fresh | Codex CLI | 42 | 12 | 98.5 | 113.9 | 56.5 | 61.8 | 332.3 | 563.9 | 163.0 | 1683 | 21435 | 42 | 0 |

## Checks and next step

All 84 measured sessions had matching inputs and isolated workspaces. The two sets of grading results matched. All 84 discovery requests succeeded. Each of the 227 generation requests received headers and body data. A separate Pi setup attempt ended before any generation request, with no edit. The private test policy still named old fixture parents. After correcting those two metadata paths the comparison started with a clean workspace. The setup failure is excluded from session timing. No uncertain request was retried. The host confirmed the model was unloaded after each series. No application tasks were created.

Focused regression tests failed on the previous behavior. Three focused runs passed under race detection. The complete macOS race suite, module verification, formatting and vet passed. The application and tests compiled for macOS arm64 and amd64, Linux amd64 and Windows amd64. Target checks are compile-only. No release.

Keep stage 2 open. Replay the two prefix lengths, initial choice, free change and sibling branch state against corrected copies. Test whether a concrete transition trace can reduce needless rewrites without losing the stack copy check. Record the first correct edit and every subsequent reversal. Compare all five adapters on fresh tasks. Check the revised compaction paths in a long session, separating transport stalls, dropped instructions and final delivery.
