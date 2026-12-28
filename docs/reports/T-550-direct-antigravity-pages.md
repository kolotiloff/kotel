# T-550 · Antigravity task brief pagination

## Direct worker

The paired CLI already reads long briefs using offsets. The direct Antigravity worker on the project computer used the ordinary stdio MCP server, which returned the entire brief in one JSON text block. In the first failing fixture run on `163fa2ae`, a synthetic clarification containing Unicode and JSON escapes produced a 57,956-byte unpaged result. The test CLI rejected the oversized result and the continuation failed.

The direct worker now returns long briefs as an ordered series of UTF-8 pages. The page carries the next byte offset when more data is available. The response budget includes the JSON escaping needed to carry text in MCP. The initial result puts the run and current request before the previous task and other large context. Every continuation requires the original run receipt to remain active. The server keeps the snapshot for the current MCP connection and can serve the same offset again. A new connection can restart retrieval at the first page.

Short briefs retain their original JSON shape. The change applies at the project computer when it launches Antigravity directly. Other direct worker providers retain their unpaged results. The paired route keeps its existing pagination and exchange.

The isolated CLI fixture completes an original task and then explicitly continues the same Antigravity conversation. It reconstructs a **22,380-byte** clarification exactly, including its final line, multibyte characters and escaped text. Each encoded page fits within 5,000 bytes. It verifies the original task ID and text, the second run, the current request on the first page, and one launch per requested run. A separate test checks that an invalid receipt and a finished run cannot read a cached page. A live provider session, the historical truncation boundary and historical startup failures remain open.

## Paired worker

The previous paired server counted 6,000 bytes before encoding its MCP text block. A probe using that response shape produced a 12,119-byte serialized line for a brief with repeated quotes and backslashes, and a 35,815-byte line when a page included HTML-significant characters from prior conversation. The historical report does not establish whether the provider CLI's measured limit applied to serialized or decoded text.

The server now budgets 5,000 bytes for the serialized MCP result, including room for the JSON-RPC envelope and request ID. Pages still use the same byte offsets and continuation hint and split at valid UTF-8 boundaries. The test exercises ordinary text, a heavily escaped brief and raw history through the native MCP handler.

On the isolated pair, the Antigravity test CLI received every byte of a **22,380-byte** clarification on ordinary continuation, after a failed first read and after an owner note during a project command. All three kept the original **17,103-byte** task. Each delivery used 23 pages and the largest serialized MCP line was **4,960 bytes**. The short task used one response and one launch. The seven existing discovery and early exit scenarios still recorded a single failure without a false report. This uses the Kotel bridge and a test CLI. Live provider behavior remains open.
