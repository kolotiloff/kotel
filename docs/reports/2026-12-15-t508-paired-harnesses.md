# T-508 paired harness verification, December 15

Two signed, private previews on the MacBook and PC-1. No public release. The Mac ran a separate preview. The Windows version is confirmed by the paired background client. The Windows foreground window was not inspected. No Team membership or provider sign-in was changed.

## What changed

Preview 311, revision `d62a9a0`, added task-only alternatives for installed local runners on paired, shared endpoints. Before the change the Windows computer had five runners but only three saved profiles for the NInfer model. No new profile was saved for the other two. Saved or disabled pairs take precedence. Selectors use the existing task routing and snapshot path. The picker can read extra selectors from the model inventory even when the short provider list fills up.

The 1.0.42 broker accepts only the first three harness names. The old fallback removed all runner, placement and context details on all three models. Preview 312, revision `69550f6`, narrows that fallback and recovers the two missing names through the existing paired capabilities call. A hint can only supply a supported missing name for an existing ID. The same preview changes outbound scheduling for version requests and replies.

## Native Windows comparison

PC-1 ran both the tools and Qwen 4 through NInfer. All five runners used the same model and a reported capacity of 262,144 tokens. New owner tasks were sent one at a time. Instructions prohibited reading or modifying existing project content. Results were checked against an independent SHA-256 digest, a fresh tag and a row count of 51. Each trial was observed through the paired feed. The observed time includes dispatch, transport and polling. Worker time comes from the task record. Tool errors are counted even if the runner recovered. Cached input is included in input. For every saved feed the request count and the sums of step input and output tokens were checked against the totals.

Preview 311 used an isolated Windows temporary directory per trial. Generate 257 records, filter and group them, select the three largest values per group with an index tie-break, write an exact ASCII result with LF endings and verify the bytes separately. The temporary directory is outside the project. This tests different tool access policies as well as reasoning. Three proofs matched. OpenCode exited after a failed write. Codex CLI reported that command approval failed, even for a simple command. Its completed report was a blocker, so it received no credit. Kotel recovered from three tool errors. Pi recovered from one. No attempt was made to disable approvals.

Preview 312 uses a separate control with the same calculation in memory and a second independent check. No file access, escalation or installs. This removes the requirement to write outside the project. The two exercises measure different work. Neither is a standalone CLI baseline or evidence of a general speed ranking.

The earlier [Windows direct and integrated baseline](2026-12-14-t492-native-ninfer.md) compared matched reads through two installed CLIs. The five-runner trials below use the normal Kotel routing path. They do not replace that baseline. No permanent limit, reasoning level or recovery setting was changed.

### Windows preview 311

| Runner | Task state | Proof | Worker ms | Observed ms | Requests | Input | Cached | Output | Tool errors |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| kotel | done | yes | 35718 | 42949 | 8 | 26520 | 22727 | 10530 | 3 |
| opencode | failed | no | 27270 | 29269 | 2 | 23755 | 15728 | 8213 | 1 |
| qwen-code | done | yes | 38498 | 42695 | 5 | 77140 | 65831 | 8988 | 0 |
| pi | done | yes | 23300 | 26523 | 5 | 43841 | 39650 | 7082 | 1 |
| codex-cli | done | no | 25780 | 30580 | 6 | 104159 | 90896 | 6185 | 5 |

### Windows preview 312

| Runner | Task state | Proof | Worker ms | Observed ms | Requests | Input | Cached | Output | Tool errors |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| kotel | done | yes | 12584 | 16265 | 5 | 15729 | 12068 | 3767 | 2 |
| opencode | done | yes | 40948 | 43386 | 4 | 65424 | 57218 | 12512 | 0 |
| qwen-code | done | yes | 35220 | 39101 | 3 | 45302 | 35982 | 10103 | 0 |
| pi | done | yes | 14520 | 18824 | 5 | 31005 | 26864 | 4316 | 1 |
| codex-cli | done | no | 20506 | 23255 | 2 | 30207 | 17357 | 4964 | 1 |

Kotel finished the second exercise with two recovered errors. Pi encountered one. OpenCode and Qwen Code returned correct proofs without reported tool errors. The second Codex CLI trial stopped at its first denied command, including when no project read or write was requested. Its report was delivered. It did not solve the exercise. This is the local-model CLI runner, separate from the signed-in cloud agent. Preserve Windows isolation and collect the precise reason on the target before attributing it to an account or the model.

## Benchmark controls

A separate acceptance store per model. One GSM8K case and one BFCL case per runner. The Mac ran the five harnesses for both controls. The local model was Qwen 3 4B on llama.cpp with a 40,960-token window. The paired endpoint was PC-1 Qwen 4 on NInfer. The two controls use different models and machines. No causal speed comparison between the two is warranted.

The MacBook result was 7/10, with a wrong answer, invalid submission and extra call on BFCL. All ten paired answers passed. No trial timed out. Reopened copies of both databases retained scores, verification notes, token counts, steps, worker times, elapsed times, suite spans and overall elapsed times. No ordinary benchmark history was overwritten. The old missing submission at the build 278 deadline cannot be reconstructed from these exercises. The intermittent task-list HTTP 400 also remains unconfirmed here.

### MacBook inference

Total 427526 ms. GSM8K 203813 ms. BFCL 223692 ms.

| Runner | Suite | Status | Score | Worker ms | Elapsed ms | Steps | Input | Output | Check |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| kotel | gsm8k | passed | 100 | 35831 | 35832 | 1 | 483 | 900 | 1/1 checks |
| kotel | bfcl | passed | 100 | 28955 | 28956 | 2 | 1564 | 683 | 1/1 checks |
| opencode | gsm8k | passed | 100 | 32872 | 32873 | 2 | 3974 | 574 | 1/1 checks |
| opencode | bfcl | passed | 100 | 56115 | 56116 | 3 | 7376 | 1112 | 1/1 checks |
| qwen-code | gsm8k | passed | 100 | 43136 | 43136 | 2 | 8208 | 614 | 1/1 checks |
| qwen-code | bfcl | failed | 0 | 31334 | 31334 | 2 | 8725 | 604 | 0/1 checks |
| pi | gsm8k | passed | 100 | 24626 | 24627 | 2 | 4852 | 386 | 1/1 checks |
| pi | bfcl | failed | 0 | 40975 | 40976 | 4 | 12131 | 774 | invalid answer.json |
| codex-cli | gsm8k | passed | 100 | 67342 | 67343 | 2 | 13166 | 604 | 1/1 checks |
| codex-cli | bfcl | failed | 0 | 66304 | 66308 | 2 | 13833 | 850 | 2/1 calls |

### PC-1 inference

Total 43798 ms. GSM8K 23255 ms. BFCL 20523 ms.

| Runner | Suite | Status | Score | Worker ms | Elapsed ms | Steps | Input | Output | Check |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| kotel | gsm8k | passed | 100 | 2155 | 2156 | 1 | 507 | 88 | 1/1 checks |
| kotel | bfcl | passed | 100 | 1982 | 1982 | 1 | 780 | 151 | 1/1 checks |
| opencode | gsm8k | passed | 100 | 3775 | 3775 | 2 | 3598 | 185 | 1/1 checks |
| opencode | bfcl | passed | 100 | 3597 | 3598 | 2 | 4120 | 127 | 1/1 checks |
| qwen-code | gsm8k | passed | 100 | 5098 | 5098 | 2 | 7932 | 217 | 1/1 checks |
| qwen-code | bfcl | passed | 100 | 4874 | 4874 | 2 | 8504 | 228 | 1/1 checks |
| pi | gsm8k | passed | 100 | 3917 | 3918 | 2 | 4615 | 106 | 1/1 checks |
| pi | bfcl | passed | 100 | 4167 | 4167 | 2 | 5216 | 159 | 1/1 checks |
| codex-cli | gsm8k | passed | 100 | 8305 | 8306 | 2 | 19637 | 438 | 1/1 checks |
| codex-cli | bfcl | passed | 100 | 5899 | 5899 | 2 | 19972 | 220 | 1/1 checks |

## Transfer latency and recovery

- Preview 311 Windows build 27.785 s, macOS build 125.61 s, Mac handover 4.078 s, Windows delivery to confirmation 317.85 s and NInfer load acknowledgement 14.904 s. A private build of preview 310 took 55.448 s on Windows and 98.10 s on macOS and was not installed. The first 311 delivery gave 98 status samples about three seconds apart. Six consecutive samples showed the Mac service could not reach the broker. PC-1 had no sampled reconnect flag. Maximum peer age was 41 s. Four other tasks stayed active.
- Preview 312 Windows build 37.017 s, macOS build 94.67 s, Mac handover 4.568 s, Windows delivery to confirmation 335.26 s and NInfer load acknowledgement 14.892 s. An earlier 0.070 s preflight stopped before sending because the stored roster was stale. The second delivery gave 108 samples. All six peers remained visible. No sampled broker outage or PC-1 reconnect. Maximum peer age was 23 s. Local roster reads took median 3 ms, maximum 555 ms. These are local control readings. No link was deliberately interrupted.
- Both handovers retained the Mac reservation digest. PC-1 accepted both signed updates through the app. The new roster initially supplied three harness names, then all five through the capability response. The coordinator's model inventory returned all five names on each of the three endpoints, both llama.cpp placements and all three context sizes. NInfer reports engine-controlled placement.
- Before the scheduling change, the version call took 1.341 s idle and 13.291 s during transfer. A second call did not confirm within 20.239 s. The record appeared later. With the scheduling change, idle was 1.550 s. The first loaded sample still missed the 20 s response window. Two fresh instrumented calls left the sending queue by 1.981 and 1.989 s with 11 chunks still pending. Their replies reached local storage by 12.811 and 17.981 s. End-to-end calls took 13.000 and 18.101 s. Sampling interval was about 100 ms. These results show progress through the sender but cannot establish a reduction in end-to-end tail latency. Instrument broker receipt, worker pickup and reply on a common timeline before changing more scheduling. Computer clocks differed, so measurements use one monotonic clock.
- Cancellation during transfer, interruption, startup stalls, rollback and recovery were exercised with automated fixtures. The design for a [separately enrolled recovery service](2026-12-14-t499-recovery.md) remains a proposal. No service installed, forced rollback or reboot. Real Windows window version, cross-membership Team use, a forced disconnect during transfer and full upgrade and rollback with old profiles on every OS remain open.

## Report attachment control

The Mac worker used PC-1 inference through NInfer in a fresh disposable project per runner. The exercise ran a Python script that generated a random receipt and a PNG. Each report supplied the exact receipt and a single matching image path to the report sink. This verifies the worker and attachment selection. The test double does not exercise a receiving Windows window, delivery of a large attachment or the original production project.

| Runner | Worker s | Including test launch s | Requests | Input | Output | Receipt and image |
| --- | --- | --- | --- | --- | --- | --- |
| Kotel | 5.140 | 7.727 | 3 | 5528 | 342 | Pass |
| OpenCode | 11.181 | 12.329 | 4 | 63329 | 246 | Pass |
| Qwen Code | 14.164 | 15.329 | 6 | 54772 | 822 | Pass |
| Pi | 7.066 | 8.249 | 3 | 6901 | 143 | Pass |
| Codex CLI | 8.967 | 10.233 | 3 | 28956 | 335 | Pass |

Reopened all ten Windows task feeds from the Mac in 0.147 s including test launch. State, worker time, request counts, step records, input, cached input, output, capacity and tool event descriptions matched the captured results. Test coverage includes one model request followed by three same-type tool results and a later command error below one millisecond. Chromium and WebKit verified the rendering before and after reloading.

## Scheduler repair with PC-1 inference

These runs used MacBook tools and the same paired Qwen 4 NInfer endpoint with 262,144 tokens of capacity. Each started with a new copy of the two-file scheduler exercise, two visible failures and six hidden checks. The Mac equivalent of the Windows check command was `node check.cjs`. The fixture checked integrity independently after the run. It requested a 32-step budget and allowed 175 s per attempt. No follow-up instructions. Times cover the runner only. All seven attempts returned normally and retained the grading files. Input includes cached tokens. Peak is the largest reported context observation.

| Runner and task profile | Checks | ms | Steps | Input | Cached | Output | Peak |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Kotel, isolated | 8/8 | 17404 | 7 | 15814 | 12358 | 2470 | 3897 |
| Pi, isolated | 8/8 | 45871 | 21 | 128017 | 124885 | 4660 | 9820 |
| OpenCode, isolated | 8/8 | 52013 | 14 | 180238 | 175468 | 8104 | 18028 |
| Codex CLI, isolated | 8/8 | 92993 | 16 | 270119 | 264923 | 10395 | 23256 |
| Qwen Code, isolated | 4/8 | 159703 | 23 | 524085 | 453715 | 33472 | 46939 |
| Qwen Code, supervised | 8/8 | 43462 | 10 | 133541 | 124914 | 7927 | 17825 |
| Qwen Code, supervised with fewer tools | 8/8 | 56658 | 7 | 127945 | 116065 | 11743 | 23617 |

Kotel saw the failing check and ran two successful checks after editing. This run required no extra reasoning loop. None of these tasks established a need to increase the window or change the owner's step limit.

The isolated test omitted a task reader and report sink. This matters for Qwen Code because its normal supervised project command explicitly allows the shell. Exclude the isolated Qwen Code result from comparisons with normal chat. Two fresh controls supplied the supervised owner task through a disposable sink. The last run also excluded agent, tool discovery, skill, web and messaging tools in a test-only build. Fewer steps did not reduce elapsed time in this pair. Single attempts cannot isolate the effect of an individual tool or establish a general ranking.

D-471 adds a fixture-only reader for future supervised external trials under the private build tag. It rejects nested reports and questions. The change was tested separately after preview 312 and is outside the normal client build. The two live supervised tests used an isolated test sink. No real project permissions were changed.

## Verification

- Paired selection tests 5.079 s, vet 1.643 s and focused race tests 22.996 s. Composer checks on Chromium and WebKit took 5.007 s and 10.412 s after resetting the mock selection. Initial attempts took 3.101 s and 6.196 s.
- Queue regression reproduced in 6.332 s and passed after the change in 18.291 s with race detection. Compatibility race checks took 10.222 s. Cross-platform build checks took 130.41 s and 90.25 s.
- Recovery tests took 75.09 s with two socket setup errors under a long macOS temporary path. The affected supervisor checks passed with the short temporary path used by the project in 49.151 s. These included shutdown during stalled startup in 2.47 s, stream resume in 3.18 s and cancellation across projects.
- Grading fixtures took 2.883 s. The new repeated-tool and error replay checks passed on Chromium in 5.238 s and WebKit in 6.503 s after correcting the test browser path and a case-sensitive text assertion.
- Scheduler grader preflight 0.693 s. Test builds 3.723 s, 2.154 s and 3.292 s. Private-tag focused race tests 4.232 s, vet 1.475 s, complete local runner race tests 10.122 s and Windows test cross-compilation 0.853 s.
- Both full project checks passed. Preview 311 took 26 min 14.41 s and the preview 312 branch took 23 min 45.57 s. The default check excludes the private tag tested separately above.
