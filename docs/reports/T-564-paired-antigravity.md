# T-564 — Legacy 502 and four-image Antigravity report

## Historical 502

The local feedback journal has seven entries mentioning HTTP 502 on 25–26 December. Three name a project peer on 1.0.51. None of those three retains the gateway reason or the original transport error. Three separate entries carry the explicit connection-interrupted diagnosis. The local events log does not supply a transport trace for the three incidents involving 1.0.51.

The Kotel loopback gateway maps an interrupted broker response, such as EOF before the final headers, to HTTP 502 with the reason interrupted. It marks a 502 received as a remote HTTP response as upstream. An explicit access refusal returns 403. The feedback from the legacy peer establishes the HTTP status. It does not identify which link or process ended the response.

## Controlled comparison

The test breaks the HTTP response after the simulated host accepts one tool result. It uses the real loopback response writer and native project client from each revision.

| Project client | Host response format | Result |
| --- | --- | --- |
| 1.0.51 (352), 2ed15c1e | Legacy | The run stops with the connection-interrupted 502. |
| 1.0.57 (358), 67bb0f93 | Sequenced | The client looks up the completed response once and finishes. |
| 1.0.57 (358), 67bb0f93 | Legacy | The run stops with 502 after the unnumbered first reply, without replaying work. |

Each case launches once and submits the tool result once. Numbered reply recovery depends on both sides supporting it. The comparison reproduces one failure mechanism. Assigning that mechanism to the historical incident requires a matching trace.

## Four screenshot files

Two paired Kotel 1.0.57 instances ran on one Mac with separate stores. The project instance started the production local worker. On the agent instance an Antigravity protocol fixture used the configured Kotel stdio MCP server. It called read_task and read four distinct 2048 × 768 PNG fixtures over the project toolbox as MCP image blocks. Its final response listed the relative paths in the native report attachment marker.

After reopening the project store, one report held all four original PNGs byte-for-byte, about 4.5 MiB each. The report text omitted the attachment marker. The real coordinator task_images call returned four 1280 × 480 JPEG previews in 60,418 bytes of JSON-RPC. A subsequent tasks call succeeded on the same connection.

The owner chose to use a test CLI for this run. Live visual interpretation and a report received on a separate physical sender are still open. This branch records evidence from existing product code.
