# T-585 · Built-in worker startup instructions

A new coordinator-assigned built-in worker receives the report fields, attachment rules, inbox schedule, addressing rules and read receipts in its existing tool definitions. Its startup instructions retain the decisions that span tools: when to pause or finish, when to use a result-only report after editing, when coordination merits a message, and how to disclose unresolved failures. A running session retains its journaled instructions.

## Same task before and after

Baseline `4cf032ec` and the candidate used the same two linked loopback Kotel supervisors with isolated stores. A coordinator assigned one worker and then six simultaneous workers. Each task had a different file marker. A scripted model endpoint selected `read_file`, `check_task_notes` and `report`. The real worker executed the calls and reported the value returned by the file read. For both builds the originating coordinator recorded all seven exact reports, once each, on the matching tasks. The idle observation produced zero model requests.

The system message went from 4,439 to 3,597 UTF-8 bytes and from **887 to 718 reference tokens** (19.1% fewer tokens in the instruction). The 13 tool definitions were byte-identical at 7,157 bytes and 1,679 reference tokens. Across the 21 matched requests, only the system message differed after normalizing the task identifiers and project paths.

| Three requests per worker | Fresh input before → after | Cached input before → after | Total before → after |
|---|---:|---:|---:|
| One worker | 3,091 → 2,922 | 5,991 → 5,653 | 9,082 → 8,575 |
| Six workers | 18,546 → 17,532 | 35,946 → 33,918 | 54,492 → 51,450 |

The local llama.cpp meter replayed the captured requests with a tool-aware template and the SmolLM2-135M-Instruct tokenizer. Each worker used one cold slot at startup and reused it for two later calls. The meter generated one token per request. In this workload each worker saved 169 fresh input tokens at startup and 338 cache reads across the later calls. These counters do not measure hosted billing.

## Independent tool selection

On each build a fresh, independent agent from the development session received the model-facing messages and tools from the read-only paired worker. A local bridge passed through its tool choices and arguments. Only test paths and identifiers were anonymized. Neither agent saw the other run, the expected tool sequence or the random file contents in advance. The assignment asked for the exact contents of a file.

Both agents independently chose the same sequence: check the project chat inbox, read the file, check task notes, submit the exact result via `report_answer`. On each build Kotel executed all four calls and the originating coordinator recorded one report with the exact marker on the correct task. This exercised independent decisions through a test bridge; hosted CLI acceptance remains deferred.

A separate direct trial with the installed SmolLM2 model did not complete on either build. Its default template omitted all tool descriptions. With a tool-aware template the model reached its 160-token output limit repeating task text on both builds. It issued zero tool calls and delivered zero reports. The cold input in this read-only trial fell from 2,493 to 2,326 tokens.

The full race suites for the local agent and adapters passed. Repository formatting, module verification, static analysis and the focused prompt regression checks also passed.
