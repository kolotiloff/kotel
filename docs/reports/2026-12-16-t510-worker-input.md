# T-510 — Operator fidelity, repeat detection and fresh project checks

## Two fixes

**D-521.** A reminder on a second identical tool call was appended to the observed output. It changed the failure signature and the stored command evidence. In a scripted regression two identical commands followed by one with different input returned the same error three times. The old runner made a fourth request and accepted the scripted fallback as a successful answer. The updated runner stops at the existing three-turn error cutoff. On three equal successful results the progress reminder is visible again. The model still sees the duplicate warning on the second call. No commands are replayed. The test checks both raw journal entries and model feedback.

An offline inspection found the exact warning suffix in 16 of 1159 command results from 232 earlier synthetic runs, including four errors across the sample. Thirteen runs had at least one annotated result. This counts altered records, not demonstrated loop failures. Existing journals were left unchanged.

**D-522.** The local worker serialized the task brief using JSON's default HTML escaping. The model had to interpret strings such as `0 < x-y <= k` written as `0 \u003c x-y \u003c= k`. This is valid JSON, but the inner task brief is text inside the model request. Keep operators and ampersands readable at the source. Use the JSON encoder for quotes, newlines and backslashes. Leave the surrounding protocol, GUI, authorization and task content unchanged. This affects workers that use the local task sink, including external harnesses and explicit brief refreshes. A first owner message already separated from its envelope does not need this fix.

## Conditions

Same paired [private setup and timing rules](2026-12-16-t510-mixed-checks.md#acceptance-setup). One attempt per variant per input. The macOS worker used a paired Windows inference endpoint, context 262144, background clients on private 341. Source baseline d172bb69. The private driver supplied the same three project files and kept its own ordered event log. Separate directories for every attempt. Order varied. The deadline was 210 seconds with up to 30 model turns for each built-in project trial. Some runs overlapped native tests. No installation or release. These single observations do not establish a general speed advantage.

## Eight projects before the serialization change

The first four projects used the baseline. The last four included D-521 on both built-in paths. The experimental version also encouraged in-memory verification and showing input, expected and actual values on mismatch. It was **not** adopted. In the table each cell gives milliseconds and model calls. Times include misses. Total tokens include cached input.

| Project | Standard | Experimental | Reference |
| --- | ---: | ---: | ---: |
| Zero-sum index pairs in full windows | 21814 / 7 | 28305 / 7 | 34419 / 7 |
| Odd-sum suffix counts | 19281 / 7 | 20795 / 6 | 34071 / 5 |
| Weighted partial and full windows | 45616 / 13 | 25162 / 7 | 18886 / 4 |
| Nearest same-key opposite sign | 63769 / 16 | 23433 / 9 | 22623 / 6 |
| Round transactions and group by account | 15388 / 7 | 15319 / 8 | 19641 / 5 |
| Group timestamps by UTC date | 24861 / 11 | 10887 / 6 | 27217 / 8 |
| Semicolon CSV with embedded newlines | 17863 / 9 | 15617 / 9 | 22596 / 7 |
| Normalize names and retain first spelling | 54985 / 25 | 44080 / 19 | 16911 / 5 |
| Total | 263577 / 95 | 183598 / 71 | 196364 / 47 |
| Total tokens | 494871 | 298395 | 601186 |
| Generated tokens | 57387 | 36283 | 35841 |
| Original functional passes | 7/8 | 7/8 | 8/8 |
| Original full passes | 5/8 | 5/8 | 8/8 |
| Including additional precision case | 4/8 | 4/8 | 7/8 |

- The first four tasks used 402 examples each, invalid inputs, unchanged inputs, delegation, large cases and exhaustive small sequences. Both built-in implementations excluded the exact distance k. Each missed 7224 of 37324 small cases. Two rows with the same key and values +1 and −1 at k=1 suffice. The standard run exhausted its duplicate-error allowance. The alternative returned an incorrect report. The reference passed. On the other three tasks every implementation passed 13120 short cases per task.
- The four import projects each used 218 cases including empty data, a check for exactly one delegation and exact compact JSON. Both built-in versions added visible metadata to two requested one-word reports despite correct text fields. The extra precision check after grading used a 30-digit amount. Every implementation failed it. The original and stricter grades are both shown to keep the change in test coverage explicit.
- The four common successes under the stricter checks took 104574, 89879 and 109972 ms respectively. The time improvement on the first set was concentrated in two tasks, including a failure. On the import projects the experimental reminder increased nonzero command results from 8 to 12. The standard path also had eight zero exits containing earlier tracebacks on the normalization task. Do not infer that every check succeeded from a zero exit alone.
- Neither built-in version wrote extra project files in this set. Intermediate shell activity was not equally observable for the reference. The final project comparison checks the supplied test, the workspace contents and delivery separately from algorithm correctness.

## Isolating the task representation

The distance error motivated a separate paired probe. Twelve new English and Russian rules included two-sided inequalities, shifts, masks, exact boundaries and logical conjunction. Each first response proposed a function in a new file. No proposed tool ran. A separate isolated checker evaluated each proposed function over 845 input triples and compared exact boolean results against independently written rules. Positive and inverted controls were checked first.

| Representation | Correct functions | Input tokens | Generated tokens | Generation requests, ms |
| --- | ---: | ---: | ---: | ---: |
| HTML escapes | 8/12 | 24541 | 2643 | 17018 |
| Readable operators | 12/12 | 24353 | 2107 | 15195 |

Only the serialization of the inner JSON brief differed between these arms. The original first response changed a non-strict upper bound into a strict one. The readable version preserved it. This establishes a difference on these inputs, not the cause of every earlier failure.

## Report formatting remains open

Twelve synthetic post-check histories were each evaluated with the original protocol and a version making the default summary conditional. Only the next proposed action was evaluated. No report was delivered. On eight exact responses, the main text was right 7/8 and 8/8 respectively, but **neither** version met the full contract on any of the eight. Extra metadata would have been visible. One baseline response proposed another read. Four separate controls explicitly requested structured fields. The baseline satisfied four and the alternative three. Reject the protocol change. Do not trim submitted fields or infer the user's intent from keywords.

A second set of twelve fresh histories changed only report tool descriptions to explain which fields add visible lines. All eight exact answers had correct main text in both arms. The full answer matched on 0/8 with standard descriptions and 8/8 with the new descriptions. In the four structured controls the standard version met 3/4 contracts and the new version met 2/4. The two remaining responses proposed another read. This measures the next action only. Keep this variant out of production pending full delivery checks, including requests for files and test results.

## Four fresh projects with readable operators

Both built-in arms used D-521. Only the second used D-522. The reference received the same readable brief as the second arm. None used the experimental verification or report instructions. Times in milliseconds cover the worker run up to delivery, excluding outer cleanup. Each cell also shows model calls.

| Project | Escaped | Readable | Reference |
| --- | ---: | ---: | ---: |
| Sum at distances `k <= i-j < 2*k` | 11860 / 6 | 17021 / 8 | 14355 / 4 |
| Latest matching key at distance at least k | 24455 / 10 | 21391 / 10 | 20574 / 5 |
| Latest reset within k using a two-bit mask | 33404 / 11 | 30798 / 11 | 25687 / 8 |
| Count opposite values within k | 30192 / 10 | 11486 / 5 | 26856 / 6 |
| Total | 99911 / 37 | 80696 / 34 | 87472 / 23 |
| Total tokens | 150955 | 136856 | 279892 |
| Generated tokens | 20850 | 14454 | 14088 |
| Correct projects with report observed | 4/4 | 4/4 | 4/4 |
| Including outer driver exit | 4/4 | 4/4 | 3/4 |

All twelve implementations passed 402 examples per project, invalid window checks, exhaustive short sequences (37324 per keyed implementation and 13120 per other implementation) and two 100000-row checks each. These included input preservation and independent controls. The first reference run produced one report and the expected files, then the outer driver failed to remove a nonempty temporary plugin directory. Keep the failed exit in the record. Subsequent runs retained scratch directories for inspection. No retry or change to grading.

The readable version was faster in total, but the reference was faster on three of four projects and made fewer requests overall. Both built-in arms logged six command failures. Investigate redundant checks and first-attempt command quality. Measure full delivery as well as the next action on new report formats. Track temporary plugin cleanup independently.

The six failures in the readable arm came from model-written inline checks (five assertions and one wrong input type). For example, one expected an output at index 2 for a two-element list and another passed nested lists to an integer mask. Their generation requests accounted for 20770 of 75343 ms of model time and 5308 of 14454 output tokens. Four failures were on the mask task. This is the cost of those requests, not a prediction of savings. Test whether comparing against a simple independent computation reduces false alarms without reducing coverage.

The last observed file creation in the temporary plugin tree was about 113 ms after worker metrics were written. The outer process had already recorded its exit code by then. This is consistent with concurrent writes during cleanup. The timestamps alone cannot identify the writer.

## Verification

Both new regressions failed before the corresponding fixes. Focused tests passed after each change. A separate private store fixture checked the refreshed brief through the task reader and rejection of an invalid receipt. Test binaries for both affected packages compiled for Linux and Windows on amd64 and for macOS on arm64 and amd64. Cross-compilation does not verify execution on other systems.

The final native macOS run of `bash scripts/check.sh` passed, including vet and uncached race tests (12 minutes 41 seconds).
