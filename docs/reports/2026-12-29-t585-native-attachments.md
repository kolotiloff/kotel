# T-585 · Owner attachments on shared Antigravity

Compared baseline `768bd673` with the implementation on the same isolated two-peer harness. The real Kotel supervisor, project-side local worker and native MCP handled the task. A scripted Antigravity CLI on the agent peer discovered the file references from the brief and requested them. Each build used fresh test stores, a test project and a separate CLI process. This tests Kotel delivery up to the CLI boundary.

The owner attached a PNG and a text file, then sent a correction with two new PNGs before the first report was published. One correction PNG had the same filename as the original and different content. The second report completed the task. An explicit continuation started a third run. A second task ran the same three steps without owner attachments.

| Attachment task | Paths listed | Successful explicit reads | Extra current brief bytes vs the text-only control |
|---|---:|---|---:|
| Initial task | 2 | Original PNG and text | 204 |
| Correction | 4 | Both originals and both correction PNGs | 323 |
| Explicit continuation | 2 | Original PNG and text | 204 |

In the baseline eight reads using the known project-relative names failed. In the revised build all eight reads using references returned the selected content. The two same-name PNGs decoded to their respective 7,052 and 32,608 original bytes. The other correction PNG decoded to its 10,388 original bytes. All three text reads returned the expected line. The four newly introduced reference strings in the correction applied only to that run. Reusing the correction’s old reference during the third run returned an error.

Five explicit image reads transferred a total of 64,152 decoded PNG bytes. Ordinary task briefs contained zero image blocks and zero attachment contents. Previous transcript entries and the worker journal contained zero attachment references. Two project screenshots still reached their corresponding report records. With the generated IDs and paths matched, the no-attachment task's briefs stayed byte-identical across builds on all three runs. Tool discovery was unchanged.

The paired before/after checks used the race detector. Focused store and reader tests also exercised a closed receipt, directories, paths with matching names, extensionless images, binary pagination and the existing project file read/write behavior. Hosted model reasoning and billing were outside this test.
