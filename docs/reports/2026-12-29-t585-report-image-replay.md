# T-585 · Report and image history replay

Measured revision `b874112b` using isolated project and agent stores, synthetic reports and images, and scripted clients. The coordinator measurements observe Kotel's MCP replies. An explicit tool reread and an automatic delivery are counted separately. Image sizes are bytes on the measured transport. They do not predict a vision model's billed input or cache use.

## What reaches the coordinator

On the isolated pair a scripted worker called the real report tool with four attachments, Changes, Checks and Files. Three scenarios used a short report, a long report with a different final assistant message, and the same long report echoed by the worker in its final message. Only verified runs published reports. The table shows the long report with a separate final message. Text bytes count the decoded MCP text, including its JSON fields. Text token counts use the same offline SmolLM2 reference tokenizer as the previous audits.

| Read | MCP text bytes | Reference text tokens | What the coordinator received |
|---|---:|---:|---|
| First wait delivering the report | 17,240 | 3,683 | Complete 15,634-character report, its extra fields, usage and the four-picture hint |
| Wait reusing the earlier cursor | 16,465 | 3,525 | Identical report event, shorter waiting instructions |
| Wait with the returned cursor | 192 | 51 | No report event |
| Task list including finished tasks | 1,231 | 351 | Task status and usage |
| Unchanged task list | 148 | 41 | Short unchanged response |
| Task history | 4,501 | 1,032 | Report prefix of 3,999 characters plus an ellipsis |
| Full final worker message, pages 1 and 2 | 20,435 and 2,897 | 4,757 and 704 | The worker's separate 22,749-character final message |

The short report and its picture hint survived a history read. In the long case the history cut removed the attachment hint and the structured fields at the end. Asking for only the last entry applied the same per-entry cutoff. Repeating the history or page-one request reproduced the same content. In the echo control the full final message included the report body only because the worker supplied it there. Reading the original report event with its earlier cursor recovered the complete decorated report in all three cases.

## When pixels cross the connection

A separate run used four different 1,664 × 512 synthetic PNGs. The worker's computer transferred four attachment messages to the assigning computer once upon publication, totaling 454,261 JPEG bytes before base64 encoding. These are peer-to-peer data. The coordinator's wait, tasks, history, final-output and unread notification contained zero image blocks.

| Explicit coordinator call | Image blocks | Preview bytes, decoded | Base64 bytes | Entire JSON-RPC response, bytes |
|---|---:|---:|---:|---:|
| All four | 4 | 316,830 | 422,448 | 423,237 |
| Only index 3 | 1 | 77,675 | 103,568 | 104,198 |

The single preview matched the third preview from the full list and still included metadata for all four available images. Explicitly repeating either read returned identical blocks. The corresponding full responses differed by one byte because of the request ID. Reading an image on the coordinator did not enqueue a new transfer from the worker. Before publication the coordinator's image lookup returned zero previews.

## Which image belongs to which report?

A two-store network fixture started one remote task and continued it twice. The first report attached four different PNGs. The next report attached a new image named `panel.png`, also the name of the first image in the earlier report. The third report contained text alone.

| Published report | New attachments | Names returned by the coordinator store's latest-four query |
|---|---:|---|
| First | 4 | panel.png, b.png, c.png, d.png |
| Second | 1 | panel.png (new), panel.png (first report), b.png, c.png |
| Third | 0 | Same four as after the second report |

The new and old panels had different attachment IDs and different bytes. The old panel moved from index 1 to 2. `task_images(index=1)` selects a position in the task's current list. Caching a read by task ID and index or by filename could therefore hide new evidence. Conversely, fetching the latest four for the second report would return three older images alongside its single new attachment. A report without pictures does not clear the task's older attachments.

## What a continuing Antigravity worker receives

A scripted native CLI on the agent peer used the project's Kotel local-worker process and actual MCP bridge. The owner started the task with a PNG and a text file and sent a correction with a second PNG before the first report was published. The second run completed the task. An explicit continuation started the third. The first and second worker reports each supplied a different screenshot. A text-only control followed the same steps.

| Native task brief | UTF-8 bytes | Full copies of held report | Full copies of second report | Image blocks |
|---|---:|---:|---:|---:|
| Initial task | 1,633 | 0 | 0 | 0 |
| Run handling the correction | 2,321 | 1 | 0 | 0 |
| Explicit continuation | 2,620 | 1 | 1 | 0 |

All three briefs fit one page. After substituting the generated task ID, the native brief in each run matched its text-only control byte for byte. It contained no names or paths for the owner's attachments. The native journal also contained no image data or filenames from the outgoing report attachments. Both submitted screenshots were present in their run records. An explicit project-relative read of a known project PNG returned one image block on both the first and third runs (57,863 decoded bytes each).

As a control, the ordinary task MCP server for each run materialized the owner's original inputs for reading. During the correction run it also exposed the correction attachment. All file bytes matched the synthetic originals. This confirmed that the attachments had reached the project store. The shared native brief did not expose those paths. A fresh pair then checked the advertised native tools with standard project access. The project listing contained only its two project PNGs. Eight explicit reads using the known input names or correction subpath failed with file-not-found, while both reads of the known project PNG succeeded. The advertised tools had no separate operation to open an owner attachment. This finding applies to the split native Antigravity route tested here.

## Next steps

1. Give the shared Antigravity worker a way to discover and explicitly read inputs attached to the task or correction. Verify that attachment reads return the correct file for the active task, and that later briefs retain text references without replaying image data.
2. Keep the picture count discoverable in a clipped history entry, and make it possible to retrieve the pictures from that particular report. Verify two reports with the same filename and a subsequent text-only report. Repeating an explicit request must still allow recovery.
3. Continue the startup prompt and tool-definition comparison. Whole-task model billing and provider cache measurements remain deferred until a separate signed-in test session is available.
