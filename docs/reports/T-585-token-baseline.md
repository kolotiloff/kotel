# T-585 · Worker chat and coordinator context baseline

Measured on 29 December 2026 at 388814ec, the main branch following the 1.0.60 release. The chat measurements used isolated stores and no model calls.

## Worker inbox and read receipts

Using the setup from TestProjectWorkerChat, open the Game project and register either one or six distinct local task runs. Call WorkerConversation with each run's own receipt once to register everyone. Then measure one inbox call per worker in each state below. For the busy case the coordinator posts one broadcast, “Please wait before editing the shared asset.” For the read case each worker acknowledges that sequence. Each worker saw exactly one unread message before acknowledgement and zero afterwards. Two fresh fixture repetitions returned the same sizes.

| Operation | Calls with 1 worker | Total bytes | Calls with 6 workers | Total bytes | Of those, people array |
| --- | ---: | ---: | ---: | ---: | ---: |
| Empty inbox | 1 | 675 | 6 | 9,810 | 9,066 |
| Inbox after broadcast | 1 | 1,039 | 6 | 11,994 | 9,066 |
| Acknowledge the message | 1 | 1,039 | 6 | 11,994 | — |
| Inbox after acknowledgement | 1 | 675 | 6 | 9,810 | 9,066 |

Sizes are UTF-8 bytes of the compact JSON result before MCP framing. The array measure includes its own brackets. Registration and setup calls are excluded. The six visible copies of one broadcast are intentional. The roster accounts for 92.4% of an empty six-worker round. The read operation also returns a full-sized result. The call counts describe the fixture schedule. They do not measure how frequently an autonomous worker chooses to check the chat.

## Offline response-size comparison

Re-serialized the measured results in memory. Keeping every inbox field except the already-known people array gave **114 bytes** for one empty inbox and **684 bytes** for six, versus 675 and 9,810 today. Six inboxes with the broadcast still carried all six copies of the post and used **2,868 bytes** versus 11,994. These figures exclude the cost of a roster-version field or a changed roster.

Each read response correctly confirmed sequence 1, zero unread and no additional page; it also included the previously returned post. Serializing only the three confirmation fields (`through`, `unread`, `more`) took **37 bytes** per acknowledgement, or **222 bytes** for six versus 11,994. This is a candidate representation. It was never used to drive a worker or generate a read receipt.

## Startup and repeated wait guidance

Measured the normal external worker handshake with chat enabled using serveTask, initialize and tools/list. For coordinators, measured the initialize instruction string and tool list from the external coordinator path with project Game, a fixture cursor of 42 and a valid owner chat. For the empty wait shape, passed an empty events array and the cursor to withWatch. Real commands, paths and populated events vary in length.

| Route | Startup instruction bytes | Tools | Tool list bytes | Empty wait result bytes | Guidance bytes in that result |
| --- | ---: | ---: | ---: | ---: | ---: |
| Task worker | 1,704 | 6 | 5,634 | — | — |
| Codex coordinator with watch | 26,838 | 38 | 29,461 | 993 | 844 |
| Antigravity coordinator with watch | 26,870 | 38 | 29,461 | 1,025 | 889 |
| Active wait fallback | 26,640 | 38 | 29,461 | 899 | 860 |

The worker receives the same 1,091-byte project chat instructions during initialization and in the tool description. The coordinator's wait guidance repeats because clients can truncate startup instructions and need the current cursor and wake command after a handoff.

## Provider usage and next comparison

The archived [six-command fixture](2026-12-16-t515-adapters.md) recorded seven model calls per harness. The Codex CLI sample used 13,231 fresh input tokens, 81,865 cached input tokens and 889 output tokens. The built-in harness used 2,656 fresh, 16,165 cached and 439 output tokens and omitted numbers in its final report. Fresh input is inclusive input minus cached input. This older fixture used one worker with six commands. It provides no before/after estimate for chat.

1. Compare a compact acknowledgement and a conditional unchanged-roster response first. Bind any reusable roster to the project, room audience and current worker. Measure a new post arriving during acknowledgement, a roster change, an addressed message, a reconnect and a project switch before choosing the response shape.
2. Compare a shorter duplicate worker tool description on startup while retaining tool discovery, addressing and read-cursor instructions after context compaction.
3. Evaluate coordinator wait text separately. Keep the executable wake command, cursor, owner check, unread signals and fallback instructions available on handoff.

For the next authorized model comparison, replay the same idle and busy schedules in fresh isolated profiles on the same provider/model, with one and six workers. Count actual tool calls, fresh input, cache reads and output for each arm. Verify the same deliveries and reports before judging cost. Keep task clarification paging, report images and command evidence intact. [Long note replay](T-567-gateway-reconnect.md) and [bounded image delivery](T-554-paired-images.md) address different payloads. Model sessions, deployed clients and delivery semantics were outside this baseline.
