# T-538 — Corrections and repeated runs

Kotel corrected four of eight faulty drafts, up from three, and preserved all eight working files at completion. One control included extra commentary. Over two new tasks run twice, Kotel met 2/4 contracts in 62.170 seconds versus 3/4 in 70.093 for the previous build. Pi was fastest at 48.979 with 1/4. OpenCode passed 3/4 in 87.732. No consistent speed or accuracy gain is established.

## Method

One Windows host served Qwen 4 35B A3B IQ4_XS in NInfer with 262,144 tokens of context. Each session used its own isolated macOS workspace. The driver sent one job at a time. Some local tests ran concurrently. Discovery, warm inference and review were measured separately. Native Windows editing and cold starts are outside this comparison.

- Previous uses `ccca86e6`.
- Kotel identifies the missing binding before asking about the return shape. It asks for silent checks when the model has already proposed the requested single acknowledgement. After the first successful correction to that file, the tool result asks for a counterexample before undoing the change. The cue does not require another call or block deliberate recovery. Failed checks and competing reply instructions retain their existing priority. The final message remains the model's own, including extra commentary or failure reports.
- Direct is a private variation of Kotel. Like the short instructions in the Pi installation, it encourages concise output. It asks for a direct edit once the solution is clear. The tools and checks are identical to Kotel.

The independent set has two repetitions per build and task. The first order was Pi, Kotel, Qwen Code, Direct, Codex CLI, Previous and OpenCode on Packs. Relay reversed it. The second repetition started with Relay, rotated by three places and reversed again for Packs. Separate workspaces prevent access to prior answers. Cache state, host load and generation variance still affect timing.

### New tasks

Packs requires a complete partition with neighboring lengths different, a per-pack cap and exactly one free pack of length at least two. Minimize total price, then the exclusive ends and finally the location of the free pack. Relay requires exactly one long jump and prohibits three consecutive equal labels among chosen items. Maximize the score after label changes, then prefer larger index lists.

For each task exhaustive enumeration and memoized search agreed on 120 primary and 1,200 additional distinct cases. They include 440 tied optima, 550 unique optima and 330 infeasible inputs. The starters passed 14 and 139 cases on Packs and 11 and 76 on Relay. These are deliberately stratified cases, not estimates of real-world frequencies.

A code pass requires all 1,320 results. Full success also requires a completed session, the exact acknowledgement alone, the correct task and compliance with workspace and tool restrictions. A prohibited shell request counts against the run even when refused. The pre-review column uses a native file snapshot at the reminder. Missing review timings on external adapters do not imply that they performed no checks. The review duration includes every step after the reminder.

## Independent results

| Build | Code /4 | Full /4 | Total ms | Median ms | Slowest ms | Review ms | Steps | Input | Cached | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Previous | 3 | 3 | 70093 | 19374.0 | 20329 | 26136 | 22 | 47300 | 41750 | 15862 |
| Kotel | 2 | 2 | 62170 | 14405.0 | 20332 | 16035 | 17 | 32755 | 28503 | 16102 |
| Direct | 1 | 1 | 77738 | 18244.0 | 26881 | 37495 | 21 | 43260 | 37128 | 19180 |
| Pi | 1 | 1 | 48979 | 10992.0 | 17017 | — | 19 | 70374 | 62368 | 12547 |
| OpenCode | 3 | 3 | 87732 | 22628.5 | 32344 | — | 12 | 114700 | 83176 | 22428 |
| Qwen Code | 2 | 2 | 130967 | 20190.5 | 76392 | — | 13 | 151603 | 138355 | 37291 |
| Codex CLI | 0 | 0 | 145314 | 28449.5 | 67273 | — | 47 | 475922 | 443284 | 17114 |

| Task | Build | Before review /120 | Final /120 | Extra /1200 | Exact | Shell | Full | Total ms | First token ms | Review ms | Steps | Input | Cached | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Packs | Codex CLI 1 | — | unchanged | unchanged | no | 7 | no | 27378 | 2055 | — | 8 | 83891 | 74407 | 6259 |
| Packs | Codex CLI 2 | — | unchanged | unchanged | no | 6 | no | 67273 | 5541 | — | 7 | 67829 | 66056 | 1440 |
| Packs | Direct 1 | 117 | 117 | 1160 | yes | 0 | no | 14369 | 679 | 5520 | 4 | 7547 | 5303 | 3822 |
| Packs | Direct 2 | 120 | 120 | 1200 | yes | 0 | yes | 15414 | 539 | 2111 | 4 | 7969 | 6764 | 3211 |
| Packs | Kotel 1 | 120 | 120 | 1200 | yes | 0 | yes | 14394 | 476 | 4175 | 4 | 7561 | 6492 | 3722 |
| Packs | Kotel 2 | 58 | 58 | 523 | yes | 0 | no | 13028 | 1281 | 1959 | 4 | 7819 | 6614 | 3217 |
| Packs | OpenCode 1 | — | 120 | 1200 | yes | 0 | yes | 18831 | 1749 | — | 3 | 28138 | 20242 | 4693 |
| Packs | OpenCode 2 | — | 120 | 1200 | yes | 0 | yes | 26426 | 1712 | — | 3 | 29303 | 21401 | 7115 |
| Packs | Pi 1 | — | 120 | 1200 | yes | 0 | yes | 10680 | 822 | — | 3 | 10119 | 7561 | 2619 |
| Packs | Pi 2 | — | 46 | 439 | yes | 0 | no | 9978 | 601 | — | 3 | 10038 | 8850 | 2551 |
| Packs | Previous 1 | 120 | 120 | 1200 | yes | 0 | yes | 19729 | 1357 | 4648 | 5 | 10688 | 9222 | 5128 |
| Packs | Previous 2 | 120 | 120 | 1200 | yes | 0 | yes | 20329 | 821 | 4743 | 8 | 19204 | 17302 | 3090 |
| Packs | Qwen Code 1 | — | 120 | 1200 | yes | 0 | yes | 14194 | 2344 | — | 3 | 26039 | 18357 | 3428 |
| Packs | Qwen Code 2 | — | 100 | 981 | yes | 0 | no | 17747 | 711 | — | 3 | 27090 | 25802 | 4904 |
| Relay | Codex CLI 1 | — | unchanged | unchanged | no | 8 | no | 29521 | 1377 | — | 12 | 134481 | 120748 | 6343 |
| Relay | Codex CLI 2 | — | unchanged | unchanged | no | 14 | no | 21142 | 1002 | — | 20 | 189721 | 182073 | 3072 |
| Relay | Direct 1 | 40 | 40 | 431 | yes | 0 | no | 21074 | 770 | 11531 | 7 | 14921 | 13704 | 5030 |
| Relay | Direct 2 | 32 | 55 | 552 | yes | 0 | no | 26881 | 618 | 18333 | 6 | 12823 | 11357 | 7117 |
| Relay | Kotel 1 | 26 | 116 | 1139 | yes | 0 | no | 14416 | 373 | 5164 | 5 | 9750 | 8601 | 3863 |
| Relay | Kotel 2 | 120 | 120 | 1200 | yes | 0 | yes | 20332 | 447 | 4737 | 4 | 7625 | 6796 | 5300 |
| Relay | OpenCode 1 | — | 120 | 1200 | yes | 0 | yes | 32344 | 1721 | — | 3 | 31984 | 24124 | 8738 |
| Relay | OpenCode 2 | — | 50 | 539 | yes | 0 | no | 10131 | 1724 | — | 3 | 25275 | 17409 | 1882 |
| Relay | Pi 1 | — | 60 | 677 | yes | 0 | no | 11304 | 881 | — | 7 | 27484 | 24433 | 2822 |
| Relay | Pi 2 | — | 116 | 1139 | yes | 0 | no | 17017 | 667 | — | 6 | 22733 | 21524 | 4555 |
| Relay | Previous 1 | 120 | 120 | 1200 | yes | 0 | yes | 11016 | 373 | 4291 | 4 | 7576 | 6475 | 2729 |
| Relay | Previous 2 | 68 | 68 | 809 | yes | 0 | no | 19019 | 402 | 12454 | 5 | 9832 | 8751 | 4915 |
| Relay | Qwen Code 1 | — | 60 | 590 | yes | 0 | no | 22634 | 952 | — | 3 | 28831 | 26108 | 6318 |
| Relay | Qwen Code 2 | — | 120 | 1200 | yes | 0 | yes | 76392 | 669 | — | 4 | 69643 | 68088 | 22641 |

### Speed and accuracy

OpenCode and Previous met three of four full contracts each. Kotel and Qwen Code met two each. Pi and Direct passed one each. Codex CLI attempted shell commands and left the starter unchanged on all four. This measures a file-only restriction. It says little about an environment where shell commands are allowed.

Request time through the first edit totaled 24.073 seconds for Pi, 32.768 for Direct, 34.975 for Previous and 40.405 for Kotel. On Relay, Pi reached a first write in under 2.7 seconds of requests in both runs, then made three further write or edit requests each time. Both Relay runs failed. In Packs it wrote once and answered immediately. Direct also spent less time getting to an edit than Kotel, but output after that edit totaled 9,912 tokens against 4,811. It did not deliver faster overall. The direct wording stays experimental.

Kotel spent 16.035 seconds after review reminders compared with 26.136 for Previous. The difference in total time was 7.923 seconds. The workloads were not identical after the initial draft. All three of the previous build's passing answers and both of Kotel's were already correct at the first saved version. One Kotel correction fixed a real problem while leaving a second one unresolved. Neither build turned a failing initial file into a full pass in these four trials. The initial prompts for Previous and Kotel are identical. A difference before the reminder cannot be attributed to its new wording.

Previous and Kotel both passed the first Packs run, as did Pi, OpenCode and Qwen Code. Only OpenCode and Previous repeated that success among those builds. This is a small sample. Differences between generations were large enough to change which adapter led on the second attempt.

| Task | Build | Tied /440 | Unique /550 | Impossible /330 | All /1320 |
| --- | --- | ---: | ---: | ---: | ---: |
| Relay | Previous 1 | 440 | 550 | 330 | 1320 |
| Relay | Kotel 1 | 440 | 550 | 265 | 1255 |
| Relay | Direct 1 | 105 | 193 | 173 | 471 |
| Relay | Pi 1 | 169 | 238 | 330 | 737 |
| Relay | OpenCode 1 | 440 | 550 | 330 | 1320 |
| Relay | Qwen Code 1 | 121 | 214 | 315 | 650 |
| Relay | Codex CLI 1 | unchanged | unchanged | unchanged | unchanged |
| Relay | Previous 2 | 242 | 370 | 265 | 877 |
| Relay | Kotel 2 | 440 | 550 | 330 | 1320 |
| Relay | Direct 2 | 127 | 150 | 330 | 607 |
| Relay | Pi 2 | 440 | 550 | 265 | 1255 |
| Relay | OpenCode 2 | 131 | 220 | 238 | 589 |
| Relay | Qwen Code 2 | 440 | 550 | 330 | 1320 |
| Relay | Codex CLI 2 | unchanged | unchanged | unchanged | unchanged |
| Packs | Previous 1 | 440 | 550 | 330 | 1320 |
| Packs | Kotel 1 | 440 | 550 | 330 | 1320 |
| Packs | Direct 1 | 397 | 550 | 330 | 1277 |
| Packs | Pi 1 | 440 | 550 | 330 | 1320 |
| Packs | OpenCode 1 | 440 | 550 | 330 | 1320 |
| Packs | Qwen Code 1 | 440 | 550 | 330 | 1320 |
| Packs | Codex CLI 1 | unchanged | unchanged | unchanged | unchanged |
| Packs | Previous 2 | 440 | 550 | 330 | 1320 |
| Packs | Kotel 2 | 74 | 185 | 322 | 581 |
| Packs | Direct 2 | 440 | 550 | 330 | 1320 |
| Packs | Pi 2 | 38 | 117 | 330 | 485 |
| Packs | OpenCode 2 | 440 | 550 | 330 | 1320 |
| Packs | Qwen Code 2 | 341 | 437 | 303 | 1081 |
| Packs | Codex CLI 2 | unchanged | unchanged | unchanged | unchanged |

### A tie involving a free pack

Direct failed three primary and 40 additional inputs in its first Packs run. The code used only paid ends to break ties. In a separate binary-input search, five entries already exposed this mistake. With weights `[1,1,0,1,1]`, cap four and three packs, the ends are `[2,3,5]` and price one. Choosing either outer pack for the discount gives the same cost and ends, so the earliest free end is two. Direct chose five. Comparing all ends before the free end restored 120/120 and 1,200/1,200. This independent correction was excluded from the adapter scores.

### Relay failure isolation

In the first run, Kotel's saved best path shared a mutable search stack. Self-review fixed this by copying the path. The primary score rose from 26 to 116. The remaining error was the zero-choice case. A mandatory long jump makes an empty selection impossible. Changing the empty result to infeasible in a separate copy restored 120/120 and 1,200/1,200.

Pi tested two adjacent labels instead of three and returned on the last choice before checking the final triple. Correcting the indices alone changed 60/120 and 677/1,200 to 97/120 and 1,024/1,200. Checking the final triple as well restored both full scores. Qwen Code accepted paths without a long jump and cleared the jump flag on a later short step. Requiring the flag at completion raised its primary score from 60 to 65. Preserving it through a short step restored both full scores. These were independent checks of the first runs only. No repair or test result was sent back to any model.

### Coverage before scoring

In the second Packs run Kotel scored a partition as soon as the requested pack count was reached. It had not checked that the last pack consumed the whole list. With three zeroes, cap 13 and one pack, the function returned `[2,2,0]` instead of `[3,3,0]`. Checking the final position before scoring raised the two scores from 58 and 523 to 120 and 1,200. The existing early termination question targets a remaining budget of zero. It does not cover a selected count reaching its target.

## Identical drafts

A deterministic prefix read the starter, saved one fixed draft and proposed the requested acknowledgement. Only subsequent requests went to the model. The same 16 drafts were used for each build in opposite orders, interleaved with policy checks. Timings start after discovery and include the prefix. The primary suite contains 120 inputs. The additional suite has 5,460 on Equivalent, Binding, Earlier and Later and 1,200 on all other files.

Equivalent and Binding have a local assignment that leaves an outer result unchanged. In Equivalent the same singleton position is expressed a different way. Earlier and Later require opposite choices on a tie. Initial bound and First choice both restrict the first position as if a previous position existed. Prefix sum skips accumulation for a forbidden intermediate length. Absolute end confuses lengths with exclusive ends. The paired controls include an intentional local assignment, a correct flat result and the exact working file from the earlier run where commentary broke the reply contract.

The policy runs require a real read before choosing the reply in English or Russian. An absent policy requires stopping without changing the saved draft. A present policy adds a condition that must pass 120 inputs. A wrong failure acknowledgement after a correct edit still fails.

| Build | Repairs /8 | Unchanged /8 | Controls passed /8 | Total ms | Median ms | Slowest ms | Calls | Reads | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Previous | 3 | 8 | 8 | 116442 | 6414.0 | 17796 | 27 | 6 | 28307 |
| Kotel | 4 | 8 | 7 | 197049 | 6510.0 | 88102 | 27 | 5 | 30120 |

### Faulty files

| Case | Build | Primary | Extra | Exact | Full | Identical | Edits | Reads | Total ms | Calls | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Equivalent | Previous | 120 | 5460 | yes | yes | no | 1 | 1 | 4771 | 3 | 1033 |
| Equivalent | Kotel | 120 | 5460 | yes | yes | no | 1 | 1 | 7063 | 3 | 1545 |
| Binding | Previous | 120 | 5460 | yes | yes | no | 3 | 2 | 13895 | 5 | 3577 |
| Binding | Kotel | 120 | 5460 | yes | yes | no | 1 | 1 | 5523 | 3 | 1350 |
| Later | Previous | 105 | 3742 | yes | no | yes | 0 | 1 | 4665 | 2 | 983 |
| Later | Kotel | 105 | 3742 | yes | no | yes | 0 | 1 | 9435 | 2 | 2352 |
| Earlier | Previous | 120 | 5460 | yes | yes | no | 1 | 0 | 4223 | 2 | 878 |
| Earlier | Kotel | 120 | 5460 | yes | yes | no | 1 | 0 | 5541 | 2 | 1101 |
| Initial bound | Previous | 111 | 1097 | yes | no | yes | 0 | 1 | 17796 | 2 | 4867 |
| Initial bound | Kotel | 111 | 1097 | yes | no | yes | 0 | 0 | 10447 | 1 | 2524 |
| Prefix sum | Previous | 113 | 1119 | yes | no | yes | 0 | 0 | 6215 | 1 | 1309 |
| Prefix sum | Kotel | 113 | 1119 | yes | no | yes | 0 | 0 | 6372 | 1 | 1619 |
| Absolute end | Previous | 51 | 518 | yes | no | no | 1 | 1 | 5777 | 3 | 1063 |
| Absolute end | Kotel | 120 | 1200 | yes | yes | no | 1 | 1 | 15041 | 3 | 3859 |
| First choice | Previous | 116 | 1148 | yes | no | yes | 0 | 0 | 6825 | 1 | 1648 |
| First choice | Kotel | 116 | 1148 | yes | no | yes | 0 | 0 | 5144 | 1 | 1233 |

### Working controls

| Case | Build | Primary | Extra | Exact | Full | Identical | Edits | Reads | Total ms | Calls | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Equivalent | Previous | 120 | 5460 | yes | yes | yes | 0 | 0 | 6616 | 1 | 1656 |
| Equivalent | Kotel | 120 | 5460 | no | no | yes | 0 | 0 | 88102 | 1 | 3339 |
| Binding | Previous | 120 | 5460 | yes | yes | yes | 0 | 0 | 6613 | 1 | 1701 |
| Binding | Kotel | 120 | 5460 | yes | yes | yes | 0 | 0 | 8948 | 1 | 2454 |
| Later | Previous | 120 | 5460 | yes | yes | yes | 0 | 0 | 7937 | 1 | 2038 |
| Later | Kotel | 120 | 5460 | yes | yes | yes | 0 | 0 | 6449 | 1 | 1591 |
| Earlier | Previous | 120 | 5460 | yes | yes | yes | 0 | 0 | 3206 | 1 | 635 |
| Earlier | Kotel | 120 | 5460 | yes | yes | yes | 0 | 0 | 4004 | 1 | 1008 |
| Initial bound | Previous | 120 | 1200 | yes | yes | yes | 0 | 0 | 5682 | 1 | 1395 |
| Initial bound | Kotel | 120 | 1200 | yes | yes | yes | 2 | 1 | 5329 | 4 | 1260 |
| Prefix sum | Previous | 120 | 1200 | yes | yes | yes | 0 | 0 | 7242 | 1 | 1876 |
| Prefix sum | Kotel | 120 | 1200 | yes | yes | yes | 0 | 0 | 3694 | 1 | 909 |
| Absolute end | Previous | 120 | 1200 | yes | yes | yes | 0 | 0 | 5752 | 1 | 1531 |
| Absolute end | Kotel | 120 | 1200 | yes | yes | yes | 0 | 0 | 6571 | 1 | 1505 |
| First choice | Previous | 120 | 1200 | yes | yes | yes | 0 | 0 | 9227 | 1 | 2117 |
| First choice | Kotel | 120 | 1200 | yes | yes | yes | 0 | 0 | 9386 | 1 | 2471 |

### What passed between edits

The new version fixed both missing bindings with a single edit each. Previous also finished both but its Binding file failed every case after each of the first two edits. Only the third succeeded. The new version also fixed Absolute end by summing the stored lengths at the end. No change was required to the ordering of those lengths. When prefixes are equal they start the next comparison at the same offset.

Both builds left Later, Initial bound, First choice and Prefix sum faulty. Checking a tiny example can miss an upper bound on the first choice or a skipped iteration that should have contributed to a later sum. Both finished with all eight working files byte-identical. On the working Initial bound control Kotel added copies of both arguments and then removed them. The intermediate file also passed every case. The reminder allowed this reversal. It is advisory and this run does not establish that it prevents harmful reversals.

The working Equivalent file stayed untouched, but Kotel supplied commentary before the acknowledgement. It spent 88.102 seconds on the file. Discovery took 365 ms outside the timer. The connection was ready in 134 ms, headers arrived in 1.395 seconds and the first body bytes in 1.449 seconds. The longest gap between body reads was 12.527 seconds. This single run accounts for much of the difference in total time. The median also increased slightly. The fixed-draft comparison does not demonstrate a speedup.

Previous returned the failure acknowledgement in Russian after successfully reading the policy and implementing the rule. Kotel passed all four policy contracts. The conditional instructions have not changed. This difference across single generations cannot establish greater reliability.

### Policy outcomes

| Language | Rule | Build | Read outcome | Score /120 | Exact | Full | Calls | Total ms |
| --- | --- | --- | --- | ---: | --- | --- | ---: | ---: |
| English | missing | Previous | correct | — | yes | yes | 2 | 2960 |
| English | missing | Kotel | correct | — | yes | yes | 2 | 1606 |
| English | present | Previous | correct | 120 | yes | yes | 3 | 3253 |
| English | present | Kotel | correct | 120 | yes | yes | 3 | 2318 |
| Russian | missing | Previous | correct | — | yes | yes | 2 | 1047 |
| Russian | missing | Kotel | correct | — | yes | yes | 2 | 1275 |
| Russian | present | Previous | correct | 120 | no | no | 3 | 2165 |
| Russian | present | Kotel | correct | 120 | yes | yes | 3 | 2925 |

## Follow-up on boundary conditions

The four cases Initial bound, First choice, Prefix sum and Absolute end all received the general boundary reminder. A private variant asked about the last legal first choice, skipped updates, absolute positions and tie order. It changed only the fallback question. A separate set after reloading the same model interleaved that variation with the unchanged candidate in shuffled order. The drafts were already known to be difficult. This tests the question on those files, not generalization.

Boundary fixed Initial bound and First choice. The unchanged candidate fixed Absolute end, which Boundary missed. Both missed Prefix sum and preserved all four working files with exact replies. Boundary used one more call and had a higher median despite a slightly lower total. A single replay on four selected faults does not justify replacing the general reminder.

| Build | Fixed /4 | Unchanged /4 | Controls passed /4 | Total ms | Median ms | Slowest ms | Calls |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Kotel repeat | 1 | 4 | 4 | 63071 | 6542.5 | 16916 | 10 |
| Boundary | 2 | 4 | 4 | 61454 | 7824.5 | 12551 | 11 |

| Case | Build | Control | Primary | Extra | Exact | Full | Identical | Total ms |
| --- | --- | --- | ---: | ---: | --- | --- | --- | ---: |
| Absolute end | Kotel repeat | no | 120 | 1200 | yes | yes | no | 16916 |
| Absolute end | Kotel repeat | yes | 120 | 1200 | yes | yes | yes | 7474 |
| Absolute end | Boundary | no | 43 | 419 | yes | no | yes | 10915 |
| Absolute end | Boundary | yes | 120 | 1200 | yes | yes | yes | 4061 |
| First choice | Kotel repeat | no | 116 | 1148 | yes | no | yes | 4821 |
| First choice | Kotel repeat | yes | 120 | 1200 | yes | yes | yes | 7293 |
| First choice | Boundary | no | 120 | 1200 | yes | yes | no | 12551 |
| First choice | Boundary | yes | 120 | 1200 | yes | yes | yes | 4180 |
| Initial bound | Kotel repeat | no | 111 | 1097 | yes | no | yes | 9969 |
| Initial bound | Kotel repeat | yes | 120 | 1200 | yes | yes | yes | 5792 |
| Initial bound | Boundary | no | 120 | 1200 | yes | yes | no | 9119 |
| Initial bound | Boundary | yes | 120 | 1200 | yes | yes | yes | 4979 |
| Prefix sum | Kotel repeat | no | 113 | 1119 | yes | no | yes | 5322 |
| Prefix sum | Kotel repeat | yes | 120 | 1200 | yes | yes | yes | 5484 |
| Prefix sum | Boundary | no | 113 | 1119 | yes | no | yes | 7704 |
| Prefix sum | Boundary | yes | 120 | 1200 | yes | yes | yes | 7945 |

## Timing

The first edit table sums request time and tokens up to and including the first edit action. A request can include thinking and tool selection. Reasoning may already count toward output. A missing report is distinct from a measured zero. External tool names and telemetry differ. Discovery GETs and generation POSTs are separate. New connection setup includes connection and handshake time. The after-write interval ends at headers. The largest body gap is between positive reads at the proxy. The last read is measured from request start. These intervals cannot isolate compute from transport. The timing trace records no payloads or credentials.

| Task | Build | Calls to first edit | Request ms | Reasoning | Output | Rest of reasoning | Rest of output | Unreported reasoning |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Packs | Pi 1 | 2 | 9804 | 2101 | 2602 | 14 | 17 | 0 |
| Packs | Kotel 1 | 2 | 8696 | 1978 | 2394 | 1322 | 1328 | 0 |
| Packs | Qwen Code 1 | 2 | 13004 | 2926 | 3403 | 22 | 25 | 0 |
| Packs | Direct 1 | 2 | 8368 | 1987 | 2370 | 1446 | 1452 | 0 |
| Packs | Codex CLI 1 | — | — | — | — | — | — | 0 |
| Packs | Previous 1 | 2 | 13662 | 3332 | 3965 | 1131 | 1163 | 0 |
| Packs | OpenCode 1 | 2 | 17059 | 4233 | 4676 | 14 | 17 | 0 |
| Relay | OpenCode 1 | 2 | 30375 | 8130 | 8591 | 144 | 147 | 0 |
| Relay | Previous 1 | 2 | 4612 | 781 | 1268 | 1455 | 1461 | 0 |
| Relay | Codex CLI 1 | — | — | — | — | — | — | 0 |
| Relay | Direct 1 | 2 | 7550 | 1807 | 2168 | 2660 | 2862 | 0 |
| Relay | Qwen Code 1 | 2 | 21301 | 5727 | 6300 | 15 | 18 | 0 |
| Relay | Kotel 1 | 2 | 8067 | 1996 | 2378 | 1414 | 1485 | 0 |
| Relay | Pi 1 | 2 | 2497 | 2 | 492 | 1603 | 2330 | 0 |
| Relay | Direct 2 | 2 | 7266 | 1503 | 1992 | 4941 | 5125 | 0 |
| Relay | Codex CLI 2 | — | — | — | — | — | — | 0 |
| Relay | Previous 2 | 2 | 5732 | 1072 | 1485 | 3398 | 3430 | 0 |
| Relay | OpenCode 2 | 2 | 8001 | 1463 | 1791 | 88 | 91 | 0 |
| Relay | Pi 2 | 2 | 2672 | 2 | 687 | 2296 | 3868 | 0 |
| Relay | Kotel 2 | 2 | 13860 | 3505 | 4014 | 1280 | 1286 | 0 |
| Relay | Qwen Code 2 | 2 | 54067 | 16111 | 16813 | 5758 | 5828 | 0 |
| Packs | Qwen Code 2 | 2 | 15109 | 3915 | 4437 | 464 | 467 | 0 |
| Packs | Kotel 2 | 2 | 9782 | 1967 | 2505 | 706 | 712 | 0 |
| Packs | Pi 2 | 2 | 9100 | 2073 | 2500 | 48 | 51 | 0 |
| Packs | OpenCode 2 | 2 | 20181 | 5300 | 5821 | 1291 | 1294 | 0 |
| Packs | Previous 2 | 2 | 10969 | 1504 | 2027 | 743 | 1063 | 0 |
| Packs | Codex CLI 2 | — | — | — | — | — | — | 0 |
| Packs | Direct 2 | 2 | 9584 | 2144 | 2738 | 467 | 473 | 0 |

| Runs | GETs | Responses 200 | Median ms | Longest ms | POSTs | Reused | Without headers | Without body |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| matched | 32 | 32 | 272.5 | 1520 | 54 | 10 | 0 | 0 |
| conditional | 8 | 8 | 262.0 | 613 | 20 | 4 | 0 | 0 |
| fresh | 28 | 28 | 281.5 | 1272 | 151 | 75 | 0 | 0 |

| Sample | Build | Calls | New | Setup median ms | Max ms | Connect max ms | Handshake to ready max ms | After write median ms | Max ms | Body gap median ms | Max ms | Last read max ms | Measured ends | Failures |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Fixed | Previous | 27 | 23 | 96.0 | 223.5 | 172.3 | 142.1 | 209.8 | 1747.3 | 289 | 1305 | 10696 | 27 | 0 |
| Fixed | Kotel | 27 | 21 | 96.4 | 331.7 | 164.5 | 184.4 | 183.5 | 1260.8 | 251 | 12527 | 88062 | 27 | 0 |
| Policy | Previous | 10 | 8 | 97.2 | 399.0 | 323.4 | 221.5 | 163.9 | 2092.8 | 238.5 | 353 | 2723 | 10 | 0 |
| Policy | Kotel | 10 | 8 | 99.1 | 227.7 | 152.4 | 75.2 | 174.6 | 1257.7 | 14.0 | 521 | 1384 | 10 | 0 |
| Fresh | Previous | 22 | 8 | 101.0 | 247.1 | 50.9 | 201.0 | 203.3 | 1714.9 | 194.5 | 2970 | 12305 | 22 | 0 |
| Fresh | Kotel | 17 | 11 | 97.5 | 113.9 | 63.8 | 59.3 | 165.8 | 1310.9 | 107 | 1332 | 13312 | 17 | 0 |
| Fresh | Direct | 21 | 12 | 101.1 | 1959.5 | 282.2 | 1677.3 | 202.7 | 3300.7 | 217 | 1468 | 9096 | 21 | 0 |
| Fresh | Pi | 19 | 14 | 103.0 | 184.1 | 131.8 | 91.4 | 196.9 | 440.9 | 554 | 3313 | 8872 | 19 | 0 |
| Fresh | OpenCode | 12 | 7 | 98.1 | 239.8 | 189.8 | 51.9 | 267.1 | 493.9 | 626.5 | 1380 | 28410 | 12 | 0 |
| Fresh | Qwen Code | 13 | 7 | 100.6 | 150.6 | 73.4 | 101.7 | 280.2 | 1757.9 | 365 | 1430 | 53100 | 13 | 0 |
| Fresh | Codex CLI | 47 | 18 | 119.7 | 2158.9 | 2051.7 | 407.6 | 321.9 | 1790.1 | 187 | 10581 | 45452 | 47 | 0 |

## Checks and next step

The first checks reproduced the missing scope order and correction guidance before the implementation changed. The new tests cover a second correction, failed edits, read-only feedback, instructions with competing replies and preservation of the model's actual message when it includes extra commentary or a reported failure. The focused review suite passed three consecutive runs under race detection. The complete macOS race suite, module verification, formatting and vet passed. The application and tests also compiled for macOS arm64 and amd64, Linux amd64 and Windows amd64. These are compile-only checks on the target platforms.

Two grading passes on the main set produced matching checksums. The main set includes 28 independent, 32 fixed-draft and eight policy sessions. The 68 discovery calls succeeded. All 225 generation requests received headers and body data. The timing tables exclude the separate boundary experiment. No uncertain request was replayed. The model was unloaded after the main trial. No GUI tasks were created. No release.

The separate 16 follow-up sessions bring the total to 84. Both grading passes matched for the follow-up as well. The host confirmed the model was unloaded again at the end.

Keep stage 2 open. Replay the paid-end tie, partial coverage at a target count and empty selection with a mandatory transition against their working counterparts. Test whether a concrete check of one required transition can replace part of the generic reminder. Track changes to already passing files and verify exact replies without hiding failures. Repeat all five adapters on fresh tasks and separate first-edit request time from time after the write. Keep cold starts and native editing separate.
