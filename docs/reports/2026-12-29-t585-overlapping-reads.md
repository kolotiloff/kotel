# T-585 · Overlapping file reads in the worker context

The built-in worker reads the current file on every accepted request. When a later range overlaps an earlier read of the same path, Kotel can replace a consecutive run of identical numbered rows with one range reference. New and changed rows are always literal. A reference is used only if it is shorter than the rows. The reply retains the current line count, partial-read notice and task hints.

## Before and after on the same pair

Two isolated loopback supervisors routed the task and its report. The baseline was `c61e314c`. Both versions used the same fixture and four worker requests per task. The worker read lines 1–48 twice, then 25–72. In the changed-file scenario a separate writer replaced line 33 before the last read. A scripted worker checked the result before reporting. Each task delivered exactly one expected report on the originating peer, including the marker on line 68 and, when changed, the new value of line 33.

The actual request sequences were replayed with the same local SmolLM2-135M-Instruct model and tool catalog. The first request had a cold cache and the remaining requests reused the same slot. One output token per request exposed the engine's fresh and cached input counters. Only incidental task IDs and test directories were matched across runs.

| Whole task (4 requests) | Total input before → after | Fresh input before → after | Cached input before → after | Fresh saving |
|---|---:|---:|---:|---:|
| Unchanged overlap | 17,903 → 17,246 | 5,974 → 5,317 | 11,929 → 11,929 | 657 (11.0%) |
| Line 33 changed | 17,883 → 17,269 | 5,954 → 5,340 | 11,929 → 11,929 | 614 (10.3%) |

The final tool response alone fell from 1,361 to 704 reference tokens in the unchanged case (2,868 → 1,529 bytes), and from 1,341 to 727 in the changed case (2,839 → 1,611 bytes). The shortened reply kept all new lines 49–72. In the changed case the worker saw two unchanged ranges, 25–32 and 34–48, with the replacement on its own numbered line. With the original unmatched request bodies the fresh savings were 657 and 615 tokens.

## What survives compaction

Each of three additional tasks forced the production history compactor to run once on each version. The fixture changed line 33, inserted a line at 38 and removed the original line 44. It checked the current text at all 48 requested positions and the absence of the deleted original. Every task delivered one report to the originating peer.

| State at the request that consumes the result | Literal rows before → after | Tool-response reference tokens before → after |
|---|---:|---:|
| Earlier read survives in the recent history | 48 → 32 | 1,322 → 919 |
| Earlier read discarded before the worker requests the overlap | 48 → 48 | 1,322 → 1,322 |
| Earlier read discarded between executing the overlap and sending its result to the model | 48 → 48 | 1,322 → 1,322 |

Only rows 25–32, 34–37 and 45–48 could be referenced in the retained case. All shifted and modified rows were present literally. The other two cases returned the full current range despite the earlier read in the task's journal.

A regression test also reads the same range twice, compacts both reads away and edits the file. On the baseline a third request was blocked as a duplicate. With the correction it returns the new value and the unchanged neighboring row in full.

## Scope

The journal stores full numbered reads so Kotel can reconstruct the surviving transcript after compaction or resume. The per-run lookup uses only rows from paired file calls in that transcript. A context summary cannot supply source rows. External native CLIs manage their own context and continue receiving literal file ranges. Task attachments and captured command logs keep their independent formats. These figures measure local model input on the scripted workload. Hosted model billing and autonomous tool selection were outside this check.
