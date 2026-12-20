# T-529 — Interrupted commands, tool feedback and local trials

Stage 2 started on the 1.0.47 sources (`4db0823b`). [T-528](https://github.com/kolotiloff/kotel/pull/418) at `ec9bac5c` has the same local worker. The integration includes its updated task and window code. All live trials in this report used private, fresh local projects on a Mac. No owner chat, cloud account or paired device was used.

## Checks with a known answer

A POSIX fixture writes a marker, then interrupts its shell. The worker writes the same file and asks for the same command with a trailing status print. Another unrelated check passes. Real commands ran on the Mac. The model and claimed verdicts were scripted.

| Scenario | Commands | Marker writes | Model calls | Reminders | Last scripted verdict |
|---|---:|---:|---:|---:|---|
| Baseline, unchanged file | 3 | 2 | 6 | 0 | verified |
| Candidate, unchanged file | 2 | 1 | 7 | 1 | unresolved |
| Either, genuine repair | 3 | 2 | 6 | 0 | verified |

The extra review turn asks about the missing exit. Both newline and semicolon variants now preserve the missing exit or timeout even if the **first** command had the status print. All four combinations lost the reminder before the change. Test coverage also distinguishes escaped separators, comments, changed input and redirection. Arbitrary shell equivalence is outside this change. A bounded reminder cannot establish that a model's report is true.

For the earlier nearest-smaller self-check, the claim that the previous element of a decreasing sequence was smaller failed on both implementations. An independent backward scan checked all 364 lists of length zero through five over three signed values. The correct stack matched all. Keeping equal elements on the stack failed 327, first on two equal negatives. A failed inline assertion alone cannot distinguish the cases.

A scripted client used the latest real file contents to select each successive read, then wrote and reread the answer. Both workers completed 59 steps across two compactions with the original requirement intact and the legacy 50 setting. This isolates the runtime's behavior from a real model's decision to stop.

## Local model

Qwen3 4B Q4_K_M, llama.cpp b13171 on loopback, one slot, temperature zero, seed 529, reasoning off. Each short fixture has a 20-step test budget and a 16,384-token window. Prompt caching was disabled. The model was asked to change only the implementation, run the supplied check and return exactly `DONE`. An independent grader also checked 80 seeded cases and preserved input per exercise. Runs alternate order within each pair. TTFT is the first request. Times are milliseconds including local tool work in the total. Other suites ran concurrently. A completed chat turn alone earns no credit.

| Task | Worker | Contract | TTFT | Total | Calls / steps | Input / cached / output |
|---|---|---|---:|---:|---:|---:|
| Sum signed values | Release | Fail | 1907 | 12023 | 4 / 4 | 5081 / 0 / 297 |
| Sum signed values | Candidate | Pass | 1904 | 14003 | 5 / 5 | 6554 / 0 / 246 |
| Last n values | Candidate | Pass | 2123 | 30838 | 9 / 9 | 13623 / 0 / 451 |
| Last n values | Release | Pass | 2212 | 13143 | 5 / 5 | 6445 / 0 / 123 |
| Merge consecutive ranges | Release | Fail | 1952 | 55278 | 10 / 10 | 18496 / 0 / 1569 |
| Merge consecutive ranges | Candidate | Fail | 2216 | 13144 | 3 / 3 | 3726 / 0 / 446 |
| Most recent distinct keys | Candidate | Fail | 2182 | 11941 | 3 / 3 | 3706 / 0 / 367 |
| Most recent distinct keys | Release | Fail | 2199 | 23734 | 6 / 6 | 8267 / 0 / 577 |

The release treated a file passed to list_files as an empty directory. The candidate identifies the misuse and points to read_file. It gives a project-relative recovery hint for missing directories. On both advanced tasks the first two calls were list_files on the source file and read_file. The third response was an edit on the release and a proposed solution without a tool call on the candidate. The candidate received accurate feedback on the first call. The reader returned the same source. No edit reached the worker in either of the two failed candidate sessions. The release attempted edits but failed its checks. Shorter failures are not a speed gain. The common pass cost 17,695 ms more on the candidate after one failed check, a second inspection, a repair and a passing check. A new run on a quiet host is required before comparing speed.

## Dependent repair

Follow 55 opaque links from the starting file to the authoritative service price. Ignore a decoy, change one CSV value, preserve all other bytes, verify and answer exactly `DONE`. No solution or next step was provided. The real model had a 7,168-token compaction window, prompt caching on and no explicit step cap. No extra correction turns were granted.

| Worker | File / contract | TTFT | Total | Calls / steps | Input / cached / output |
|---|---|---:|---:|---:|---:|
| Release | Fail / fail | 2099 | 4164 | 3 / 3 | 3746 / 2393 / 117 |
| Candidate | Fail / fail | 2191 | 16956 | 10 / 10 | 19005 / 16426 / 652 |
| Experimental owner prompt | Pass / fail | 2019 | 170772 | 68 / 66 | 242985 / 221294 / 7564 |

The release guessed a nonexistent directory twice. The candidate recovered but ended with a plan to read another file. The prompt experiment continued past step 50, compressed history twice and corrected exactly the desired value. It then tried a build check unsupported by the fixture and gave an explanation instead of the required answer. A failure to verify must remain visible.

Earlier exploratory runs also failed the two advanced exercises in both arms. A guard-only build stopped after three calls on the long exercise and a directory hint alone took ten. The first prompt pilot and release each passed only the last-n control of two. These pilots informed diagnosis and are excluded from the final paired totals.

A second experimental instruction to act directly failed all four short contracts. It reached the correct price in 35,952 ms with 55 calls and no compaction (1,962 ms TTFT, 190,897 input, 185,300 cached, 1,528 output). It skipped eight linked records and gave a narrative instead of the exact answer. Neither experimental instruction was retained.

| Second pilot | Contract | TTFT | Total | Calls / steps | Input / cached / output |
|---|---|---:|---:|---:|---:|
| Sum signed values | Fail | 2041 | 13741 | 4 / 4 | 5313 / 0 / 260 |
| Last n values | Fail | 2313 | 50724 | 11 / 10 | 19073 / 0 / 1136 |
| Merge consecutive ranges | Fail | 2023 | 21623 | 6 / 6 | 8607 / 0 / 557 |
| Most recent distinct keys | Fail | 2139 | 10593 | 3 / 3 | 3865 / 0 / 306 |

## Next checks

Keep the independent grader. Trace delivery of proposed code without edits and verify the first difference before making further prompt changes. Repeat on fresh projects with a quiet host. The older [four-project comparison](2026-12-17-t510-buffered-delivery.md) had a 3,659 ms total gap and 14 extra calls. It used different tasks and does not measure this revision. The speed target and the live long-task contract remain open.

The focused race checks passed three times. The full `bash scripts/check.sh` passed on macOS arm64 with Go 1.27.5 after integration with T-528.

## Follow-up on proposed edits

A third private experiment changed only the directory error. It pointed to the editing tool when a change had been requested. It did not add a new model turn or force an edit. Two files passed their independent checks. None of the four responses matched the full contract. The last-n control regressed. These trials overlapped with an independent paired pilot and do not establish speed. The experimental change was discarded.

| Exercise | File | TTFT | Total | Calls / steps | Input / cached / output |
|---|---|---:|---:|---:|---:|
| Merge consecutive ranges | Fail | 2215 | 15317 | 3 / 3 | 3758 / 0 / 503 |
| Most recent distinct keys | Pass | 2241 | 29514 | 6 / 6 | 9328 / 0 / 641 |
| Sum signed values | Pass | 2320 | 17957 | 5 / 5 | 6628 / 0 / 295 |
| Last n values | Fail | 2428 | 36789 | 8 / 8 | 12249 / 0 / 557 |

Next compare a bounded correction after an explicit, unmet file requirement with a read-only question that asks for sample code. A proposed solution alone cannot prove an edit was requested. Require evidence of the requested artifact and preserve refusal, access and timeout semantics.
