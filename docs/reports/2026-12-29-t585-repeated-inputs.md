# T-585 · Conditional task lists and worker startup

The baseline is PR #481 at `5444b93d`. Both versions used the same isolated two-peer harness. The coordinator requested the first list, repeated it with its version, received a remote worker report and used the old list version again. The fixture also delivered a worker-room message and a private administrator-session message.

| MCP result text, bytes | Full task list (both) | Unchanged before → after | Unchanged with unread chat before → after |
|---|---:|---:|---:|
| Codex | 1466 | 1162 → 411 | 1493 → 742 |
| Antigravity | 1498 | 1194 → 398 | 1525 → 729 |
| Active wait fallback | 1227 | 923 → 148 | 1254 → 479 |

With the same reference tokenizer (SmolLM2 without a beginning-of-sequence token), the unchanged reply dropped from 334 to 173 tokens in Codex mode, 329 to 168 in Antigravity mode and 199 to 41 in active-wait mode.

The unread count advanced to two with its own chat sequence while the task cursor stayed at four. The next wait delivered the report and advanced the task cursor to five. Reading the worker room and private thread cleared their unread signals separately. Both background-watch modes returned commands with the current task cursor. A conditional request with a stale version returned the updated task list and full guidance.

## Managed worker startup

| Supplied text, bytes | Before | After |
|---|---:|---:|
| Managed CLI task prompt | 3615 | 3615 |
| MCP initialization instructions | 1704 | 658 |
| MCP tool definitions (6 tools) | 5634 | 4871 |
| Total | 10953 | 9144 |

The CLI worker gets the full 1091-byte chat policy in its task prompt. The embedded worker gets its policy in the system prompt and the native remote worker gets it in the required task brief. The shorter tool description still covers inbox discovery, directed mentions, replies, read receipts and blocking questions. The native paired-worker fixture read the coordinator's message, replied by sequence and acknowledged it. The startup total drops by 1809 bytes per equivalent managed CLI worker, or 10854 bytes across six starts by multiplication.

The figures measure application payloads. Hosted provider usage, input-cache behavior and autonomous model decisions were outside this test.
