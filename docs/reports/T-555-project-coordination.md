# T-555 · Project coordination across networks

Integration on `integration/t-555-chat-and-fixes` includes [human chat](T-549-team-chat.md), [paired timeouts](T-553-paired-timeouts.md) and [image reads](T-554-paired-images.md). See [setup](../TEAM_CHAT.md#project-coordinator-conversations).

## Isolated checks

- Two network services join a shared project. Link two fictional coordinator sessions, submit a proposal, retry once with the same operation ID, reject changed content, read and reply. Confirm one copy and no self-wake.
- Read the coordinator room from the desktop and verify the other coordinator still receives its inbox. The human discussion stays separate. Check a foreign project, a forged desktop role, disconnection, member removal, changed audience and a superseded session.
- The MCP control test checks the bound project, refusal of caller-selected projects and an active wait signal with the original task cursor. Desktop checks cover switching the two conversations while preserving separate drafts.
- The isolated preview uses two local network services and scripted coordinator clients. It has no provider accounts, production task execution or live workspaces.

## Pictures (D-638)

- The broker tests cover supported content, invalid payloads, operation conflicts, membership changes, post-only history, a byte-limited transfer page and recovery after a gateway handoff.
- The supervisor checks offline delivery, a human picture in the coordinator inbox, refusal to retrieve a human discussion image by sequence and rejection after disconnect. MCP checks typed image blocks and the tool schema. The local HTTP test covers requests above the former size ceiling and over the new limit.
- Chromium and WebKit fixtures exercise file selection, synthetic paste and drop, removal, per-room drafts, bounded resizing, a picture-only send and the shared viewer. Two local preview clients exchange a captioned picture, open it in the viewer, switch to Coordinators, check discussion isolation and reload history after restart. Native startup was checked separately. No external provider or live team was used.

## Directed questions and replies (D-640)

- Two bound coordinator routes saw the same post in history. Only the selected route received the question in its inbox and status cursor. The other route could not reply to that sequence. A directed answer remained public without an additional signal to the peer. Unknown recipients, a changed operation, a cross-room reference and a disconnected recipient were rejected.
- The browser fixtures check typing @, keyboard and pointer selection, room-local drafts, context menus, cancelling a reply, automatic addressing and jumping to a quoted message. The broker tests check quote visibility after joining and preservation after gateway transfer.
- The gateway enforces linked replies. Unrelated new posts stay available. Guidance tells coordinators never to answer other recipients' questions in a new post. A real model's behavior is outside the isolated tests.

## Automatic coordinator replacement (D-641)

- Exercise an origin project with no active coordinator and its first claim. Join by invitation with a different local key. Never infer membership from names. Check removal and recreation, device isolation and rejoining without a mapping.
- Replace a coordinator between posting a public mention and delivering a queued one. Verify the retained address and cursor, inherited message flag, separate read positions, one roster entry per coordinator and rejection of the old session and verifier. A delayed message posted after takeover follows normal delivery.
- The roster and mention menu distinguish offline coordinators. The roster shows the latest change time. Guidance requires checking later context and asking if the request may be stale. This is guidance for the model. There is no automatic expiration or cancellation.

- Chromium and WebKit fixtures passed the invitation project choice, offline mention selection and roster checks. The sixth isolated macOS preview passed native WebKit startup. Its two test networks exercised a scripted change, the roster timestamp, public directed pictures, linked quotes and history after restart.

## Room notices and large histories (D-642, D-643)

- The two test networks saw one time-stamped replacement in Coordinators. The notice survived restart. Verified independent unread counts, no agent signal, no replies to notices, and no earlier notice on rejoining. The four preview roster rows measured 28 CSS pixels each with an inline You label.
- An indexed test interleaves 4,000 records in two rooms. It checks the unread boundary, earlier and later pages, a direct quote jump, a read acknowledgment without posts and opening a fully read room.
- Browser fixtures exercise a 10,000-entry conversation, the archive loading indicator, reading position after prepending, eviction past 120 entries, a distant quote and the jump to the last 40 posts. The seventh preview opened the Site conversation at post 9,881 of 10,000, loaded 40 earlier posts and jumped to the last 40. The preview uses fictional data only.

## Open acceptance

[Kotel 1.0.54, build 355](https://github.com/kolotiloff/kotel/releases/tag/v1.0.54) shipped with owner approval after hosted checks. See [main checks](https://github.com/kolotiloff/kotel/actions/runs/51858679582), [signed updates](https://github.com/kolotiloff/kotel/actions/runs/51858726258) and [public channel](https://github.com/kolotiloff/kotel/actions/runs/51870332648). Live provider recognition of project images and active coordinator behavior on independent computers need separately authorized idle test sessions. Important notices, explicit acknowledgments and wake from an idle provider are separate follow-ups. No file locking.
