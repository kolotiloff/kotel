# T-585 · Waiting after answers and continuations

The coordinator now gets a short reminder on successful `answer` and `continue_task` acknowledgments when it has already received the full guidance for its current waiting mode. Either operation can be the first to deliver the full instructions on a new connection or after a mode change. A successful wait, launch or full task listing can also supply them. An error, failed response write or abbreviated task listing cannot establish that the full instructions arrived. The first wait and first launch retain their existing full guides.

Each acknowledgment includes a safe task-event cursor and either a concrete background watch command or an active `wait` call with its arguments. A supported client can arm the returned watch directly. A client without a background wake can keep its current turn open and wait. A continuation can still produce an executor refusal.

## Delivery on the isolated pair

Baseline `e9caf45a` and the candidate used the same two linked loopback Kotel supervisors, isolated stores, real coordinator and worker MCP servers and scripted worker CLIs. No working computer or provider account took part.

- Six remote workers asked a question. The coordinator answered each one, started the background watcher and received the six expected reports, once each. It continued the same six tasks, armed the next watcher and received six distinct follow-up reports. Both watcher processes notified the private test receiver. The cursor advanced from 30 to 42 and then to 54. The next wait was empty on both builds.
- On the baseline the watcher needed its cursor filled in from the previous wait. On the candidate the coordinator executed the command from the last acknowledgment in each group. In a separate interleaved run one worker reported before the remaining five acknowledgments in each group. Both commands still retrieved all six reports.
- On a client without a background wake, both acknowledgments gave an active wait with the correct cursor, 30-second timeout and owner check. Each long poll was started before the scripted worker was released and returned its expected report about 0.6 seconds later. The final poll was empty.
- Regression checks also covered a fresh coordinator following an existing task, a later task listing that already includes its report and an idempotent retry of the same operation. In both operations the acknowledgment retained the safe cursor. A concurrent wait that advances the cursor suppresses an obsolete unread-event suggestion.

## Input measured before and after

With the original test paths, each repeated `waiting` field went from 1,228 to 94 bytes. Counting the complete acknowledgment, including its cursor and executable command, each answer went from 361 to 183 reference tokens and each continuation from 365 to 187. Matching directory names and incidental IDs across builds gave 285 → 107 and 289 → 111, respectively. All twelve replies saved 178 tokens each either way.

The actual MCP replies were inserted into matched coordinator conversations. The same local SmolLM2-135M-Instruct engine (llama.cpp b13146) processed each six-action sequence with a cold first request, one cache slot reused throughout and one generated token per request. The wait events were held identical across versions. The following counts cover the matched six-request sequences after the full guide had been delivered.

| Six acknowledgments | Fresh input before → after | Cached input before → after |
|---|---:|---:|
| Answers | 3,247 → 2,179 | 10,280 → 7,610 |
| Continuations | 2,951 → 1,883 | 9,040 → 6,370 |
| **Both sequences** | **6,198 → 4,062** | **19,320 → 13,980** |

Together the twelve actions saved 2,136 fresh input tokens and 5,340 cache-read tokens. Including one further request that receives the six reports in each sequence kept the same fresh saving and raised the combined cache-read saving to 7,476. These are local replay counters for the recorded workload. Hosted billing and autonomous tool selection were outside this check.
