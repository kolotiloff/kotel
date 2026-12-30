# T-585 · Pictures in shortened coordinator history

The same isolated pair used for the previous attachment check ran a remote task through the real broker and worker and coordinator MCP tools. Three consecutive verified reports on the same task each contained 15,629 characters. The first supplied four distinct PNGs, the next supplied one new PNG named `panel.png` like an earlier one, and the last had text only. Both runs used synthetic inputs and the race detector. The baseline was `c9e03cf1`.

| History entry | Before | After | Indexed by |
| --- | --- | --- | --- |
| First report | 4,000 characters, no picture hint | 4,000 characters, four picture names and IDs | Order within the first report |
| Second report | 4,000 characters, no picture hint | 4,000 characters, one picture name and ID | Its own report |
| Third report | 4,000 characters, no picture hint | 4,000 characters, no picture metadata | No pictures |

The combined history response grew from 12,921 to 13,244 bytes. It carried zero image blocks in both builds. The coordinator used the IDs from the revised history to open all five pictures individually. Each decoded PNG matched its fixture byte for byte. Reopening the older 390-byte panel after the newer 475-byte panel and the text-only report returned the original. The existing latest-picture index continued to return the newer panel at position one. An unknown ID, an ID from a different task and an out-of-range index produced no image. Hosted model reasoning and billing were outside this check.
