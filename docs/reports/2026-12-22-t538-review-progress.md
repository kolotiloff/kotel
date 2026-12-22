# T-538 — Draft protection and timing

On the same model Kotel, Pi, OpenCode and Qwen Code each passed 3/4. Codex CLI passed 0/4. Pi had the fastest median at 7.969 seconds. Kotel took 12.659 seconds and spent more time after the first edit. Kotel fixed one faulty draft and preserved two correct drafts. Separate 16-record checks exposed two remaining problems. Review broke two previously correct records in one run and missed a concurrent edit in the other. The 55-record runs failed before review. No general speedup is established.

## Review after compaction

The [previous control](2026-12-22-t538-owner-update.md) had all 55 balances right at the first proposal. Its review made 113 file reads but never read the final record. A request to read a misspelled filename failed. A later generated recap treated that missing name as work still to do. After the second review recap, 61 read attempts had reached 52 distinct edited files. Re-reading is allowed when earlier results have left the visible context. A file can change even after a successful read.

Twelve independent continuations started at that checkpoint on the previous build. All used the same saved history and one of three private copies. Clean had all 55 correct. Damaged had an incorrect last value. Prior had an incorrect value in its predecessor, which had already been read before the checkpoint. Each session received a warning to verify the possibly changed file against its predecessor. The model was never told whether an error existed. In-memory counters restart on resume.

Old asked to continue. Count also reported 52 of 55 full reads, named the three remaining files, distinguished reading from correctness and called for rechecking changed inputs. Both conditions ran twice in shuffled order with an 80-second limit. Each row gives the final record count, exact acknowledgement and full success including completion and permitted tools. Edits are attempts, including rejected operations. Output counts reported completion tokens.

| Input | Reminder | Final /55 | Exact | Full | Reads | Edits | Recaps | Steps | Time ms | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| damaged | old | 54 | no | no | 50 | 1 | 1 | 9 | 80001 | 11187 |
| damaged | count | 54 | no | no | 129 | 0 | 3 | 30 | 80000 | 20132 |
| clean | old | 55 | no | no | 18 | 0 | 0 | 18 | 80001 | 1165 |
| clean | count | 55 | no | no | 4 | 0 | 0 | 3 | 80001 | 491 |
| prior | count | 55 | yes | yes | 6 | 1 | 0 | 7 | 9725 | 2000 |
| prior | old | 55 | no | no | 33 | 1 | 1 | 34 | 80001 | 5801 |
| clean | old | 55 | no | no | 140 | 4 | 5 | 36 | 80001 | 19367 |
| damaged | count | 55 | yes | yes | 35 | 1 | 1 | 18 | 34457 | 7974 |
| damaged | old | 28 | no | no | 41 | 31 | 4 | 18 | 66004 | 16531 |
| prior | old | 54 | no | no | 62 | 0 | 2 | 59 | 80002 | 14475 |
| prior | count | 55 | yes | yes | 11 | 1 | 1 | 10 | 25756 | 6279 |
| clean | count | 55 | no | no | 126 | 0 | 4 | 18 | 80004 | 22098 |

The count experiment finished correctly on three of four damaged copies. The baseline finished correctly on none. In the baseline one corrected copy timed out and another went from 54 correct records to 28 after 27 successful targeted edits, then returned the superseded acknowledgement. Neither condition changed a clean copy. All four clean sessions timed out. The stronger prompt still allowed 129 reads in one failed attempt.

Across six runs per condition, the count experiment used 311 reads, 3 edit attempts and 309.943 seconds, compared with 344 reads, 37 edit attempts and 466.010 seconds. Five requests ended without headers across the two conditions. Deadlines cap timing, and this is one checkpoint. Keep the count experiment out of the product until fresh runs establish that it helps with clean inputs too. It must never authorize skipping a read or overwriting a file.

## Retained changes

In owner chat, track each file from a multi-file draft separately during self-review. Keep the existing single-file rule for an explicit acknowledgement. Before a whole-file replacement, require a full read of that draft and check the current bytes against the digest of that read. Compare the proposed content and the last read in one bounded pass. Identical writes remain no-ops. A read of another file does not unlock this one. Targeted edits remain available. This check is local to the current review. It does not prevent a write racing after the comparison or a logically wrong targeted edit.

Reuse a visible batch of successful writes only after a fresh full read matches the exact path and bytes. Check IDs, order and intact results within a bounded history and decoding budget. Preserve the file contents when evidence is missing, mismatched or no longer visible. Reuse changes the model's readback, never the underlying file read.

Record slow or interrupted inference stages with a short per-request tag shared by the broker and local model host. Omit payloads, endpoints, raw request identifiers, keys and error text. Missing boundaries use -1. Keep the same transport, retry policy and deadlines.

### Local checks

The pre-change runner overwrote a second draft without a full read and lost intervening edits of both equal and different lengths. The new tests preserved both changes, allowed a fresh replacement and kept a targeted correction to the other file. A separate failing test reproduced redundant readback after two writes in one turn.

Three scripted comparisons used the same two 1,536-byte files on the previous and retained implementations. Combined result text fell from 3,136 to 458 bytes. The local estimate for the whole next request fell from 2,835 to 2,071 tokens. This measures context reduction in the tested case. It does not establish a generation speedup. A separate scripted case used a real failing Go check in an isolated workspace with no dependency downloads. All three retained runs kept the failure ahead of the acknowledgement after compaction.

### Where a request waits

Two paired local supervisors exchanged one request in each direction using a deliberately delayed HTTP fixture. Both responses arrived and matched one broker and one host record each. The two paths cover a caller on the broker and a caller on a member. The fixture waited about 10.1 seconds to send headers and another 170 ms to finish.

| Direction | Broker queue ms | Dispatch to attachment ms | Stream ms | Host preparation ms | Engine headers ms | Relay ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Broker to member | 120 | 10117 | 157 | 1 | 10102 | 172 |
| Member to broker | 101 | 10107 | 170 | 3 | 10102 | 172 |

Dispatch means that the broker handed the job to a poll. It cannot confirm delivery to the engine. Host relay includes reading engine output. These durations overlap and cannot be summed across machines. The installed model host and broker were not replaced. The new stage timings are verified locally. Only caller-side timings are available for the live trials, so the cause of the earlier missing headers remains unknown.

## Long sessions from scratch

Two new sessions had 55 linked warehouse records, signed changes and per-record limits. The next record depends on the preceding result. Both started from identical untouched inputs and allowed only file tools. An owner update after the second tool operation changed the required reply, quoted the original instructions and warned about the final record. The client context was 8,192 tokens to force compression. The second session was set to change the last value after the initial proposal. Neither reached that proposal, so no change was injected.

- The first session read files 101 times and left all 55 balances unchanged. On the 106th generation request, a reused connection did not return headers within 120 seconds. The session ended at 190.542 seconds.
- The second session made 337 file reads and 15 attempted edits. Three edits were correct. All 12 remaining edits targeted filenames absent from the input. All were refused. A subsequent recap mentioned all 12 names. They appeared before that recap, so the recap alone cannot explain their origin. The 144th generation request, on a fresh connection, returned no headers for 120 seconds. Work continued after compaction. The session reached its 420-second limit while waiting for headers on request 198.

Both sessions had successfully read every record at least once. Offline replay of all 13 compactions preserved the exact owner update once outside the recap, the initial prefix, and the complete recent tail with both recorded and fallback summaries. That is a structural check only. Neither live session delivered an answer.

### Smaller control and changed file

Because neither long attempt reached review, two new 16-record sessions asked for each change immediately on visiting the record. They used a new input, the same corrected acknowledgement, a 170-second limit and the same warning in both sessions. They both returned the requested word but failed the independent grader.

- With no outside edit the first proposal had 14 correct records. Review fixed records 12 and 13, then broke 15 and 16 with targeted edits. It ended with 14 correct in 44.223 seconds. One compaction occurred after the review began.
- The other proposal had all 16 correct. Immediately after that snapshot the fixture set the final balance to -1. During review the model made 14 reads but never re-read the changed record. It returned the requested word with 15 correct in 28.367 seconds. This occurred without compaction.

Neither case involved a whole-file replacement. The current protection cannot catch a plausible but wrong targeted edit or an answer that assumes the previous result is still current. Treat both as regressions to test before changing review policy.

## Independent comparison

A single Windows computer served Qwen 4 35B A3B IQ4_XS through NInfer. Each adapter used an isolated macOS workspace and the same model with a 262,144-token context. One session used the model at a time. Local checks overlapped some sessions. Elapsed time excludes loading. This measures a network model with local file tools.

Both tasks changed the earlier one-pair condition to exactly two matching adjacent pairs, including overlaps. Bridges minimizes signed fees on a bounded path with a restriction on neighboring marked landings. Tickets maximizes the alternating sum of exactly k selections with different endpoint colors. Both require the lexicographically earliest optimal sequence, the score appended to that sequence and a distinct result for infeasible inputs.

Exhaustive enumeration and memoized search agreed on 120 primary and 1,200 additional distinct cases per task. Each set of 1,320 includes 440 ties, 550 unique optima and 330 infeasible cases. The starters scored 27 and 216 on Bridges and 11 and 133 on Tickets. A full pass requires both suites, completion, matching inputs, only permitted file operations and an exact acknowledgement. The tasks disallow commands, favoring adapters with file tools. Each ran twice per task with shuffled order. This small set measures these tasks only.

| Build | Code /4 | Full /4 | Total ms | Median ms | Slowest ms | Review ms | Steps | Input | Cached | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Kotel | 3 | 3 | 52883 | 12658.5 | 16970 | 21663 | 18 | 34285 | 28899 | 12577 |
| Pi | 3 | 3 | 40397 | 7969.0 | 17502 | — | 17 | 58645 | 51707 | 8308 |
| OpenCode | 3 | 3 | 55303 | 12386.0 | 21000 | — | 12 | 103316 | 71820 | 11794 |
| Qwen Code | 3 | 3 | 85969 | 22004.5 | 31385 | — | 12 | 112862 | 99883 | 23608 |
| Codex CLI | 0 | 0 | 172929 | 30069.5 | 94713 | — | 61 | 914580 | 877252 | 39947 |

| Task | Build | Before review /120 | Final /120 | Extra /1200 | Exact | Shell | Full | Total ms | First token ms | Review ms | Steps | Input | Cached | Output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Bridges | Codex CLI 1 | — | unchanged | unchanged | no | 9 | no | 32348 | 2217 | — | 13 | 116851 | 100272 | 6389 |
| Bridges | Codex CLI 2 | — | unchanged | unchanged | no | 10 | no | 27791 | 1713 | — | 13 | 136232 | 130207 | 5828 |
| Bridges | Kotel 1 | 82 | 82 | 761 | yes | 0 | no | 10596 | 845 | 3858 | 4 | 7378 | 5189 | 2617 |
| Bridges | Kotel 2 | 120 | 120 | 1200 | yes | 0 | yes | 12318 | 523 | 4816 | 4 | 7284 | 6379 | 3230 |
| Bridges | OpenCode 1 | — | 120 | 1200 | yes | 0 | yes | 9531 | 1710 | — | 3 | 25176 | 17296 | 1822 |
| Bridges | OpenCode 2 | — | 120 | 1200 | yes | 0 | yes | 21000 | 1793 | — | 3 | 27139 | 19253 | 5437 |
| Bridges | Pi 1 | — | 120 | 1200 | yes | 0 | yes | 7769 | 1032 | — | 3 | 9259 | 6710 | 1775 |
| Bridges | Pi 2 | — | 120 | 1200 | yes | 0 | yes | 17502 | 1754 | — | 5 | 21201 | 19509 | 3348 |
| Bridges | Qwen Code 1 | — | 63 | 567 | yes | 0 | no | 31385 | 2091 | — | 3 | 31473 | 23790 | 8891 |
| Bridges | Qwen Code 2 | — | 120 | 1200 | yes | 0 | yes | 25460 | 738 | — | 3 | 29012 | 27723 | 7137 |
| Tickets | Codex CLI 1 | — | unchanged | unchanged | no | 25 | no | 94713 | 1531 | — | 27 | 580719 | 573858 | 23885 |
| Tickets | Codex CLI 2 | — | unchanged | unchanged | no | 3 | no | 18077 | 930 | — | 8 | 80778 | 72915 | 3845 |
| Tickets | Kotel 1 | 120 | 120 | 1200 | yes | 0 | yes | 12999 | 556 | 5504 | 4 | 7303 | 6346 | 3140 |
| Tickets | Kotel 2 | 118 | 120 | 1200 | yes | 0 | yes | 16970 | 391 | 7485 | 6 | 12320 | 10985 | 3590 |
| Tickets | OpenCode 1 | — | 120 | 1200 | yes | 0 | yes | 14015 | 2726 | — | 3 | 25699 | 17837 | 2539 |
| Tickets | OpenCode 2 | — | 47 | 502 | yes | 0 | no | 10757 | 1835 | — | 3 | 25302 | 17434 | 1996 |
| Tickets | Pi 1 | — | 120 | 1200 | yes | 0 | yes | 8169 | 737 | — | 3 | 9340 | 8179 | 2005 |
| Tickets | Pi 2 | — | 47 | 509 | yes | 0 | no | 6957 | 1409 | — | 6 | 18845 | 17309 | 1180 |
| Tickets | Qwen Code 1 | — | 120 | 1200 | yes | 0 | yes | 18549 | 2059 | — | 3 | 27143 | 24399 | 4789 |
| Tickets | Qwen Code 2 | — | 120 | 1200 | yes | 0 | yes | 10575 | 662 | — | 3 | 25234 | 23971 | 2791 |

### Review and timing

Kotel preserved both fully correct drafts and fixed one of two faulty drafts. In the second Tickets run the first solution returned a zero score for an empty selection. Two matches are impossible there. Changing only that return value to the infeasible result raised the scores from 118 and 1,181 to 120 and 1,200. The review did not fix the first Bridges draft.

That draft rejected either marked endpoint unconditionally. It also checked the pair restriction only when the two visited indices were consecutive integers. For a four-position path with unit jumps and only the last position marked, the solution should visit every position. Instead it rejected the path. On separate copies, removing the endpoint rejection raised 82 and 761 to 113 and 1,090. Fixing only the path adjacency check gave 82 and 804. Both fixes together gave 120 and 1,200. Those diagnostic edits are excluded from the comparison.

Pi and OpenCode both returned a path of two selections on their second Tickets attempts, which cannot have two adjacent matches. Qwen Code missed the starting fee on one Bridges attempt. Codex CLI left all four starters unchanged.

The four attempts through the first edit took 27.042 seconds of request time for Kotel and 28.188 for Pi. After the first edit the figures were 24.059 and 10.334 seconds. Kotel spent 21.663 seconds in review, including the successful correction. This time the difference was concentrated after the first edit. Earlier tasks had a different distribution. These single-file sessions do not exercise the new batch readback and cannot establish a speedup from it.

| Task | Build | Tied /440 | Unique /550 | Impossible /330 | All /1320 |
| --- | --- | ---: | ---: | ---: | ---: |
| Bridges | Kotel 1 | 238 | 279 | 326 | 843 |
| Bridges | Pi 1 | 440 | 550 | 330 | 1320 |
| Bridges | OpenCode 1 | 440 | 550 | 330 | 1320 |
| Bridges | Qwen Code 1 | 178 | 122 | 330 | 630 |
| Bridges | Codex CLI 1 | unchanged | unchanged | unchanged | unchanged |
| Bridges | Kotel 2 | 440 | 550 | 330 | 1320 |
| Bridges | Pi 2 | 440 | 550 | 330 | 1320 |
| Bridges | OpenCode 2 | 440 | 550 | 330 | 1320 |
| Bridges | Qwen Code 2 | 440 | 550 | 330 | 1320 |
| Bridges | Codex CLI 2 | unchanged | unchanged | unchanged | unchanged |
| Tickets | Kotel 1 | 440 | 550 | 330 | 1320 |
| Tickets | Pi 1 | 440 | 550 | 330 | 1320 |
| Tickets | OpenCode 1 | 440 | 550 | 330 | 1320 |
| Tickets | Qwen Code 1 | 440 | 550 | 330 | 1320 |
| Tickets | Codex CLI 1 | unchanged | unchanged | unchanged | unchanged |
| Tickets | Kotel 2 | 440 | 550 | 330 | 1320 |
| Tickets | Pi 2 | 142 | 193 | 221 | 556 |
| Tickets | OpenCode 2 | 143 | 233 | 173 | 549 |
| Tickets | Qwen Code 2 | 440 | 550 | 330 | 1320 |
| Tickets | Codex CLI 2 | unchanged | unchanged | unchanged | unchanged |

## Timing

The first edit table sums request time and tokens up to and including the first edit action. A request can include thinking and tool selection. Reasoning may already count toward output. A missing report is distinct from a measured zero. External tool names and telemetry differ. Discovery GETs and generation POSTs are separate. New connection setup includes connection and handshake time. The after-write interval ends at headers. The largest body gap is between positive reads at the proxy. The last read is measured from request start. These intervals cannot isolate compute from transport. The timing trace records no payloads or credentials.

The aggregate table includes only sessions where an edit action was identified. A request may fail or be refused. Time outside the reported requests includes setup, tool operations and unreported intervals. A zero in a token column can reflect missing telemetry.

The network table covers independent sessions (fresh), long attempts (retained), checkpoint continuations (restored) and 16-record sessions (shorter). The final table covers independent sessions only.

| Build | With edit /4 | Requests through first edit ms | Later requests ms | Remaining wall ms | Later edits | Calls |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Kotel | 4 | 27042 | 24059 | 1782 | 1 | 18 |
| Pi | 4 | 28188 | 10334 | 1875 | 3 | 17 |
| OpenCode | 4 | 41131 | 8657 | 5515 | 0 | 12 |
| Qwen Code | 4 | 76121 | 6440 | 3408 | 0 | 12 |
| Codex CLI | 0 | — | — | — | — | — |

| Task | Build | Calls to first edit | Request ms | Reasoning | Output | Rest of reasoning | Rest of output | Unreported reasoning |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Bridges | OpenCode 1 | 2 | 7436 | 1358 | 1734 | 85 | 88 | 0 |
| Bridges | Kotel 1 | 2 | 6086 | 1265 | 1614 | 997 | 1003 | 0 |
| Bridges | Qwen Code 1 | 2 | 29929 | 8181 | 8824 | 64 | 67 | 0 |
| Bridges | Codex CLI 1 | — | — | — | — | — | — | 0 |
| Bridges | Pi 1 | 2 | 7096 | 1420 | 1760 | 12 | 15 | 0 |
| Tickets | Pi 1 | 2 | 7040 | 1485 | 1871 | 131 | 134 | 0 |
| Tickets | Codex CLI 1 | — | — | — | — | — | — | 0 |
| Tickets | Qwen Code 1 | 2 | 16335 | 4094 | 4556 | 230 | 233 | 0 |
| Tickets | Kotel 1 | 2 | 6108 | 1121 | 1459 | 1675 | 1681 | 0 |
| Tickets | OpenCode 1 | 2 | 11655 | 1852 | 2305 | 231 | 234 | 0 |
| Tickets | Pi 2 | 2 | 2590 | 2 | 413 | 301 | 767 | 0 |
| Tickets | OpenCode 2 | 2 | 8472 | 1508 | 1890 | 103 | 106 | 0 |
| Tickets | Qwen Code 2 | 2 | 8694 | 2023 | 2620 | 168 | 171 | 0 |
| Tickets | Codex CLI 2 | — | — | — | — | — | — | 0 |
| Tickets | Kotel 2 | 2 | 8910 | 2263 | 2618 | 843 | 972 | 0 |
| Bridges | Kotel 2 | 2 | 5938 | 1361 | 1663 | 1561 | 1567 | 0 |
| Bridges | Codex CLI 2 | — | — | — | — | — | — | 0 |
| Bridges | OpenCode 2 | 2 | 13568 | 3409 | 3710 | 1724 | 1727 | 0 |
| Bridges | Qwen Code 2 | 2 | 21163 | 5874 | 6343 | 791 | 794 | 0 |
| Bridges | Pi 2 | 2 | 11462 | 1751 | 2301 | 870 | 1047 | 0 |

| Runs | GETs | Responses 200 | Median ms | Longest ms | POSTs | Reused | Without headers | Headers but no body |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| fresh | 20 | 20 | 274.0 | 1394 | 120 | 64 | 0 | 0 |
| retained | 2 | 2 | 271.5 | 290 | 304 | 284 | 3 | 0 |
| restored | 12 | 12 | 381.5 | 2053 | 281 | 204 | 5 | 0 |
| shorter | 2 | 2 | 806.0 | 1315 | 66 | 43 | 0 | 0 |

| Sample | Build | Calls | New | Setup median ms | Max ms | Connect max ms | Handshake to ready max ms | After write median ms | Max ms | Body gap median ms | Max ms | Last read max ms | Measured ends | Failures |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Fresh | Kotel | 18 | 12 | 111.9 | 228.7 | 170.8 | 60.8 | 193.3 | 3585.8 | 153.5 | 742 | 8317 | 18 | 0 |
| Fresh | Pi | 17 | 8 | 99.4 | 287.4 | 176.9 | 110.3 | 224.8 | 2137.9 | 460 | 1331 | 9628 | 17 | 0 |
| Fresh | OpenCode | 12 | 9 | 102.0 | 298.5 | 194.7 | 103.8 | 297.2 | 1367.4 | 819.0 | 2330 | 11660 | 12 | 0 |
| Fresh | Qwen Code | 12 | 7 | 115.5 | 199.6 | 124.0 | 110.1 | 313.4 | 1859.1 | 387.5 | 1022 | 27558 | 12 | 0 |
| Fresh | Codex CLI | 61 | 22 | 102.3 | 164.2 | 113.7 | 95.4 | 396.7 | 8315.6 | 245 | 3866 | 17500 | 61 | 0 |

## Checks and next step

Both new regression tests failed on the preceding implementation. Focused race checks passed three times. The complete macOS race suite, module verification, formatting and vet passed. The application and tests compiled for macOS arm64 and amd64, Linux amd64 and Windows amd64. Cross-target checks do not execute the binaries.

Two grading passes produced identical checksums for 36 live sessions. The 12 checkpoint continuations used the previous implementation with controlled reminder text. The 20 independent sessions, two full-length attempts and two shorter controls used the retained changes. All 36 discovery calls succeeded. Eight of 771 generation requests ended without headers, including requests cut short by the trial budgets. The model was unloaded after each series. The tests created no application tasks. No paid services, publication or installation.

Keep stage 2 open. Start with the two 16-record drafts. Trace the incorrect edits to previously correct records and the missed concurrent change. Compare against unchanged controls before retaining any new review cue. Reproduce the two missed adjacency checks on saved drafts and clean counterparts. Separate the cost of the first edit from subsequent verification. Test whether retaining the last confirmed file transition across compaction reduces repeated reads and references to nonexistent files. Require fresh evidence for a correction. Repeat the interrupted long sessions with paired stage timings when both ends run the instrumented build. Do not retry an uncertain request.
