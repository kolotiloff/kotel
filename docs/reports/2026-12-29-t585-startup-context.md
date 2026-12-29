# T-585 · What Kotel sends at startup

Measured revision `b5469658` on the isolated two-peer harness used for the attachment and report checks. The external project coordinator returned 13,019 reference tokens in Codex mode when the client requested the complete tool catalog. A managed Codex worker received 2,230–2,232 through its first task read. The largest single verbatim duplicate was in a third route, a conversation the owner explicitly enabled for coordination. Its launch message and MCP instructions each contained the same 522-token block.

## Measurements by entry point

| Entry point | Launch or system | MCP instructions | Tools | Full tool definitions | First task read or initial user message | Sum, reference tokens |
|---|---:|---:|---:|---:|---:|---:|
| External project coordinator, Codex | — | 5,994 | 38 | 7,025 | — | 13,019 |
| External project coordinator, Antigravity | — | 5,989 | 38 | 7,025 | — | 13,014 |
| External project coordinator, active wait fallback | — | 5,862 | 38 | 7,025 | — | 12,887 |
| Owner-enabled coordinator in a Codex conversation | 581 | 1,126 | 18 | 4,156 | 195 | 6,058 |
| Managed Codex worker | 764 | 147 | 6 | 1,210 | 109–111 | 2,230–2,232 |
| Shared Antigravity worker, standard access | 206 | 0 | 8 | 993 | 397–398 | 1,596–1,597 |
| Shared Antigravity worker, full access | 206 | 0 | 9 | 1,139 | 398 | 1,743 |
| Built-in worker, project chat available | 887 | — | 13 | 1,679 | 152 | 2,718 |
| Built-in worker, project chat unavailable | 666 | — | 12 | 1,443 | 152 | 2,261 |

Each row describes one context. A coordinator receives project-level dispatch, waiting, routing and authorization rules. A managed worker receives the assignment and the rules for reading corrections, asking questions, committing changes and reporting. Shared Antigravity works through the remote project's tools and returns its final answer to Kotel. The built-in worker already has its brief in the first user message.

The external coordinator has no Kotel launch prompt. Initialization and tool discovery are separate client operations. The two Codex coordinator starts had byte-identical instructions and catalogs. All four external processes returned the same catalog, 29,707 UTF-8 bytes. A second explicit discovery request returned all 38 definitions again. Whether a client sends a second copy to the model depends on that client. The separately installed coordinator skill is another 3,004 tokens when a client loads the entire file. Its contents were absent from the captured handshakes. Kotel's mention of project documentation also did not insert the contents of those files into these startup measurements.

## What repeats

| Where | Evidence | Reference tokens |
|---|---|---:|
| Owner-enabled coordinator | Both the launch message and MCP initialization start with the same 2,491 bytes covering role, routing, task handling and waiting. The complete prefix appears twice. | 522 per copy |
| External coordinator | The first explicit `tasks` call on an empty project returns the waiting paragraph already present in initialization. In background modes the watch command also appears again with a concrete cursor. | 178 for the paragraph in Codex and Antigravity, 175 in active wait |
| Managed worker | The note checkpoint rule appears in launch and initialization. The paging rule appears in initialization and the `read_task` description. Removing just those two copies from a captured initialization reduces it from 147 to 74 tokens. | 73 extra |
| Managed worker | The same image-parameter description appears on `report`, `ask` and `ask_owner`. Removing two description fields in a copy of the captured JSON, retaining the fields' types and constraints, reduces the catalog from 1,210 to 1,128 tokens. | 82 extra |
| Shared Antigravity worker | A second deliberate `read_task` call returned the identical brief within each of four starts. With standard access the full worker-chat policy accounts for 220 tokens in the brief. Its tool description covers some of the same rules in 68 tokens. | 397–398 per explicit reread under standard access. The 68-token description is a partial restatement. |
| Built-in worker with project chat | All seven captured model requests carried the same 887-token system message and 1,679-token tool catalog. Each request contained one copy of each. | 2,566 carried forward per later request, before task history |

The two managed-worker experiments together account for 155 tokens, about 7% of the measured startup. They quantify overlap, while attachment formats, permitted paths and limits still need to be discoverable directly on each tool. The native worker's smaller catalog exposed a separate correctness issue. Its brief and chat tool direct the worker to ask for a decision with `ask` or `ask_owner`, and the brief says to call `report`. Both standard and full-access catalogs omit all three. The native launch requests a final answer directly and the test received that answer as the report. Record route-specific guidance as a follow-up so the worker can tell how to finish and how to handle a blocking question with the tools actually available.

For the external coordinator the bulk of the catalog describes distinct operations. A conservative scan of the instructions and all tool and parameter descriptions marked 265 reference tokens in repeated runs of at least eight consecutive whitespace-delimited words. This includes phrases shared across parameters. It misses paraphrases. For example, the initialization paragraphs for seven operations took 378 tokens and their tool descriptions took 368. Both cover version checks, renaming, CLI installation or updates, harness installation, key copying and update cancellation. They also carry different details, particularly owner consent, status checks and retries. These figures describe the candidate passages. Removing an entire passage would also remove distinct guidance.

As a size comparison, a copy of the external catalog with the 17 machine administration, model management and benchmark tools set aside shrank from 7,025 to 4,460 tokens. These include client updates, rename/invite/remove/transfer, CLI updates/installation, model inventory/load/unload/access, key copying, harness installation and the three benchmark tools. **2,565 tokens** is the catalog size difference for that grouping. Assess client-side discovery and availability of rarely used tools before proposing a change. The largest single schema, `start_task`, accounts for 890 tokens and is part of everyday dispatch.

## Measurement boundary and controls

- Fresh loopback peers had separate data directories and a synthetic project. External coordinator checks used the actual coordinator MCP process. Managed worker checks dispatched a real Kotel task to the other peer, used the production Codex adapter with a scripted CLI, and verified the returned report twice. The direct coordinator check captured an actual adapter turn and an authorized task MCP session.
- The native adapter launched a scripted Antigravity CLI with its normal remote workspace MCP. Two standard and two full-access tasks finished. Full access added `run_command` (146 catalog tokens). The fourth task's attached file added a reference and read instructions. Its startup totaled 1,790 tokens, and its file content stayed out of the brief. No workspace command was necessary for these four checks.
- Built-in worker runs captured all seven requests at the model transport on the isolated pair. A scripted transport supplied the replies. Both chat configurations completed. External CLI captures end at Kotel's interface. A host may defer tools, cache schemas or load other instructions. The complete catalog is what the client can request, and the final provider input for those CLIs remains unobserved.
- All rows use the same local SmolLM2 reference tokenizer with no beginning-of-sequence token. Each decoded prompt, instruction, brief and compact UTF-8 JSON tool array was counted separately. The totals exclude transport envelopes, session metadata outside the content and provider message wrappers. Synthetic task IDs and folder names account for the small variation between starts. The 265-token scan counts additional matching spans in later text fields, counted once even when matches overlap, with punctuation and case preserved. The field-removal experiments instead retokenize the complete changed layer.
- Provider billing, cached input and autonomous model behavior require a separate acceptance run. The whole-task Codex comparison with one and six workers remains deferred by the owner.
