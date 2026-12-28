# T-538 — Preserve evidence across repeated reads and compaction

These are isolated scripted comparisons for stage 2. They use file tools and canned model responses. No provider, account or working device is used.

## Repeated reads

On `163fa2ae`, asking three times for lines 1–65 of the same draft returned 1,210 bytes each time. The comparison treated the appended reply instruction as part of the observed file data. Changing one line without changing the file size produced the same 1,210 / 1,210 / 1,210 byte pattern.

| Fixture | First read | Second read | Third read |
| --- | ---: | ---: | ---: |
| Unchanged draft | 1,210 | 361 | 147 |
| Same-size change between reads | 1,210 | 1,210 | 361 |

The worker still reads the file at each permitted attempt. The unchanged range refers to the previous copy after ignoring the appended Kotel instruction. The existing limit blocks the third duplicate. The externally changed line is sent in full, and the next match refers to those fresh bytes. Both cases deliver the exact requested reply. A separate control checks pending coordinator note reminders.

## Command evidence during compaction

Fifty valid call/result pairs contain a failed check surrounded by file reads. Before the fix both the 12,000-byte transcript and the deterministic recap omit the failed command and its exit diagnostic. The retained evidence is a short excerpt matched to the original tool call. It appears in the compacted model history even when the summary provider omits it. The recent tail includes a later successful check with its original call and result. The preserved excerpt describes earlier output and does not imply the old outcome still applies.

The generated and deterministic fixture paths both preserve the fixed task, the verbatim owner correction and the complete recent tool pairs. The generated transcript remains within 12,000 bytes. The reserved excerpt excludes stdin and is not copied into the visible summary event. Existing journal checks protect command ownership and suppress repeating interrupted work. The exact-count review from D-607 is unchanged.

Run the local Harness race tests for the review, compaction, interrupted command and journal resume fixtures. The remaining stage 2 work includes model quality on missing-minimum cases, elapsed time on fresh runs and repeated long compactions.

The integration check with T-563 exposed one additional case. A shell that exits with its output still open returns an unconfirmed outcome even when the exit code looks successful. The bounded command record now covers that result too. A second compaction retains the latest historical diagnostic if no newer command issue remains. A scripted model that returns the same short recap on both turns verified that the evidence survived twice.
