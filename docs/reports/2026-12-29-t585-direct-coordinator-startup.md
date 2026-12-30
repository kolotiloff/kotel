# T-585 · Startup of an owner-enabled coordinator chat

An owner-enabled chat received its dispatch and waiting instructions twice at baseline `e4038205`. It now receives them once in the agent launch prompt. That prompt tells it how to select the project computer, delegate a task, follow its cursor and return the report. The MCP handshake still supplies the project conversation guide. An external coordinator gets its full instructions through its own handshake.

## Paired measurements

| Content delivered by Kotel | Bytes before | Bytes after | Reference tokens before | Reference tokens after |
|---|---:|---:|---:|---:|
| Coordinator launch | 2,798 | 2,798 | 581 | 581 |
| Instructions in MCP initialization | 5,599 | 3,107 | 1,126 | 603 |
| Catalog of 18 tools | 17,239 | 17,239 | 4,156 | 4,156 |
| **Total through tool discovery** | **25,636** | **23,144** | **5,863** | **5,340** |

The old handshake contained the same 2,491 bytes (522 tokens) as the policy in the launch, followed by a newline and the conversation guide. Removing this prefix and separator saved **523 reference tokens per measured startup (8.9%)**. The launch, remaining guide, other initialization fields and complete tool catalog matched byte for byte.

Both builds used the same isolated two-peer fixture and scripted Codex CLI. The comparison captured the actual adapter turn, authorized task MCP initialization, tool discovery and first task read. The first read differed only in its generated task ID and folder. With identical values substituted, it measured 130 tokens on both builds. Counts use the same local SmolLM2 reference tokenizer as the [startup audit](2026-12-29-t585-startup-context.md), with each content field counted separately. Provider billing and cache usage require an authenticated test profile.

## Remote dispatch and report

Both builds ran the same owner-enabled chat and worker scenario on two isolated loopback peers. Each peer used its normal Kotel supervisor and task MCP. Scripted Codex clients drove the tool calls.

1. The coordinator read its owner's task, took cursor 3 and called `start_task` once for the other peer.
2. The coordinator called `wait` before the worker started. The worker read the assignment and reported `Verified remote marker 471.`.
3. The coordinator received the full report for its child task and advanced to cursor 7. A second wait with that cursor timed out with an empty event list.
4. The coordinator reported back to the owner. Both tasks finished, and the worker had no pending run.

In a repeat of the dispatch scenario, the remote worker's own launch and MCP instructions measured 3,615 and 658 bytes respectively on both builds.

The regression test also checked the granted launch and handshake with legacy and split project storage, for a local owner and an owner on another peer.
