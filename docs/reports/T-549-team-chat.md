# T-549 · Desktop human chat prototype

25 December 2026 · [Stage 11](../ROADMAP.md#11-team-chat-and-project-coordinators) · [Design and limits](../TEAM_CHAT.md) · D-628

Branch `feat/t-549-team-chat` from `3c11f53a`. See the [review for this branch](https://github.com/kolotiloff/kotel/pulls?q=is%3Apr+head%3Afeat%2Ft-549-team-chat) for the exact revision and hosted checks.

## Isolated verification

D-635 adds TestTeamChatProjectShortcut for host-supplied names, membership after a rename, idempotent project opening, same-title isolation, invitation acceptance and removal/recreation. The desktop fixture covers shared tabs, the project header, roster, compact composer and unread counts. The local review uses fictional networks and separate storage. Coordinator delivery and acceptance on distinct working computers remain open.

- Broker test on two loopback networks with three people, a second device for one person, an unenrolled worker and two identically named project rooms. Verified explicit approval, project acceptance, correct author, history boundaries, a stale audience, operation replay and conflict, restart with an offline reader, revocation and re-enrollment. Transferred the gateway and checked history, unread state, former host exclusion and explicit successor administration.
- Supervisor test with a stopped local server. Duplicate enqueue and reconnect produced one post. Simulated a lost response after a gateway commit and confirmed one copy by lookup. A stale audience stayed blocked until dismissed. Existing team assignment and departure fixtures passed.
- Desktop HTTP fixture verified the authenticated desktop route, embedded assets, origin rejection, web exclusion and setting values.
- Chromium and WebKit ran `scripts/check-window-team-chat.cjs` with the embedded UI and a fictional HTTP service. Verified +1 and +2, notification click-through, exact message focus, plain text, read state, separate drafts, send routing, hiding previews, disabling badges and banners, opening the unread project from the icon while banners are off, and narrow layout. Inspected the light theme, settings and notice screenshots. The script also switches to dark mode.
- On macOS arm64, Go 1.27.5, ran `bash scripts/check.sh` with `GOMAXPROCS=1` and `GOFLAGS='-p=1 -run=Test(TeamChat|TeamAssignment|TeamCreatorLeaves|TeamRecipientLeaves|PairedTeam|TeamProtocolScope|TeamSyncFallsBack|WindowPreferences|UIAssetsEmbedded|OpenAISettingsDesktopOnly)'`. Formatting, modules, vet and focused race tests passed. Full suites run on CI.

## Follow-up verification

On `88532dd1` two independent Chromium windows and then two WebKit windows exercised the embedded desktop handlers, local supervisor queues, SQLite stores and team brokers on loopback. A local test overlay supplied separate application roots and fictional responses for unrelated screens. The participants compared the enrollment code, exchanged two messages and an answer, opened the second message from the +2 notification, then reloaded and checked preferences, history and read state. A project invitation changed the audience during composition. Sending required review, general history stayed out of the project and removal cleared the open project view.

The first hosted Linux Go 1.25 run reported the wrong transfer phase at a header timeout. A test server sending 103 Early Hints and withholding the final response reproduced the same mismatch locally. A first byte no longer counts as receiving a transfer. The final HTTP response starts that phase. No extra request is sent. The waiting, provisional and truncated response cases passed twice locally. The translation check now includes the chat asset.

## Participant view

Chromium and WebKit verified the number of people, absence of an inline disclosure, right-aligned timestamps, new unread messages during roster viewing and preservation of the draft on Back and Escape. Inspected both light and dark presentations. The WebKit and Chromium desktop pairs also verified membership approval, invitation and exclusion from the separate view. The isolated fixture with a stalled transfer now withholds its final response through the client deadline as in #443.

## Gateway membership and read status

D-632 supersedes the earlier administrator experiment. The non-gateway member joined first. A second member with the same name received a different identity. Only the matching member could explicitly link a device. Tested access before and after project acceptance, withdrawal of an invitation, handoff, sender-only read counts and rejection of profile changes by another network. The browser fixtures check a pending outbox, a single check on a saved post, two after read confirmation, the sender on the right and every timestamp inside the bottom of its bubble. Two WebKit windows and then two Chromium windows used the real gateway and desktop handlers to observe a sent post before the recipient opened the chat and the read receipt afterwards. These are isolated fixtures with fictional conversations.

## Project selection and compact composer

Test the embedded panel with different project name lengths, aligned count badges, a search, an unread arrival behind the picker and Escape. Check that the input grows and shrinks, with no repeated destination. The paired loopback fixture in Chromium and WebKit verified joining from the project list, isolated history, revocation and an audience change while editing. No coordinator enrollment or live project was used.

## Remaining checks

Exercise independent native desktops, unsupported peers, a full outbox, loss of access during disconnection and concurrent windows for the same identity. Project rooms have their own membership and do not yet map to local checkouts. The gateway holds the history. Separate durable recipient inboxes and device delivery receipts, direct messages, floating windows and coordinator rooms remain open. No live accounts, running installations, models or release channels were used.
