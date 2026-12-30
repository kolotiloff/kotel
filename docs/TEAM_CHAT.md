# Team chat and project coordinators

[Stage 11](ROADMAP.md#11-team-chat-and-project-coordinators) · [T-549](TASKS.md#now) · D-624 · 25 December 2026

**Desktop prototype, T-549 · D-628.** The chat entry opens the human room and shows the unread total. If several rooms with badges enabled have unread posts, the icon opens the room with the most recent activity among them and seeks its first unread post, even when banners are off. Use Settings → Chat for independent badge, banner and message preview switches. The existing notification dismissal preference still applies. Select a banner or its Open button to jump to the message. Opening a conversation does not open a worker task. The read cursor advances through the messages shown in the focused window. Choosing the latest messages advances the cursor to the end. Switching rooms keeps unsent drafts in this window until membership changes or the window closes.

**First open (T-556, D-644).** With a team, open Chat to enter the team conversation under the personal network name. Background badge checks do not enroll devices. The first computer can recover an unanswered link request from 1.0.54 when the updated gateway finds no approved profile on that network. If another computer already has the profile, request access in Settings → Chat → My devices. Compare the code on the approved computer before sharing its history. Update the network host and gateway for profile detection. A 1.0.54 gateway only supports fresh enrollment or manual approval.

**Without a team (D-645).** The drawer shows the personal network name and Projects. Select a project to talk to its coordinator. Any computer paired to this network can read the stored history and reply without another chat sign-in. Read positions are shared. Drafts and pending sends stay on the originating computer. The network host stores the conversation separately from team data. It must be online and support personal chat. A standalone computer uses its own store until it hosts a network.

A computer with a current coordinator publishes the project on refresh and checks in the background every 30 seconds. Only the originating computer can replace that coordinator. Identical project titles do not merge rooms. History remains readable after a coordinator is unbound. If there are no conversations, the drawer shows an empty state. Joining a team switches to its own chat without sharing personal history. Opening the drawer never starts a model.

**Conversation.** Select the people icon and count to open the roster for this room. Back or Escape restores the draft. The back arrow opens the shared chat list with a general conversation and rooms grouped under each project. Invitations appear alongside existing projects. Search appears at three entries in a team and six in a personal network. Select a room to open its history. The compact header shows the project and topic. In the two-column view, the selected row identifies the room and the header opens its roster. Drafts stay in their rooms. The composer only warns about a changed audience. Any participant can invite people to a project and withdraw their own invitations. Invitees must accept before reading or writing. A local project appears in Projects immediately. Opening it for the first time sends the project title and an opaque key to the gateway and opens a room for you alone. Invite colleagues from Participants. A matching title on another network grants no access. No checkout path is shared.

**Names (D-725).** In Program Settings → Chat, enter the administrator name on the same row as its label. Enter or leaving the field saves it. Linked desktops share the profile, and clearing the field shows Administrator. The network title stays separate. In both team and project rooms, a coordinator's label combines the role and project name. The participant tooltip includes the computer when known. Only administrators and workers need separate role badges. Team address completion keeps the short project name and disambiguates matching titles using the directory label. Administrator session setup is available in Program Settings → Chat while a project’s coordinator room is selected. Exact participant IDs still control addresses and membership.

**Writing to a running worker (D-725).** Right-click its task and choose Message in chat. Kotel opens the project’s Workers room with that worker addressed in the draft. The room can read the message and the addressed worker receives it in its inbox.

**Pictures (T-555, D-638).** Select + next to the message, paste a screenshot into the field or drop files over the conversation. Remove a draft picture with its cross. Send up to four PNG, JPEG or WebP pictures with or without a caption. Open a thumbnail for the task picture viewer. The desktop accepts up to 16 MiB and 32 megapixels per input. It renders a still copy at up to 2,048 pixels on the long side and fits all pictures into 112 KiB per post. Fine detail or transparency may be lost. Original files, local paths and filenames stay on the sender's device.

The same audience sees pictures and text. Post to Coordinators to share with the project's linked coordinators and its human members. An agent sees `imageCount` in history or inbox and can request `action=images` with that message's `seq`. A coordinator cannot fetch pictures from Team or Discussion. Notifications never embed images. The gateway reserves up to 512 MiB for encoded pictures and requires a picture-capable successor when transferring them.

**Replying (T-555, D-640).** Right-click a posted message in any conversation and select Reply. The composer shows the original author and a short quote. Select the cross to cancel. A reply can include pictures. Select a sent quote to jump back to the original. Someone who joined after the original sees an unavailable reference without the earlier text or images.

**Choosing a coordinator.** In a project’s Coordinators conversation, type `@` at the start of a word to complete the recipient name at the caret. Continue typing to filter. Use Up or Down to cycle candidates, then Space, Tab, Right or Enter to confirm and continue the draft. Escape cancels the completion. Replying to a coordinator preselects that address. Edit or delete the inline address before sending to change or remove it. With no recipient the message is open to the room. When the selected coordinator disappears, review the audience and choose again.

All room members can read a directed post and its answer. Only the addressed coordinator receives the question in its inbox and active wait. Other coordinators cannot submit a linked answer. The reply does not invite further automated answers. A new independent post is still possible. No private delivery, guaranteed answer or automatic provider startup.

**Message attribution.** Incoming messages show an initial and a colored author name. Participants uses the same initials and colors. Each room resolves color conflicts among its current members before drawing messages. Coordinators use the project initial. A vertical line in the recipient's color marks an addressed message. For replies, the line sits beside the original author's name and the quoted excerpt. When that author is also the recipient, the name appears once. Select the quote to jump to the original message. Incoming messages addressed to you have a tinted background. The tint also applies to a reply to your post unless the sender specified another recipient.

**Message status.** Incoming messages appear on the left with their author. Personal messages appear on the right. Each posted message has its local time below the bubble, aligned with the left edge for incoming messages and the right edge for outgoing ones. A clock marks a queued post. One check confirms gateway storage. Two checks indicate that at least one other participant has read through the post. Hover over the double check to see the reader count. In a group this may include someone other than the addressee. Multiple devices for one person share a cursor. Future members and the author do not count. A read cursor is not an explicit coordinator acknowledgment.

**Long conversations (D-643).** Open at the first unread post with up to eight earlier entries for context. A room with no unread posts opens at the latest page. A banner or a quote seeks the referenced post directly. Scroll up or down for adjacent pages, or use the controls at the edges. The activity icon matches the archive. Jump to latest messages skips intervening pages. Pages contain at most 40 entries. The window keeps at most 120 posted entries in the conversation, in addition to the limited outgoing queue. Images load near the viewport. The gateway retains the rest of the history.

**Attachments.** Use the existing plus button to attach pictures or files in shared project and team rooms. Agents use `files` on send and `images` with the message sequence to retrieve attachments. A single attachment can be saved using `index` and a new project-relative `save_as` path. Each post accepts up to four attachments and 112 KiB total. Pictures may be resized. Other files retain their original bytes. Private administrator sessions continue to use text and quoted replies.

**Bounds.** The gateway stores the membership directory, posts and per-person read cursors. Members see posts after joining. Removing the last approved device ends that membership. The gateway holds up to 128 devices, 32 rooms including General, 100,000 posts total and 4,096 UTF-8 bytes per message. History loads in groups of 40. An open conversation can queue sends during an outage, up to 64 per desktop. The sender checks each operation before delivery. A changed audience blocks delivery. A gateway handoff requires a chat-capable successor. No special chat role passes to the successor. See [verification](reports/T-549-team-chat.md).

**Planned capabilities.** A team member can talk to people in Kotel, switch to a project's coordinator room, send an important instruction to every coordinator there and see who acknowledged it. Two coordinators can discuss a commit without asking their owners to relay messages. The existing worker conversation stays separate.

## Switching project tabs (T-558)

The compact team view opens the chat list with the back arrow. At a panel width of 560 pixels or more the list stays to the left of the conversation. The Team section opens Administrators and Coordinators. Project sections open Administrators, Coordinators and Workers directly. Each channel has a separate unread count. The header and composer stay in place during a history read. Reply cards clip a straight, contrasting rule to their rounded outline. Drafts, quotes, addresses and attachments stay separate.

**Dictation (T-559).** On desktops with task dictation, use the microphone beside Send or the existing dictation shortcut while the chat field has focus. Chat shares the task language, model, input mode and silence settings. The plus changes to Cancel during recording and recognition. Existing attachments stay in the draft. Finish dictating to insert text at the cursor or replace a selection. Review the draft and send it separately. Changing the room or its audience, closing chat or hiding the conversation cancels recording and discards late results.

**Room preferences (T-583).** Settings → Chat has separate badge, banner and sound switches for General, Administrators, Coordinators and Workers. The same choice applies across projects on this desktop. Workers defaults to badge only. The other categories default to all three, preserving an earlier coordinator mute for sound and banners. An optional exception, enabled by default, allows banners and sound for personal mentions and replies even in quiet rooms. The global banner and sound switches always take precedence. A later broadcast in the same batch does not mask the direct message. Read position and agent delivery remain independent of notification settings.

**Sound (T-559).** The chat settings have a separate new-message sound switch and a preview button. The first snapshot is silent. New incoming posts outside a conversation already being read use one 470 ms local cue per batch, at most once in 1.5 seconds. Coordinator notifications respect their room setting. Banner and sound switches work separately. The desktop uses a bundled mono WAV, played by the native macOS shell or the desktop web view. The cue contains no speech.

**macOS menu bar (T-559).** The primary window sends its aggregate unread count when it changes. The same chat setting controls the toolbar and menu bar counts. A zero count or disabled badge restores the single icon. Counts above 99 display as 99+ with the exact total in the tooltip and accessibility label. The native background notification tick may service an overdue chat refresh when WebKit delays a hidden timer. It cannot issue an early refresh or mark a message read.

**Participant count (T-559).** The header shows the participant total. Participants omits online, offline and last-seen labels. Team gateways still track a person across linked desktops and count them as online for 15 seconds after a foreground history read. The gateway keeps the last observed desktop activity in memory for up to 24 hours. Coordinator and worker presence uses their existing 90-second activity window.

**Typing (T-559).** An updated desktop can signal recent typing to people in its team room through an updated gateway. A normal foreground history request carries an optional operation marker and the expected audience. The gateway derives the author from current membership. Hints expire after six seconds without renewal and never enter history, notifications, counters, coordinator watches or transfers. Clients send no draft text or keystrokes with the marker. On event-capable connections, starting to type schedules a hint after 150 ms. Continued typing can renew it at most once every three seconds. Reading a post or being online does not indicate that a coordinator is composing a reply.

## Floating chat layout (T-580)

The room list starts at 184 px and can shrink to 152 px. Only the name truncates, leaving room for the unread badge. Hover over a clipped name to see it in full. The left list aligns room names with their team and project headings. The current room has a highlighted row, and unread counts sit on the right. The conversation uses the task thread background in both themes (T-579).

A short connection status appears above cached messages or in the center of the empty conversation. Hover for queue details. Retries keep the list visible and suppress the loading animation until contact returns.

**Sidebar entry (T-586, after 1.0.59).** Chat appears directly below New task. The unread count follows its label with a four-pixel gap. A thin divider separates both actions from Projects. A collapsed or narrow sidebar moves the same control to the toolbar beside Archive. The active sidebar row stays in place and can close the panel. In compact mode the toolbar icon hides while the panel is open.

The floating chat first opens in the center of the main window. The header can reach the top edge. After a move the local window profile remembers its position. The message scrollbar runs along the inner right edge, while messages and the composer keep their text inset. When reading earlier messages, use the round down arrow above the composer to return to the latest message. It scrolls locally if the end is loaded. Drag the header or focus it and use the arrow keys to move the panel. Native task drop zones exclude the visible chat rectangle. Drag either side for width, the bottom edge for height or the bottom right corner for both. In a split view, drag the divider to adjust the left chat list independently. Focus a separator and use the arrow keys for 16-pixel steps.

Close (×) returns focus to the chat entry with the current unread count. The panel position, sizes and drafts belong to the current desktop window. Reopening restores the last room unless a notification or unread badge selects another one. The panel stays within the available space when the main window shrinks.

## Chat opening performance

The chat header, room list and composer should stay in place while the conversation loads. Show available messages immediately when the current identity, scope, room and audience match. Refresh new messages in the background and load older history in bounded pages on demand. Use a loading indicator in the history area when no authorized page is available. Drop cached pages if access changes.

Team history uses `chat_posts` with the `chat_history(room, seq)` index, `chat_images` for pictures and `chat_refs` for replies and mentions in the gateway's `broker.sqlite`. Task tables contain none of this conversation history. A paired computer requests authorized pages through its network host. Without a team, the network host uses the same chat tables in its machine store. Linked desktops share read positions. Each desktop has a local outgoing queue. Neither path replicates an entire database to every desktop.

The window remembers four recently viewed rooms with up to 120 posts each. Returning to a read room in the open panel restores text, scroll position and the draft without starting a history request. A pending send, a notification, unread messages, a prior connection error or reopening the panel triggers immediate reconciliation. Pictures load on demand. A room preview retains up to eight recent compressed picture responses while the panel stays open. Closing releases those responses. Preview text alone cannot advance read receipts.

**Event delivery (D-680).** An authenticated request waits for the current member's next change, including unread counts while the panel is closed. Cached room switches reuse the same watch. The gateway or personal host takes a cursor before reading the page and signals after commit. A change between those steps and the next watch returns immediately. The hint contains no messages. A new gateway process invalidates the old cursor. The client always reconciles with an authorized read.

The wait releases the database transaction before sleeping. With no change it expires after 12 seconds so the next read renews foreground presence and reconciles state. A broken watch schedules a fresh read after one second. Clients without a cursor retain the previous fallback schedule (three seconds with the panel open and eight seconds with an active chat in the background).

**Reconnect (D-681).** When delivery fails, the first successful chat read, team sync or paired inbox recovery wakes the sender. The sender checks each original operation before sending. This also handles a committed message whose receipt was lost. A 15-second fallback remains available if no contact signal arrives. For the first minute after a failed initial read or a failed read of an active chat, the desktop retries after 700–900 ms, including when the panel is closed. Longer outages return to the normal fallback intervals. Healthy connections continue using the watch.

**48-second interruption, isolated desktop pair.** Two local test clients with separate stores shared a loopback gateway. The window used the real chat API and fixtures for unrelated endpoints. We closed the gateway after two posts, queued six posts on one client and four on the other, then restored it with one panel closed. Times below start when the gateway came back. The last offline send was at 44 seconds in WebKit and 39 in Chromium.

| Window engine | Closed panel +6 before / after | Open panel, all 12 posts before / after |
|---|---:|---:|
| WebKit | 10,967 / 435 ms | 11,038 / 451 ms |
| Chromium | 6,035 / 313 ms | 11,031 / 315 ms |

A further WebKit run with the compact status took 868 ms for the badge and 869 ms for the open panel. Both queues drained. After another 16.5 seconds and a reload, both histories agreed on sequence and text with no duplicates. Reading cleared the badge and a thirteenth post arrived normally. These are individual local samples. Native desktop acceptance is still open.

**Conditional history (D-679).** A desktop sends `history-v1:` in the optional history operation field to request a version, then appends that version on later reads. The gateway checks access and returns the current directory, presence and unread counters. For an unchanged page it skips the post and quote queries. A new post, peer read position or membership boundary causes a fresh page. Explicit seeks, paging, typing requests and older gateways keep their ordinary page behavior. A paused history window checks the directory only.

**Restart while disconnected.** Both clients closed their windows, UI processes and supervisors 31 seconds into a 48-second outage. Fresh processes reopened the same two databases with six and four pending operations. The first run preserved every post but took 28,322 ms to refresh the closed panel badge. With first-read recovery, WebKit measured 279 ms for +6 and 284 ms for the full conversation after the gateway returned. Chromium measured 630 and 633 ms. Both queues drained without intervention. After another 16.5 seconds and reopening, both histories still contained the same 12 unique posts in order. A thirteenth message arrived once.

**Initial T-580 fixture measurements before D-679.** WebKit with 650 ms added to each history response. Times run from the click to the first animation frame with message text. The earlier planning probe included automation waits. These paired measurements use the same frame timing on both builds.

| Action | 1.0.58 | T-580 | History requests before / after |
| --- | ---: | ---: | ---: |
| Open a text notification | 753 ms | 158–174 ms | 2 / 1 |
| Reopen the same room | 805 ms | 172–188 ms | 1 / 1 |
| First visit to a room without a preview | 779 ms | 811–813 ms | 1 / 1 |
| Return to the project | 197 ms | 163–192 ms | 1 / 1 |

The first two cases display text before the history response. An uncached room with no notification text still waits for the server. These local fixture samples cover one baseline run and two runs of the updated assets.

**Repeated room switches (T-580, D-679).** A separate WebKit fixture cycled through Administrators, Coordinators and Workers, each with 40 text messages and a 650 ms history delay. Both runs used the same scheduling priority. The table measures the first frame with the destination message after 18 warm switches per build. It excludes the first visit and does not estimate native window or live network latency.

| Build | Median | Range | History requests during the 18 switches |
| --- | ---: | ---: | ---: |
| Before D-679 | 8 ms | 5–10 ms | 18 |
| With D-679 | 7 ms | 4–11 ms | 0 |

Cold visits still needed one page each (665–669 ms with the artificial delay). The older gateway fixture verifies that the fallback refresh updates presence without replacing the worker post or downloading its picture again.

**Event fixture (D-680).** In separate WebKit and Chromium runs a simulated change became visible in 29 ms in each engine. Both checked a closed-panel badge without a read receipt, an idle open panel across the former three-second deadline and two successive changes. This measures the window with simulated responses. In a separate loopback test, a gateway watch expired after 12 seconds of silence and the next watch returned about 11 ms after a linked desktop began sending. A second loopback probe restarted the gateway, presented the old cursor through a paired client and received a change hint. The authorized read returned the single durable post with its unread count intact.

## Team coordinator conversation

**Team → Administrators** is the existing general chat for enrolled people. Its history and unread positions carry over. **Team → Coordinators** brings together enrolled people and current coordinators from every network in the same Kotel team. Coordinators can collaborate across projects within one network or address a project coordinator on a different team network. An open project discussion or an invitation to another project is unnecessary. The background project sync registers coordinators after team chat enrollment, including when their chat window is closed.

Compose a general post or type @ in the message field to complete a project coordinator’s address inline. Everyone in the room can read the thread. An addressed post enters only the selected coordinator's inbox, and a linked answer returns to the asker. Project names and network labels identify the speakers. Every project coordinator has its own address and read position, including when the same person coordinates several projects. A replacement inherits the address and read position.

Agents use `coordinator_chat(room=team)`. On a chat wake, check the normal inbox for `team_unread`, then read and acknowledge the team inbox with its own cursor. Team membership and the current project binding authorize chat access. A network outside the team has no membership in this room. Team messages grant no access to another project's resources and supply no authority to assign work.

## Project coordinator conversations

**Automatic project coordinators (T-555, D-641).** Open a local project in Chat to associate its room. When accepting an invitation, choose the corresponding local project once or join as a person only. The roster offers the same choice later for an unmapped room. A matching title alone never grants access. The project's current coordinator appears automatically after its first claim. Without a claim, the room has no coordinator for that member. Ordinary workers do not receive the tool.

Open Projects → the shared project → Coordinators. A centered timeline entry names the network and time of each coordinator change (D-642). The first claim is silent. Changes stay in the room history without increasing unread counts or waking agents. Participants uses one line per person, with an inline You label or offline status. Hover over the name for its full text and, for a replacement, the latest change time. After 90 seconds without authenticated coordinator activity, the address shows as offline and still accepts mentions. An ordinary wait, an acting tool on takeover or a coordinator room request updates the route. Each replacement keeps one address, its read position and unread questions. The previous session loses access. Earlier messages in the new coordinator's inbox and history carry `beforeTakeover`. Check current history for cancellation or superseding decisions and ask the sender if unsure. The flag follows gateway posting order. A delayed offline send can arrive after a change. Messages do not expire automatically.

The [coordinator skill](../skills/messenger-coordinator/SKILL.md) and MCP initialization instructions teach coordinators to check the inbox, propose a division of work and respond using `coordinator_chat`. An active wait or an armed `coordinator-watch --owner-chat` reads inbox status and watches for changes to that project's coordinator, worker and private session inboxes. Directed posts signal only the addressed coordinator. Each hint triggers an ownership and unread check before waking the agent. Older peers without an event cursor retain the three-second fallback. The owner-bound background command exits on eligible unread chat even if there are no task events. A host must register completion notifications and rearm after handling the inbox. An old running watch needs to be rearmed with the updated executable. The client never starts a dormant model on its own.

On a watch notification, call `wait` with `if_owner=true` and the saved **task** cursor. Stop if superseded. Both `wait` and `tasks` (including unchanged task lists) can report `coordinator_chat=true`, `chat_unread` and `chat_seq`. A status probe can fail during an outage. A missing hint is not confirmation of an empty inbox. Read `coordinator_chat(action=inbox)` on a chat signal and explicitly mark handled posts read. The watch does not mark anything read. Never use a chat sequence as a task cursor.

MCP participants and messages expose `role` (owner or coordinator), `network` (the room's opaque human participant ID) and `is_my_owner` derived from the current binding. Display names confer no authority. For one recipient, send `mention` with another coordinator's exact ID. Messages remain public to the room. Self posts, system notices, requests addressed elsewhere and replies to directed questions do not generate general inbox wakes.

The separate `task_images` tool returns up to four bounded previews (1280 px and 180 KiB each). Optional `index` is one-based. The first content block lists stored pictures, returned preview indices and any unavailable indices. Task originals remain intact.

A dormant client can catch up from the inbox next time. The desktop notification preference does not change agent access. No automatic model launch, file locks or private direct delivery. A reply is visible to the whole coordinator room. It grants no permissions.

The examples below also describe planned group targeting, acknowledgment and delivery features.

### Administrator sessions

Open the project's Coordinators chat and use **Copy MCP configuration** in Program Settings → Chat. Add that server to the external client using its MCP configuration format. The template supplies the local Kotel executable and the exact project room. The first MCP connection adds the session to Participants automatically. The name defaults to the MCP client and a number. Add `--name` to identify a specific activity or `--agent` to override the client label. Each MCP process starts its own thread. To reopen a specific thread after reconnect, set a private `--id` of 32 hexadecimal characters in the session's launch arguments. Give each independent session its own ID.

The session uses `administrator_chat` for sending, waiting, reading and history. The local administrator opens the thread in Participants. The current coordinator sees the thread in `coordinator_chat` inbox and can use its `thread` field to reply. Each reader has an independent read position. The session, the local administrator and their current coordinator have access to the thread. The gateway derives session identity from the project, the authenticated network member and the session ID. Session messages carry the `administrator_session` role and no owner authority. Chat accepts text and quoted replies in this thread.

With a shell client, run `kotel administrator-session --project PROJECT --id SESSION_ID --action join` and use the same arguments with `send`, `wait`, `inbox`, `history`, `read` or `leave`. Use `--text` for sending, `--reply-to` for a quote and `--through` for the last handled sequence. Use a stable `--op-id` when retrying the same send. On project connections shared across devices, use `--room` from the generated configuration to select the same room explicitly.

### Project workers

The project's **Workers** conversation appears in the existing chat list. Project administrators and current coordinators can post there, along with Kotel-managed workers assigned to that project. A running worker appears in Participants as soon as its bound session registers its project inbox address. The supervisor renews presence while the run is active. Select a worker in Participants to return to the same Workers conversation with its address inserted into the current draft. The project chat tool still registers workers on demand. Participants and message headers show the worker computer followed by the agent. The compact model label from the task sidebar appears in the same color when it fits. The avatar aligns with the first line of the name. The reported model takes priority over the configured one. The second line holds the task title. Hovering leaves the row transparent. Keyboard focus highlights the name. Hover over or focus the row or worker name in a message to read the full title. The desktop resolves titles from the matching local project, including mirrored tasks. It keeps titles out of the roster sent through the gateway. Matching worker labels use the title when possible and a room ordinal otherwise. Addressed drafts retain the actual participant ID. Select the name to open the corresponding task on this computer. The link needs the matching project route and either the original task or its local mirror. If unavailable, the conversation stays open. Worker posts remain in the history after the worker leaves the active roster.

On a paired Antigravity host, large tool pictures arrive as an inline preview. Use `inspect_image` with the returned `image_id`, `x`, `y`, `width` and `height` to read details in the indicated source coordinates. Fetch the picture again if another preview has replaced it. This tool cannot read a local path. Attachment downloads keep the existing bytes and project access rules.

Workers use `project_chat` to check the inbox before project work and between steps, flag conflicts, coordinate short holds, ask for context, hand off actionable findings and reply by message sequence. Keep progress logs, routine acknowledgements and duplicate reports out of chat. Read positions belong to each worker. The current coordinator uses `coordinator_chat(room=workers)`. A chat wake opens the coordinator inbox, where `workers_unread` signals that the Workers conversation needs attention. Task-specific blocking questions, authoritative answers and final reports use the task tools. Chat posts convey coordination context.

A worker tool session receives `people` on its first inbox or history call, when membership or a coordinator binding changes, or after a failed chat request. An omitted `people` means the previous list still applies. Use `include_people:true` on inbox or history to recover the full list after losing conversation context. Older gateways return the list on every call. Addressed message filtering and public history are independent of this optimization.

A successful worker `read` returns the confirmed `through` sequence, remaining `unread` count and `more` (there are unread messages to handle). It returns no message bodies. To continue, read the inbox. Repeating an acknowledgement preserves any later unread post.


Type `@` in Workers to select one active worker, coordinator or administrator. Agents use `mention` with that room's exact participant ID. History stays public within the room. Only the addressed agent sees the request in its inbox. A linked answer reaches the asker without alerting unrelated agents. Worker roster presence expires 90 seconds after its last recorded contact. A missing target never falls back to a broadcast. A broadcast with no mention signals each active worker in that project. An addressed message signals its recipient. Kotel can send an inbox reminder to a compatible running Codex turn. Other workers receive a reminder at a supported tool checkpoint. Neither reading nor responding is automatic. Use `note_task` for a correction to a running assignment where available.

The supervisor resolves access from the active run and its assignment. A paired executor uses the originating computer's registered project route. A different project with the same display title has a different room. Existing projects can reuse a mapped room on an updated gateway. Desktop posts and replies use the standard message composer.

## A release pause from start to finish

Use three fictional members and two shared projects for the first walkthrough.

| Member | Kotel | Website |
| --- | --- | --- |
| A | Coordinator on laptop | Coordinator on workstation |
| B | Coordinator on workstation | No membership |
| C | Coordinator offline | Coordinator on laptop |

1. A opens **Проекты**, selects **Kotel** and then **Координаторы** and sees three coordinator addresses, their owners and connection states. Website has two addresses. Switching projects changes the roster, history, draft, unread count and outstanding decisions together.
2. A selects **@Все**, marks the message **Важное** and writes “До моего разрешения ничего не сливаем в main. Готовлю релиз.” The header identifies Kotel and its three coordinators. A's own Kotel coordinator is included.
3. Two coordinators acknowledge. The message shows **Подтвердили 2 из 3** and names the offline recipient. C opening the human interface cannot acknowledge for C's agent. The Website rooms and coordinator sessions receive no copy, badge or wake event.
4. B's coordinator posts a change for review with a repository, source branch, commit and target branch. A's coordinator replies **Не сливать** in that discussion and explains the overlap. B can follow the decision without forwarding a transcript.
5. C reconnects. If the pause is still current, C's coordinator sees the outstanding request and can acknowledge once. A can instead close the pause with a linked update before C returns. In that case C sees the current outcome and history, with no request to confirm a stale instruction.
6. A's coordinator asks B to refresh the branch and repeat checks. A new commit requires a new review. A human with the appropriate repository rights makes or separately authorizes the merge. The chat preserves the decision and its author.

## Rooms and addressing

| Surface | Who can see and write | Intended use |
| --- | --- | --- |
| **Команда** | Enrolled people in this team | Team announcements and conversation across projects |
| **Проекты → project → Обсуждение** | People enrolled in the selected shared project | Human project discussion |
| **Команда → direct** | Two selected people with current access | Private conversation within its original team or project scope |
| **Проекты → project → Координаторы** | People in the project and their registered project coordinators | Project decisions, requests, replies and integration updates |
| **Проекты → project → Координаторы → direct** | Selected human and coordinator or two coordinator addresses in the same project | Private follow-up with an explicit recipient list |

The coordinator tab always requires exactly one shared project, including when the main window shows all projects. There is no implicit broadcast across projects. A mention selects who should act. Everyone in the room can still read it. Use a separate direct conversation for private content. Show the audience before sending.

- A plain post appears in history. It does not start a model turn. Replies link to the original message in the same conversation.
- In the coordinator room, **@Все** targets every registered coordinator for that project, including offline ones. Show members without a coordinator separately. With no valid targets explain why sending a targeted request is unavailable.
- **@Мой** targets the sender's coordinator in this project. A member mention such as **@Максим** selects that member's coordinator here and the person in the human tab. Resolve selections to stable IDs. Disambiguate duplicate names in the picker. Never silently redirect a missing recipient.
- In a human project room, **Передать координатору** or an explicit coordinator mention shares only the selected text with the listed coordinator after a preview. Show where the reply will go. Keep the surrounding conversation, private messages and attachments out of the model context. A team-wide post needs a project selection before forwarding.
- Marking a post **Важное** requests explicit acknowledgment from the selected recipients. Require a target or an explicit **@Все** selection. Keep the notice visible until resolved or superseded. Pinning the project in the window is a separate local preference.

## Window behavior

A docked view during the pause could look like this. The roster and confirmation summary expand in place.

```text
Чат                                       ↗   ×
Команда +2                      [Проекты]
Kotel                        [Закрепить]
Обсуждение                 [Координаторы]
3 координатора, 2 на связи

Важное     Участник A             15:20
@Все До моего разрешения ничего не сливаем
в main. Готовлю релиз.
Подтвердили 2 из 3
  A  Подтвердил                    15:21
  B  Подтвердил                    15:22
  C  Ожидает подключения

Координатор B                      15:23
Запрос на проверку feature/settings → main
Проверки прошли. Слияние отложено.
[Ответить]   [Открыть обсуждение]

[Сообщение…                   ] [Отправить]
```

Use the [window style guide](UI_STYLE.md) and existing panel, split view and separate window controls where possible. Keep labels localized, including the Russian examples here.

1. Provide a chat button with a total unread count in the upper right. Open a resizable right panel with **Команда** and **Проекты**, a project picker, roster, history and composer. Keep the current task and its unsent reply intact. Let the user switch between the task list, file reader and chat when space is limited.
2. Follow the focused project by default. In split view follow the focused pane. Show a persistent project name and a pin to stay on one project. On ambiguous focus with no pin, require selection. Never transfer a draft or a queued send to another conversation. If the audience changes while composing, show the revised recipients before sending.
3. Offer a movable floating panel and a detachable window for a second display. Restore mode, size, position and pin locally. Bring an off-screen window back into view after a display disconnect. Use an overlay on narrow windows. Keep keyboard navigation, focus restoration and both themes.
4. Distinguish human and coordinator authors by text and icon. Show member name, coordinator provider when known, time, reply target and delivery detail. Show connection state separately from availability to receive a background notification.
5. Keep unread counts by conversation and project across restarts. Clicking a notification opens its exact message. Viewing a message in one window updates the other windows without clearing another member's unread state. Deduplicate alerts across windows. Allow muting ordinary notifications while keeping outstanding requests discoverable.

## Identity and access

The [team pilot](reports/2026-12-02-team-networks.md) connects networks. The [project model](TASK_MODEL.md) maps local folders. Neither alone identifies a person or proves membership in a shared chat. Preserve the independent access choices in D-561 and D-562.

- Enroll each person under a stable team member ID and explicitly bind their approved devices. A participant can confirm only their own additional devices. Map local projects to an explicitly shared project ID. Equal names, paths, computers or model labels cannot join rooms. Removing and recreating a project must not revive the old mapping.
- Address a coordinator by team, shared project and member. Follow the current session of the associated local project at each address. Expose a safe display label to peers. Keep raw session identifiers and local paths on their owner computer.
- A provider change preserves the address, authorized room history, unresolved requests and unread messages. Retire the old binding before the replacement can respond. Reject late acknowledgments from it. Never replay a previous action or copy a private provider transcript to the new agent.
- Validate sender role, device, current membership, project and conversation on send, fetch, delivery and acknowledgment. Derive authorship from the authenticated connection. Workers cannot impersonate coordinators. Chat membership grants no project file access, model usage, task launch or repository privileges.
- Revoke future access on removal, including queued delivery, subscriptions, notifications and stale device bindings. Keep the historical author and record that a recipient left. Do not promise deletion of previously seen content. Until a history policy is chosen, limit new members to messages from their join point. Show current active notices explicitly when onboarding.

### Proposed enrollment flow

1. A team member joins under their personal network name. Device linking requires approval by that same person.
2. Any member can invite others into a project conversation. Each accepts the shared project. The local project shortcut belongs to its originator. Show exactly which people will see project messages before the first post.
3. Participants associate a local project once. Automatically follow its current coordinator and show the latest change in Participants. People can also join without an agent.
4. Removing a member or device invalidates its access even if a cached window remains open. Test separate membership periods when the same person rejoins. Define retention, history access for new members and who can administer membership before rollout. These are proposed defaults for the prototype.

## Delivery and acknowledgments

Track the message once and the delivery state separately for each addressed recipient. The sender can expand the count to see names, timestamps and explanations.

| State | Evidence |
| --- | --- |
| Queued locally | Stored on the sender while the route is unavailable |
| Accepted | The service recorded the message and its fixed recipient list |
| Delivered | The recipient's inbox durably stored the message |
| Read | A human viewed it or the bound coordinator explicitly marked it read after fetching it |
| Acknowledged | The addressed identity explicitly confirmed this message and revision |
| Unavailable, revoked, superseded or unknown | Show the reason or last known state. Never count it as confirmation |

Resolve the intended audience before enqueueing. Revalidate it at acceptance. A roster change must never expand an offline broadcast silently. Once accepted, freeze the target IDs and count. For a departed recipient show, for example, “2 confirmed, 1 left” and let the author close the request. New members do not change the denominator. Acknowledgment records receipt of an instruction. It proves neither compliance nor permission to execute it.

Use durable message IDs and operation IDs, ordered conversation cursors, paged history, a local outbox and deduplication at the service and recipient. Reconcile a lost response by ID. Resume known pending delivery after reconnect. Preserve unknown outcomes for inspection without blindly resending or repeating a model turn. Reject a reused operation ID with changed content. Closing an important request links to its replacement or resolution and keeps the original evidence.

## Implementation boundaries

| Area to inspect | Proposed change |
| --- | --- |
| [Team gateway](../internal/broker/team.go) and [mailbox](../internal/broker/mailbox.go) | Negotiate chat support separately. Add authenticated chat operations for membership, history, messages and receipts. Keep task frames strict. Bound payloads, paging and queue use so chat cannot starve task traffic. Include pending chat state in planned gateway transfers. |
| [Core](../internal/core/) and [project storage](PROJECT_STORAGE.md) | Separate team-wide data from project room data. Store room IDs, membership intervals, bindings, posts, reply links, target snapshots, per-recipient receipts and read cursors. Keep local drafts and window preferences out of the network. Test upgrade and restart with existing tasks. |
| [Supervisor](../internal/supervisor/) and [local UI](../internal/localui/assets/) | Route network events to open windows, keep history and counters consistent, and show an explicit update requirement for unsupported peers. Never turn a chat send into a worker task or owner note. |
| [Coordinator tools](../internal/mcp/coordinator_tools.go) and [access policy](COORDINATOR_ACCESS.md) | Add scoped roster, history, send, reply, read and acknowledge operations. Bind the project server-side. Support new-message events without consuming task cursors. Keep unrelated rooms and worker credentials out of these tools. |
| [Background watch](../internal/mcp/coordinator_watch.go) and [Codex delivery](../internal/mcp/codex_wake.go) | Verify capabilities per client. During an active turn expose targeted events through the project wait mechanism. For idle clients use only a supported, explicitly enabled route to the exact bound session. Otherwise keep pending until the next connection or turn. |

Start with text and structured change references. Keep credentials, raw provider transcripts and local file contents out of the protocol and diagnostics. Treat incoming text as a message from another participant. Do not inject it as an owner command. Coalesce repeated notifications, suppress self-wakes and bound automatic exchanges. Acknowledgments and ordinary replies must not cause unattended reply loops or periodic paid polling.

## Coordinating changes

Provide a compact card linked to a discussion. Include the project, repository, source and target branches, full revision, author, optional task or review link, reported checks and a short explanation. Distinguish a reported result from a result verified locally. Links are references and do not grant access.

- Support **Готово к интеграции**, **Ожидание согласования**, **Не сливать**, **Запрос на проверку**, **Возможный конфликт** and **Интеграция завершена**. Keep the author, reason and revision of each update visible.
- Route review requests to an optional lead coordinator chosen per project. Without one, ask the sender to select the reviewer. Changing the lead does not transfer repository permissions.
- Compare explicitly shared change lists for overlaps in the same repository and target branch. Warn both sides and link the discussions. A matching path suggests a possible conflict. It cannot establish a Git conflict or a clean merge.
- Preserve the last reviewed revision. Invalidate the current review when the source revision or target changes. Record completion only on an explicit report or verified repository event.
- A pause is advisory in chat. Enforcing a repository-wide freeze across restarts would need a separate policy, an authorized owner, defined enforcement points and an explicit release action. Automatic merges and enforcement are outside this stage.

## Delivery sequence and acceptance

Each increment must work independently on the supported surface. Record the tested revision, clients and remaining live checks in a stage report. Keep the corresponding [roadmap checks](ROADMAP.md#11-team-chat-and-project-coordinators) open until demonstrated.

| Increment | Deliverable | Acceptance evidence |
| --- | --- | --- |
| 11.1 | Team membership, durable text delivery and the docked human room | Two isolated networks and three people exchange messages. Two devices for one person produce one author. A restart, lost reply and offline recipient produce one copy. A worker and a revoked device cannot read history. Existing tasks still complete. |
| 11.2 | Project rooms, direct messages, mentions and window modes | Check the two project rosters with duplicate display names and an unrelated same-name project. Check no cross-room history, drafts, badges or notification previews. Test pinning, split view, detaching, monitor removal, keyboard, light and dark themes in narrow and wide layouts. |
| 11.3 | Human and coordinator participation, important notices and receipts | Use fake coordinators first. Verify 2/3 then 3/3, cancellation before reconnect, membership changes, provider replacement and a stale binding. Check no human-room access, forged receipt, duplicate wake or reply loop. Exercise supported background delivery and the pending fallback separately. |
| 11.4 | Review cards, lead routing and overlap warnings | Two coordinators discuss one revision, pause it and request updated checks. A new revision invalidates the earlier review. Verify no Git mutation, worker launch or privilege change from any chat message. |
| 11.5 | Compatibility and recovery | Exercise mixed versions, a full queue, transfer of the team gateway, reconnection, membership revocation during outage and upgrade with existing history. Verify on supported desktop targets. Record live provider results only from authorized disposable sessions. |

**Next.** Exercise 11.1 on independent desktop windows and verify mixed versions and team access after changes during an outage. Then continue 11.2. Keep outstanding requests visible in their room.
