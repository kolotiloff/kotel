# T-585 · Model input with one and six workers

On revision `a5a12308`, an idle worker sent no model requests. Six workers doing the same three-step assignment each sent almost exactly six times the input of one. The coordinator received six reports in one wake when they were ready together.

## Worker traffic on the paired computers

| State | Workers | Model requests | Input tokens | First seen in each session | Previously sent in that session | Request body bytes |
|---|---:|---:|---:|---:|---:|---:|
| Idle after completion, 10 seconds | 1 | 0 | 0 | 0 | 0 | 0 |
| Idle after completion, 10 seconds | 6 | 0 | 0 | 0 | 0 | 0 |
| Working | 1 | 3 | 8,364 | 2,830 | 5,534 | 37,911 |
| Working | 6 | 18 | 50,181 | 16,979 | 33,202 | 227,466 |

Both scenarios used the same two loopback Kotel peers and the built-in worker. Each project-side session read the same small file, checked for task notes and submitted the expected marker in its report. The host-side model endpoint supplied the same scripted tool choices. The six tasks ran concurrently: all six made their first request before any made its last. The origin received exactly one report per task.

The same live pair then exchanged 49 rounds of network updates in each 10-second idle window. A separate control kept tasks open by having each worker ask its coordinator a question. All one or six tasks remained in `waiting_coordinator` across a further 10 seconds, with zero new worker model requests.

The counts use the [same reference tokenizer as the startup audit](2026-12-29-t585-startup-context.md) on the actual HTTP request contents. Content includes message text, assistant tool calls and the complete tool catalog. Request body bytes additionally include the JSON envelope. The first request of the one-worker run carried 2,737 reference tokens, followed by 2,797 and 2,830. Every subsequent request retained the previous message history and tool catalog. Across the six workers, the small difference between per-task totals (8,361–8,367) came from generated identifiers.

The system instructions (887 tokens) and catalog (1,679 tokens) together accounted for 92% of all input on this short assignment, including their first appearance. In the one-worker run, 66% of input had already appeared within the same session. These percentages overlap. The scripted replies contained 30 tokens of tool names and arguments for one worker and 180 for six; with the full tool-call JSON these measured 103 and 618 respectively.

## Cache replay on the test model

To check actual cache usage, the local SmolLM2-135M-Instruct engine (llama.cpp b13146) consumed all 21 captured requests a second time. Each worker had a dedicated slot with a cold cache on its first call and the same slot for later calls. The engine rotated through the workers in turn order. It produced one token per request solely to obtain its usage counters. The replay always used the captured task history from the paired worker run.

| Local engine counter | One worker | Six workers |
|---|---:|---:|
| Full prompt tokens | 9,161 | 54,963 |
| Processed fresh | 3,114 | 18,683 |
| Read from the slot cache | 6,047 | 36,280 |
| Cache share | 66.0% | 66.0% |

These counters include the local engine's chat formatting. A tool-aware ChatML template serialized the full catalog before message history and retained the tool calls and result IDs. For each request, the rendered catalog, message contents, tool arguments and IDs were checked against the capture before inference. Every cold slot reported zero cached tokens on its first call. These results describe local replay with a stable slot per session. A hosted provider's templates, cache retention and billing require a separate authenticated run.

## Coordinator traffic

A separate run used the external coordinator MCP, real background watcher and a local test receiver in place of its Codex client. The coordinator started tasks on the other peer and received all matching reports. The table counts only the Kotel content handed to that client. The client's full model prompt and its provider usage were outside the capture.

| Content after setup | One task | Six tasks |
|---|---:|---:|
| Dispatch acknowledgments | 368 | 2,321 |
| One wake and the `wait` result with all reports | 468 | 904 |
| **Total reference tokens** | **836** | **3,225** |

The ten-second idle watch after completion produced zero wake notifications and zero MCP calls in both cases. An explicit subsequent check confirmed that no reports were delivered twice. The measured wake count depends on when reports arrive. The cold-start instructions, catalog and initial cursor lookup are excluded from the table. In a separate active-wait control on the paired fixture, the coordinator explicitly called two empty one-second waits. Their replies contained 209 and 51 tokens respectively.

Each of the six `start_task` acknowledgments included the same waiting instructions. Counting the recorded messages with that field retained only in the first acknowledgment reduces their aggregate size from 2,321 to 696 reference tokens. The **1,625-token difference** identifies a candidate for the next change. The effect of retaining a short reminder and an up-to-date watch command needs a separate measurement.
