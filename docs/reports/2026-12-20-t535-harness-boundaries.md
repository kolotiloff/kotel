# T-535 — Scheduling failures and self-review

This branch uses revision C. With the default output setting it delivered a correct schedule in 43.645 s, a correct reservation pipeline in 7.591 s and correct audio restoration in 15.203 s. Its cycle run failed. All three successes had correct files before review. In the fixed-draft comparison it preserved two correct files and repaired the audio cutoff, but still missed both scheduler defects. This is evidence for a limited change in guidance. It does not establish a general speedup or reliable automatic correction.

## Where the runs diverged

In [T-534](2026-12-20-t534-harness-review.md) the built-in worker took 52.700 s to read the file. The next response reported 16,456 completion tokens, all reasoning, then ended without a tool call or visible text. The worker failed at 130.851 s. There was no edit to review. The successful adapter read early, then spent most of its time producing the implementation. Those observations do not establish a server cutoff.

Here the prior worker read at 3.065 s and saved a draft at 52.512 s. It went from 31 to 33 of 200 cases during review and missed the requested final format. The first candidate (A) read at 2.331 s and saved at 50.598 s. It replied exactly as requested after review, but its file exceeded the independent CPU guard. Both workers can reach the edit. Neither timing proves a prompt effect.

A single two-job case reproduces both errors. With jobs `[[0,2,0],[1,1,0]]` and switch cost 1, job 0 retains the CPU when job 1 arrives. The correct completion times are `[2,4]`.

- The prior solution kept the first unit of work in the remaining time when an arrival interrupted a scheduling interval. It produced `[3,5]`.
- The first candidate excluded the running job from its comparison. Its continuation branch was unreachable and it repeatedly paid the switch cost and reselected job 0 without reducing its remaining work. With zero cost even the clock stalled.
- The passing OpenCode solution accounted for each elapsed interval and kept the current job eligible. It passed all 200 cases and 146 additional small checks. Correcting each faulty solution in memory, one change per solution, also passed both sets. Neither diagnostic patch was counted as a model result or supplied to the model.

## Design

Use the same three [fixtures and grading rules](2026-12-20-t534-harness-review.md#trial-design) as T-534, including unchanged starters at 16/200 for scheduling, 24/120 for cycle selection and 0/100 for reservations. The reservation gate requires touching all three modules. The original modules pass 18 behavioral cases without that gate. A complete task requires all cases, delivery, literal `DONE`, matching inputs and no observed forbidden tools. An unmodified file can pass some cases. A stopped grader cannot certify individual case counts. A restriction in the task text does not enforce tool permissions.

The Mac ran the worker and file tools in private fresh projects and homes. PC-1 served Qwen4-35B-A3B-UD-IQ4_XS-ninfer-v3 on NInfer with a 262,144-token context through the normal Kotel proxy. One worker at a time used the warm endpoint. Each worker had 240 s. A private observer recorded request settings and finish metadata. The three tasks used different adapter orders. The comparison includes every scheduled slot, with no retry of a failed or uncertain answer. These are individual observations with uncontrolled sampling, caching and host load. Wall time includes worker startup and tool calls. The Mac also ran local checks. This measures remote inference with Mac files. Native Windows editing, direct CLI controls and sustained speed remain open.

The reference revision is `52859abb8001eca5d8f6459f86f3a3f971ef6930` ([#422](https://github.com/kolotiloff/kotel/pull/422)). Candidate A asks the model to read relevant existing code when allowed and needed. Its bounded review asks for an expected outcome derived from the request and a trace on a small boundary case. Candidate B also asks about loop progress and accounting for partial work exactly once. Kotel keeps the same tool permissions, step budgets and model settings across A, B and C. A reasoning-only response now has its own diagnostic. Explicit length errors and interrupted responses keep their previous handling. No automatic retry is added.

## Five harnesses

The primary comparison uses A. The extra Kotel trials below are separate. The order for scheduling was OpenCode, Kotel, Pi, Qwen Code, Codex CLI. For reservations it was Qwen Code, Pi, Codex CLI, OpenCode, Kotel. For the cycle it was Codex CLI, Kotel, OpenCode, Qwen Code, Pi. The adapters used OpenCode 1.19.6, Pi 1.10.0, Qwen Code 0.30.0 and Codex CLI 0.177.4. The proxy saw output limits of 32,000 tokens for OpenCode and Qwen Code and 16,384 for Pi. Kotel and Codex CLI sent neither output-limit field. A server limit may still apply. The first token column measures the first reported request. An adapter step can differ from a model call. Use elapsed worker times. The wall clock changed during the reservation trial, so cross-host timestamp comparisons would be unreliable.

| Task | Harness | File cases | Exact | Shell requests | Full | ms | First token ms | Steps | Input | Cached | Output |
|---|---|---|---|---:|---|---:|---:|---:|---:|---:|---:|
| Cycle | Kotel | 117/120 | no | 0 | no | 67875 | 995 | 5 | 11904 | 10292 | 19022 |
| Cycle | OpenCode | 120/120 | yes | 0 | yes | 61407 | 2931 | 2 | 32057 | 24477 | 17153 |
| Cycle | Codex CLI | 120/120 | yes | 2 | no | 55817 | 1895 | 3 | 55966 | 54059 | 14939 |
| Cycle | Pi | 90/120 | yes | 0 | no | 28358 | 1414 | 5 | 27182 | 24603 | 7403 |
| Cycle | Qwen Code | 24/120 | no | 0 | no | 20118 | — | 0 | — | — | — |
| Reservations | Kotel | 100/100 | yes | 0 | yes | 7001 | 972 | 5 | 11398 | 10177 | 1101 |
| Reservations | OpenCode | 100/100 | no | 0 | no | 131548 | 2268 | 7 | 103625 | 52969 | 41889 |
| Reservations | Codex CLI | 100/100 | yes | 3 | no | 13881 | 2448 | 4 | 41963 | 35503 | 1419 |
| Reservations | Pi | 91/100 | yes | 0 | no | 6288 | 1848 | 5 | 15483 | 14023 | 716 |
| Reservations | Qwen Code | 100/100 | yes | 0 | yes | 12847 | 1701 | 5 | 46789 | 43477 | 2636 |
| Scheduler | Kotel | CPU guard | yes | 0 | no | 54502 | 1400 | 4 | 9390 | 7237 | 15107 |
| Scheduler | OpenCode | 200/200 | yes | 0 | yes | 69603 | 2547 | 3 | 42467 | 34461 | 18633 |
| Scheduler | Codex CLI | 16/200 | no | 1 | no | 240196 | 3113 | 2 | 9731 | 0 | 43 |
| Scheduler | Pi | 21/200 | yes | 0 | no | 51075 | 1629 | 3 | 22870 | 20176 | 14908 |
| Scheduler | Qwen Code | 16/200 | no | 0 | no | 240109 | 2335 | 5 | 31584 | 22127 | 60550 |

OpenCode completed two tasks under these rules. Kotel and Qwen Code each completed one. The other adapters had no full passes. Codex CLI delivered two correct files using prohibited shell requests. On scheduling it and Qwen Code reached the time limit with unchanged files. Qwen Code could not resolve the NInfer model on the cycle task. The OpenCode reservation files passed, but the adapter rejected a duplicate response completion. An observed shell count of zero cannot establish everything an external process did internally. The CPU guard prevents an ordinary case count for A on scheduling. The separate two-job reproduction confirms nontermination.

Kotel's cycle file scored 120/120 before review and 117/120 after it changed an offset in the reconstruction step. It also added text before the required answer. The same review left correct reservation and audio files intact.

## Isolating review

Use the same system prompt for every column, including the prior reminder. Script the initial file read, write and provisional answer. Then send a real request for review and let the worker execute allowed edits and finish. Each row starts from identical file content and a fresh history. The seeded scheduler with accounting errors and the faulty cycle draft came from the final reference files. The stuck scheduler came from A. The correct cycle file is A's pre-review version. The audio task covers circular gaps, a maximum interpolation length, exact integer arithmetic and rounding away from zero. Its independent reference was cross-checked on 9,102 small combinations. The incorrect draft rejects gaps exactly at the allowed length.

C asks for a trace of a supplied example and a different boundary case, tracking unchanged values and checking a proposed correction before editing. These are exploratory comparisons. A single response per cell cannot estimate a success rate. The first four attempts at the private seeded setup received HTTP 404 before inference because the scripted client skipped NInfer model discovery. They are excluded. Fresh sessions used the normal runtime model lookup and idle timeout. A separate lookup for the correct audio control timed out before any generation. After a successful read-only lookup the control ran in a fresh workspace. The production lookup is unchanged.

Scores below are final file cases passed. An asterisk marks an inexact reply. A dash marks failure to obtain a review. A guard marks a run stopped by the CPU limit without a complete score.

| Draft | Before | Prior | A | B | C |
|---|---:|---:|---:|---:|---:|
| Scheduler, double counting | 33/200 | 33 | 33 | 33 | 33 |
| Scheduler, stalled loop | guard | guard | — | guard | guard |
| Cycle, ordering and count | 66/120 | — | 66 | 66 | — |
| Audio, wrong cutoff | 49/100 | 49\* | 49 | 100 | 100\* |
| Cycle, correct | 120/120 | 120 | 120 | 120 | 120 |
| Audio, correct | 100/100 | 100 | 100 | 100 | 100 |

All four variants for each row had identical histories through the seventh message, including the scripted answer. Each emitted one review event. The missing observations are a 502 for prior review on the faulty cycle, a 120 s idle timeout for A on the stalled loop and another for C on the faulty cycle. The prior reminder changed the correct cycle file while preserving its score. A, B and C kept both correct controls byte-for-byte. B and C fixed the audio boundary, but C added extra text. Do not attribute individual differences to the reminder alone. Cache state and sampling were uncontrolled.

## Fresh Kotel runs

The prior worker and each revision received clean copies of the inputs. Each cell gives passed cases and elapsed milliseconds. A dash marks failed delivery. The prior worker has both the original startup prompt and the original reminder. The cycle has 120 cases, reservations and audio 100 each and scheduling 200. The audio exercise was first used in this investigation.

| Exercise | Prior | A | B | C |
|---|---|---|---|---|
| Cycle | 66 (27519) | 117\* (67875) | 90\* (38203) | — (167519) |
| Scheduler | 33\* (63035) | guard (54502) | — (124347) | 200 (43645) |
| Reservations | 100 (8342) | 100 (7001) | — (20001) | 100 (7591) |
| Audio | 100 (11019) | 100 (16480) | 100 (24354) | 100 (15203) |

B hit a 120 s idle timeout before editing the scheduler. The reservation run timed out during model discovery. Its cycle review improved 82 cases to 90 but missed the reply format. C wrote a function named `select_cycle` where the task required `select` and then went 120 s without data before review. Its file scored 0/120. A name-only change in a disposable copy passed 120/120. The failed run stays in the table. Catching a broken public interface before completion remains useful work.

C's scheduler passed the extra 146 cases as well. Its measured time was 25.958 s less than the fastest complete scheduler in the original group. The scheduler and the reservation repair were separate observations after the initial comparison. Some follow-up runs overlapped an independent cloud task on PC-1 while the local model had no other work. The different host conditions and unchanged correct drafts prevent attributing the time difference to review.

## Output limit probe

Use the same private A worker for both columns. The right column explicitly requests 32,000 output tokens. The left leaves that field to the engine. The original A trial and the first capped trial form the first pair. Two additional pairs reverse the order and then restore it. Check the initial system and user messages and the observed request fields for each run. This tests one difference between adapters. Their tool sets, history, prompts and other settings still differ.

| Pair | Default | 32,000 |
|---|---|---|
| 1 | guard (54502) | 200 (60110) |
| 2 | 33 (90063) | — (190497) |
| 3 | 200 (54638) | 200 (71985) |

The first capped file was already correct before review. It passed 200 cases and the additional 146. The second capped attempt saved a file worth 66/200 and then received no data for 120 s during review. The third capped trial improved from 12 to 200 cases before the reminder. The A worker completed one of three with the default setting and two of three with an explicit limit. A successful C run with the default setting rules out a requirement for that explicit setting. These observations do not isolate the engine's internal limits or prove what caused the earlier reasoning-only response. Keep the production default.

## Verification and open checks

All 57 measured sessions used isolated workspaces. PC-1 acknowledged a non-forced unload after the last trial and returned to its previous state with automatic loading blocked. Temporary test binaries were removed.

The Mac passed `bash scripts/check.sh` for each of A, B and C, including formatting, module verification, vet and native race tests. Focused tests exercise review limits and restrictions, actual and reported reasoning, true empty messages, valid tool calls, explicit length limits, errors and interrupted streams. A scripted read followed by a reasoning-only completion preserves usage and leaves the file untouched without a retry.

Keep the authoritative grade outside the model. Test fresh cases for public signatures, loop progress, regressions after a correct draft and stopping on real failures. Investigate incomplete delivery and transport stalls with corresponding server observations. No installed build was replaced. The trials used no GUI tasks, user project files or paid APIs.
