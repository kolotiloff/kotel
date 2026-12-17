# T-510 — Coordinator delivery and temporary directory cleanup

## Conditions

Same [private setup](2026-12-16-t510-mixed-checks.md#acceptance-setup) as the preceding tests, with readable task briefs on both sides. Source baseline 29b8ac22. The host ran the harnesses on macOS and used the paired Windows model, context 262144. Both installed clients stayed on private 341. Independent workspaces per run, no retries. Checked availability before each attempt. Some tests overlapped native checks. Elapsed time includes failed attempts and excludes the outer grader. Input counts include cached tokens. Each project had one attempt per variant. Use the results to diagnose specific failures, not to infer general parity.

Each project required repairing two Python modules and keeping the supplied test intact. The independent checker used 220 examples per project, including empty inputs, input preservation, one delegation to the logic module, type checks and compact Unicode JSON. Positive and negative controls preceded each series. It also checked the final set of files. The final report was composed by the application, including visible optional fields. The delivery score required one report and a successful driver exit. The check for additional files covers the final state only.

## Two private report experiments

Eight fresh projects alternated requests for exact answers with requests to name both changed files and the supplied test. The experiment described the visible lines added by optional fields. It did not change which fields the model could send. The reference used its original CLI configuration here. Each time cell below gives total elapsed milliseconds and model calls.

| Result | Baseline | Experiment A | Reference |
| --- | ---: | ---: | ---: |
| Correct implementations | 8/8 | 8/8 | 8/8 |
| Exact replies | 0/4 | 2/4 | 4/4 |
| Named files and test | 4/4 | 4/4 | 4/4 |
| Full passes | 4/8 | 6/8 | 8/8 |
| Elapsed / calls | 137725 / 72 | 124489 / 68 | 134045 / 44 |
| Total tokens | 312433 | 250834 | 497697 |
| Generated tokens | 23671 | 19890 | 17359 |

The tasks covered first maximum positions, contiguous runs, last occurrences, per-key differences, negative crossings, frequency ties, running records and second distinct values. The baseline produced the requested main text on all four exact cases, then added visible fields. Experiment A still added fields to a JSON answer. On the running-records task it returned the correct word directly without calling the report tool. This exposed a separate delivery issue.

A single slow baseline task accounted for much of the timing difference. It used 22 calls on negative crossings. Experiment A used eight on that task but needed 15 for per-key differences vs six originally. Across all eight, generation requests containing a failed command accounted for about 34 and 30 seconds respectively. This includes time spent generating the check itself.

Experiment B reworded the tool description, retaining the existing complete-answer instruction. Eight different projects covered spans, repeated values, returns to zero, nearest repetitions, local peaks, grouped reversal, balanced keys and per-key scaling. Four asked for an exact reply. Four explicitly required both paths in the files field and the test name in the tests field. This second comparison used only the built-in worker because the field names are specific to its tool.

| Result | Baseline | Experiment B |
| --- | ---: | ---: |
| Correct implementations | 8/8 | 8/8 |
| Exact replies | 0/4 | 1/4 |
| Explicit files and tests | 4/4 | 4/4 |
| Full passes | 4/8 | 5/8 |
| Elapsed / calls | 108299 / 61 | 175810 / 91 |
| Total tokens | 199009 | 406183 |
| Generated tokens | 16201 | 29066 |

Both experiments remain private. The second was slower and neither produced reliable answer-only delivery. All eight baseline main text fields across the two series were correct on exact requests. All eight complete reports had extra lines. Test the report contract through composition. Do not discard fields based on keywords.

## Disposable CLI profile

D-523 follows the [temporary cleanup failure](2026-12-16-t510-worker-input.md#four-fresh-projects-with-readable-operators). A process sampler tracked descendants of the private driver only. All five monitored reference launches started HTTPS Git helpers. In two cases a Git process was reparented and remained visible for about 33 and 40 seconds after the CLI exited. No process was signalled. This establishes a background activity problem, not its CPU cost.

Four isolated startup controls used empty profiles and a loopback server with a fixed response. The default configuration and disabling only the remote plugin option both left plugin clones. With plugin support disabled, both by itself and in combination with the remote option, no such directory appeared. The mock server observed the same advertised tool names in all four requests. The installed CLI reported the plugin feature as stable. The adapter now passes `features.plugins=false` only to the ephemeral local-model CLI. This profile deliberately has no user-installed plugins. The choice also precludes plugins in this disposable session. Cloud credentials and saved settings are outside this change.

Three additional isolated shell trials wrote and read a marker using the installed CLI. A further three ran through the changed Go adapter with a scripted Responses endpoint. All six returned the expected answer and marker. Each adapter trial used two model requests and left no disposable harness directory. These checks verify tool execution and cleanup on the tested macOS host. Other platforms still need live confirmation.

## Direct answers and coordinator delivery

D-524 covers a narrow case. The supervisor accepts plain replies in ordinary owner chat. A coordinator task needs a report or a question. When a built-in worker gives a plain nonempty final reply without a prior delivery attempt, it now gets one reminder if the step budget permits and ordinary review has no outstanding request. It can still report or ask. Kotel does not copy that draft to the report, spend an extra step on ordinary successes or restart an uncertain operation. The supervisor still verifies delivery independently.

A private fixture used a fresh database and a bound test receipt. A scripted model replied in plain text and was prepared to call the report tool on a reminder. Before the change the run failed with no disposition after one model call. After the change it finished with one explicit report after two calls. The store rejected subsequent use of the closed receipt in both cases. Additional regression tests cover a repeated plain reply, the last allowed step, an uncertain submission, preservation of requested fields and the unchanged owner, messenger and benchmark paths.

Eight controlled continuations used a scripted correct plain reply followed by one real model turn with the reminder. All eight delivered one report each. Seven preserved the exact answer. The remaining JSON object had an extra space after the colon, so the strict check failed. The runs took 7216 ms together, excluding model discovery. These are recovery tests with the answer already present. They do not measure first-attempt correctness. One earlier fixture used the configured model identifier instead of looking up the runtime identifier and received HTTP 404 before generation. The private driver was corrected and the failed input was retired without retry.

## Four fresh projects on the changed source

Both D-523 and D-524 were in the tested tree. Both report description experiments were excluded. Model and host setup were unchanged. Each time cell gives elapsed milliseconds and model calls.

| Project | Built-in | Reference |
| --- | ---: | ---: |
| ISO week totals | 25482 / 12 | 23331 / 6 |
| Normalize virtual asset paths | 8886 / 6 | 44574 / 16 |
| Convert milliseconds to frames, ties to even | 24852 / 8 | 23986 / 6 |
| Merge timeline coverage per track | 16057 / 10 | 19561 / 6 |
| Total | 75277 / 36 | 111452 / 34 |
| Total tokens | 141012 | 449112 |
| Generated tokens | 13804 | 18351 |
| Original functional passes | 4/4 | 4/4 |
| Full passes, original checks | 2/4 | 4/4 |
| Full passes, including added checks | 2/4 | 3/4 |

All eight attempts delivered a report. The built-in path produced both requested single words correctly, then added unrequested visible lines to both. Generation requests containing failing commands took 15532 ms in total. The reference was faster on the two tasks requiring file names and test results. The asset path task accounts for almost the entire elapsed difference. Treat the full passes and timing separately.

After the original grading, both implementations received the same 697 extra inputs. These covered years 0001 through 9999 near calendar boundaries (48 examples), rounding large signed values (15), unusual path components (9) and all pairs of small intervals with endpoints from −2 through 2 (625). The built-in implementations passed all 697. The reference formatted early years without leading zeros on 23 dates. For example, the requested four-digit year was missing from the week for 0001-01-01. The dashboard totals above retain the original result and show the stricter result separately.

All four reference trials ran the CLI with the new setting. No Git network helpers were observed by the sampler, and no disposable harness home remained in any of the four private temporary roots. Sampling cannot rule out processes between observations. The driver recorded the final files and reports for both arms, but did not capture every shell command from the reference.

## Answer-only tool experiment

A private replay used 12 baseline histories from experiments A and B. Four histories with earlier report drafts were excluded. For each remaining history, the model saw the messages before the report and proposed a single response under each of two tool menus. No tools ran. The ordinary menu passed 7/12 checks (0/5 exact, 4/4 named files, 3/3 explicit fields). Adding a text-only `report_answer` choice and instructions for using it passed 11/12 (4/5 exact, 4/4 named files, 3/3 explicit fields). The two menus consumed 2709 and 3098 generated tokens respectively.

Four fresh projects then tested actual delivery. They covered unique keys, the last minimum position, sign changes and ranking. Both variants resolved the runtime identifier before timing, so compare times only within this pilot. The experimental adapter accepted just one `text` key on the new path. It translated that call to `report` before parsing, retaining validation, permission checks and review. This also meant that subsequent history showed the ordinary tool name.

| Pilot | Ordinary | Experimental |
| --- | ---: | ---: |
| Correct implementations | 4/4 | 4/4 |
| Explicit fields | 2/2 | 2/2 |
| Exact replies | 0/2 | 0/2 |
| Elapsed / calls | 54959 / 33 | 62735 / 34 |

Both experimental exact replies initially used the new tool with the correct text. Review withheld both drafts after failed verification. One worker ran another check and the other immediately revised the report. Both sent extra fields. This does not explain every format failure. Both built-in exact cases in the preceding four-project comparison already had extra fields in their first drafts.

Keep this candidate private. Test whether preserving the original selection in history or reminding the worker of the requested format after review helps. Keep verification active, preserve requested fields and require explicit delivery. Also check the independence of generated tests and the cost of failed commands.

## Checks and limitations

The new tests failed on the former behavior. Focused local tests passed, including repeated delivery checks, CLI arguments on all three platforms and external adapter execution. Local agent test binaries compiled for Linux and Windows on amd64 and macOS on arm64 and amd64. The full native macOS check passed, including race tests (12 min 43 s). No update was installed or published.
