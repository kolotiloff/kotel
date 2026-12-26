# T-549 · Desktop human chat prototype

25 December 2026 · [Stage 11](../ROADMAP.md#11-team-chat-and-project-coordinators) · [Design and limits](../TEAM_CHAT.md) · D-628

Branch `feat/t-549-team-chat` from `3c11f53a`. See the [review for this branch](https://github.com/kolotiloff/kotel/pulls?q=is%3Apr+head%3Afeat%2Ft-549-team-chat) for the exact revision and hosted checks.

## Isolated verification

- Broker test on two loopback networks with three people, a second device for one person, an unenrolled worker and two identically named project rooms. Verified explicit approval, project acceptance, correct author, history boundaries, a stale audience, operation replay and conflict, restart with an offline reader, revocation and re-enrollment. Transferred the gateway and checked history, unread state, former host exclusion and explicit successor administration.
- Supervisor test with a stopped local server. Duplicate enqueue and reconnect produced one post. Simulated a lost response after a gateway commit and confirmed one copy by lookup. A stale audience stayed blocked until dismissed. Existing team assignment and departure fixtures passed.
- Desktop HTTP fixture verified the authenticated desktop route, embedded assets, origin rejection, web exclusion and setting values.
- Chromium and WebKit ran `scripts/check-window-team-chat.cjs` with the embedded UI and a fictional HTTP service. Verified +1 and +2, notification click-through, exact message focus, plain text, read state, separate drafts, send routing, hiding previews, disabling badges and banners, and narrow layout. Inspected the light theme, settings and notice screenshots. The script also switches to dark mode.
- On macOS arm64, Go 1.27.5, ran `bash scripts/check.sh` with `GOMAXPROCS=1` and `GOFLAGS='-p=1 -run=Test(TeamChat|TeamAssignment|TeamCreatorLeaves|TeamRecipientLeaves|PairedTeam|TeamProtocolScope|TeamSyncFallsBack|WindowPreferences|UIAssetsEmbedded|OpenAISettingsDesktopOnly)'`. Formatting, modules, vet and focused race tests passed. Full suites run on CI.

## Remaining checks

Exercise distinct desktop clients end to end, unsupported peers, a full outbox, loss of access during disconnection and concurrent windows. Project rooms have their own membership and do not yet map to local checkouts. The gateway holds the history. Separate durable recipient inboxes and delivery receipts, direct messages, floating windows and coordinator rooms remain open. No live accounts, running installations, models or release channels were used.
