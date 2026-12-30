# Window style rules

Show storage, file sizes and download volumes in decimal megabytes with the uppercase Latin suffix MB in both languages. Use the interface locale for numbers, including a nonzero fraction for files smaller than one megabyte.

Use pointer for task rows and tabs that open on click. Sort handles and movable surfaces use grab, active dragging uses grabbing, and dividers and window edges retain their directional resize cursor throughout the gesture. Keep the main panel dividers visually steady on pointer hover and resize. Use a short focus indicator for keyboard resizing.

The window's stylesheet is `internal/localui/assets/app.css`. Its tokens are defined once at the top of `#am-concept`. New rules use the tokens, not raw sizes. The frozen `design/v1` concept is separate and is not edited.

## Spacing

In sidebar task rows, keep the source computer before the provider icon. Omit the source when it is also the executor. Apply this to API keys, CLI agents and local models in both the sidebar and archive. Compare computer IDs, since names can coincide. Keep the computer and elapsed time muted. Apply the running color only to the provider and model. Keep the comma and time immediately after the model even when the provider name disappears. When space runs out, shorten Google Antigravity to Antigravity, OpenAI API to OpenAI, Claude Code to Claude and Grok Build to Grok. Then keep the provider icon alone. Codex and Kotel skip the short form. Truncate the model only as a last resort. Show the full identity in the task tooltip.

Scale: 4, 8, 12, 16, 24 (`--am-space-1/2/3/4/6`). Pick the gap by meaning:

| Token | Size | Where |
|---|---|---|
| `--am-gap-control` | 8 | between controls of one group (buttons in a row or column, fields), between a label and its field |
| `--am-gap-content` | 12 | between blocks inside a card, panel or pane |
| `--am-gap-section` | 16 | between cards and sections; the padding of a card |
| `--am-gap-region` | 24 | between large regions (sidebar groups, message groups) |
| `--am-gap-line` | 2 | only between lines of text in one item |

| Surface | Vertical inset | Horizontal inset |
|---|---:|---:|
| Composer shell | 8 px | 8 px |
| Computer headings, active task rows, statistics task links and efficiency model rows | 4 px | 12 px, with a 36 px leading inset on active tasks to align the titles |
| Compact notices | 8 px | 12 px |
| Report cards, expanded efficiency details and outgoing message bubbles | 12 px | 12 px |
| Popover menus | 8 px | 8 px |
| Settings cards | 16 px | 16 px |

In settings rosters, place the switch immediately before the settings gear. Keep the gear last and align the last compact icon button with the title action. The 28 px target ends 8 px inside the card, leaving the visible glyph about 16 px from the edge. A trailing switch keeps the full section inset. Benchmark computer group headings use the sidebar computer glyph. A computer selector uses the standard label and chevron.

Expanded efficiency details start 16 px inside the parent row and share its trailing edge. The 12 px inner inset aligns the first metric label with the model name. The detail table adds no extra padding at its outer edges.

Window notices stay at the upper right below the title bar with a 16 px gap when Settings opens. All cards and toasts in that stack share a 24em width, capped by the available space between pane insets. Leave the same 16 px gap from the right application edge. Use the neutral composer surface, outcome icons and the same horizontal padding as sidebar task rows. Leave the same gap from the icon to the text as from the card edge to the icon. Highlight actionable cards on hover or keyboard focus. Show the outcome in text. Task titles use the full text column on one line with an ellipsis and the full title on hover. Align chat group headings and channel labels with the rail title, allowing the selection background to extend into the gutter. Omit the final period in short notices and composer statuses. Keep punctuation in explanatory text and keep the ellipsis on actions in progress. In a conversation, leave one content gap (12 px) between an inline connection warning or action error and the reply composer.

The chat and archive buttons, sidebar project toolbar and footer, model and access controls below the composer, and queue actions use the 4 px icon button gap. Use the 8 px control gap between the statistics period selector and adjacent filters. Compact list rows keep their 4 px gap. The first computer begins 8 px below the Mac project filter. The active Settings item identifies the section. Keep section headings available to screen readers and put the first card at the pane inset. Computer, Archive and Statistics task rows share the list hover fill. Statistics tasks have the same 4 px gap as archived tasks. Dropdown options have 4 px vertical and 12 px horizontal padding. Only the hovered or keyboard-focused option gets a background, and a check marks the selected value. Panes use `--am-pane-inset` (16 px, or 12 px in a narrow window). The Projects divider aligns with the full-width task toolbar. The Archive header starts below the toolbar. The quiet Clear Archive icon sits beside the count and opens a confirmation dialog. The footer aligns the visible icon and version text edges by applying the icon's internal inset to the version text.

Live activity scrolls with the conversation. The active command group shows a single counter after five seconds of recorded execution. Remove it when the command finishes. Use compact durations such as `20с` and `1мин 20с` in chat activity. Centre the two equal-sized icons on the text line and align the counter to the caption baseline. Keep a single small gap before both the counter and the disclosure arrow. Other activity appears as a muted final row with the standard message spacing. Sender headers use the same vertical spacing as command groups.

Chat activity captions occupy one line. Shorten a long caption with an ellipsis and show it in full in the shared tooltip. Keep the action icon, disclosure chevron and elapsed time visible on that line.

Report file blocks use the shared compact card and card header. Use the command group's section gap above the card, the content gap for the card inset and the space below its header, and the control gap before the list disclosure. Keep file rows flush in both disclosure states. Keep the disclosure after the last visible file and use the same visible gap between the label and chevron in both states.

Use a 16 px outer inset for statistics cards and agent groups, 12 px inside each card, and 8 px between adjacent cards. In agent limits, use the standard text and chevron computer selector. Keep 16 px between the selector and the first card and below the last card, including at the end of a scroll. Use one 13 px type size for labels, readings, reset times and status within the list. Use regular weight (400) for panel headings, agent names, chart titles and labels. Reserve semibold (600) for key measurements, including context usage, measured percentages and summary card values.

Match new input, cache reads and output to the same amber, blue and teal segments in task and overall usage. Align label, value and share to one inset. Cache hit rate divides by input. The three shares divide by total usage.

In the benchmark launcher leave 12 px between the name field, selectors and their lists. Keep the task count beside the benchmark name. Place the muted category 4 px below the name and center the switch on both lines. Put common settings below the computer list. Put optional settings below the benchmark list and hide that card when it has no visible fields. Use the standard 12 px card gap without internal rules. Stack cards at narrow widths. Separate dataset status, revision and size with commas. Use parentheses for variants and preset sizes.

Within a benchmark run keep the legend, bars, measurements, history and single leader on the same participant palette. Keep ties, missing values and signed changes neutral. Use 12 px inside summary, chart and history cards. In local model settings place memory before context. Keep model and agent actions below the scrolling fields.

The reply footer aligns the cap-height center of its selected-font labels with the shield and context meter. The draft and reply footers use equal side insets and the same project folder and computer glyphs as the sidebar. The trailing compact icon shares the microphone's horizontal center. The model uses the primary text color. The 16 px meter glyph sits in the standard 28 px compact button with the 8 px radius. Its measured portion uses the accent color. The sidebar limits button uses the same ring geometry in a single neutral color.

Composer microphone, send and Attach icons share an 18 px box and keep their original artwork insets. The shield and context meter use their 16 px box. The task stop uses a filled square around 9 px, centered in the same button slot as send.

Start the scrolling conversation below its tab. Center the date as the first item in the thread, with one region gap plus one control gap both above the date and before the opening message. If a resize would leave the opening date clipped while the thread follows the end, show the opening in full.

Align short archives above the composer with the usual thread end gap. Opening an outcome notification keeps the latest report above the composer. If the current history page leaves unused space, show available earlier messages until the pane is full. Leave room at the start of a partial archive page for the activity mark and a region gap on each side. While an older page is pending at the top edge, center the muted 16 px activity mark above the transcript, one region gap below the top of the chat viewport. Leave the transcript geometry in place. Opening a conversation shows the same mark on its own, with an accessible label. Respect reduced motion.

Archive pagination centers the same activity mark in place of Show More while a request is pending. Use equal vertical space above and below the mark and keep the reading position during the request. Append newly loaded rows using the archive list gap. If the footer is still visible, reveal the first appended row.

Buttons that belong together go in one container: `.am-actions` (a row) or `.am-actions-stack` (a column). Do not space them with margins.

Value dropdowns expand from their minimum width to accommodate the longest option on one line. Make room for a scrollbar only when the list actually needs it. Clamp the expanded menu to the edges of its window and show the full option in a tooltip when it exceeds that width.

On a Settings page with scope tabs, keep the heading and the field column aligned with General. Place the selected panel one section gap (16 px) below the segmented control.

General Settings shows the local version and local update check in a dedicated Update card.

In Settings navigation, open General first. Show General, Dictation, Speech and Notifications above a single divider inset 8 px from the tab edges, with Dictation and Speech available on supported clients. Place Projects, Agents, Network, Permissions and Benchmarks below it, in that order. At 620 px and below, show the current section between the menu and close buttons. Use the same navigation as an overlay with 44 px tap targets. Keep the menu and close button fills at 28 px with an 8 px gap above and below. Extend only the hit area to 44 px. In Permissions, separate only adjacent settings rows, leaving the first row under each card title without a rule.

Settings card titles share the section weight (600) with the team and project names in chat. Keep the setting-label size. Allow 16 px from an ordinary card header to its first content row. The agent, MCP, recognition-model, and downloadable-voice rosters use the same lightly tinted 44 px header with a single bottom rule and borders between entries. MCP rows share the agent icon, label, and caption alignment. Center the standard error notice icon on the full project-trust text block. Show the recognition roster as a standalone card and put the speech language in the microphone card. Give each model two lines. Put the language and description after the name and show download status or progress on the second line. The downloading arrow moves into its tray and shows the cancel cross on hover or keyboard focus. Use the agent download icon for available models and a delete icon in the same slot for installed models. The Current model selector above the list selects a downloaded model. Keep file sizes and controls aligned as the selection changes. Place the voice sample speaker before the voice selector in the same row. Settings selectors share a resting width of 224 px. When room is limited, wrap the setting row and cap the control at the available width.

Use the same resting width for the inline network and project name fields. Cap either field at half of its row to leave space for its label.

In General, separate the sleep preference from the settings above it.

Sent attachments keep the composer's tile geometry. Place them above the outgoing text. Images open the conversation picture viewer.

## Radii

| Token | Size | Where |
|---|---|---|
| `--am-radius-xs` | 4 | tags inside text: inline code, role labels |
| `--am-radius-s` | 8 | buttons, fields, list rows, menu options, small boxes |
| `--am-radius-m` | 12 | cards, panels, notices, menus, error chips, the window |
| `--am-radius-l` | 16 | dialogs, the composer, message bubbles |

In the wide task window, Projects and Archive use the section inset (`--am-gap-section`, 16 px). The Mac caption divider runs across both panels. The archive header starts 8 px below the toolbar, with a 4 px gap before its first row. Align the heading and the empty state with archive row text. Place the clear icon beside the archive count and the horizontal sliders for filtering at the trailing edge. Computer and folder headings share a row height and icon size. Computer, folder and task rows use a 4 px gap at every nesting level. Both filters use the shared select styles. Active and archived task rows use the same 4 px vertical and 12 px horizontal padding. The active tree adds a 24 px leading indent to align the title with its computer. Task rows use the soft surface on hover and the quieter task selection fill for the current conversation.

The composer keeps its surface radius (16 px) at every height. Show pending task submission inside the single-line draft field with muted input typography. Restore the draft and its height after a failed submission. Use one control gap (8 px) for padding on all four sides and for spacing between controls. The inset icon controls use the next smaller radius (12 px). Ordinary buttons, one-line inputs and selector triggers share the compact control height (28 px) in the current window layout.

Ordinary owner and worker messages start directly with their content. A note from a recognized coordinator in another conversation keeps the provider icon, agent name and coordinator role. Add the originating computer to the role when its name is available.

The conversation and composer share a centered column up to `--am-chat-max` (760 px), with a minimum chat gutter of 24 px on each side. The scrollbar runs beside the fixed composer to the bottom edge of each chat pane. Fade the full message column into the reply footer with a region-gap transition above it. Reserve the measured footer height in the scrollable content. With the reply composer open, leave one region gap plus one control gap (32 px total) between the last message actions and the composer at the end of the history. In an existing conversation the access shield and model sit below the reply field. A shared chat uses the same field geometry and shows the field after receiving the first transcript page. Use a softer gray for the reply placeholder and preserve the higher-contrast palette in the readable chat preset.

Tab close and sidebar group add buttons use a transparent background. On hover, keyboard focus or press, highlight the icon using the primary text color.

Pane tabs in the top row align with the window controls. Each pane has a tab at the top of its content, and every pane header uses the shared caption height. A tab spans its header height and has a trailing divider. Use the sidebar task fills for selection and hover. Keep the archive toggle at the same trailing inset when the workspace splits. When the archive sits beside side-by-side chat panes, extend its left divider through the caption row. The primary labels in the left sidebar use `--am-sidebar-text`, with a modest increase in dark-mode brightness.

Message actions and the timestamp share a compact row. The executor’s timestamp starts at the text edge, followed by the actions. An outgoing row ends at the bubble edge, with the timestamp before the actions. On hover-capable desktop windows, use 48 px on both sides of outgoing bubbles, including adjacent activity blocks. In these gaps, inset the standalone action row 8 px from the message it belongs to. Other adjacent messages use 32 px. Keep delivery captions and their controls in flow and leave the end-of-chat footer spacing intact. Align every owner note status to the right edge of its bubble and offer Copy on hover or keyboard focus. Keep the bubble at its content width and align the independent status row to its right edge. Show the ordinary timestamp and copy action after delivery.

Show confirmed queued owner messages in a separate collapsible panel above the reply composer. Align the panel with the composer column and give each surface its own standard radius, with one control gap between them. Keep the heading, plain count and timing in the same muted text style. Use spacing between rows, with up to two lines of message text and quiet send-now, recall and delete icons at the trailing edge. Keep the normal send arrow in the field and use its accessible label and tooltip to describe queueing when the worker is busy. Animate a newly accepted message from the input into its row unless the system requests reduced motion.

Use adjacent 24 px buttons in every message action row. Leave 8 px between the timestamp and the button group. Coordinator captions show the recorded sender model alongside the agent name when the feed supplies it.

## Sizes

- Chat activity glyphs use the shared 16 px action icon box and an 8 px gap before the caption. Center the caption, optional elapsed time, disclosure chevron and error label on one line. Separate adjacent items after the caption with a single 4 px gap. Rotate the centered chevron in place when opening a row. Keep the glyphs muted on hover and keyboard focus. Active captions use a wider moving highlight that reaches the primary text color and respects reduced motion. An expanded activity list uses one continuous leading rule. The Stop square keeps its 16 px box.
- Controls: `--am-control` 32 (composer controls and drop-down options), `--am-control-compact` 28 (ordinary one-line fields, buttons, tabs and select triggers in the current layout), `--am-control-chip` 24 (buttons inside an error chip).
- Text: 12 labels and meta, 13 secondary text, 14 body, 16 section and dialog titles (`h3`), 18 page titles (`h2`). Use regular weight for interface labels, titles and author names, with grayscale font smoothing where supported. The task sidebar uses 14 px for Projects, computer names and task titles. Preserve emphasis authored in chat content. Sidebar agent rows and task card metadata use 12 px. Chat content and input use 14 px regular system text with a 21 px line height.
- Use `--am-list-row-hover` for hover and keyboard focus on sidebar computer headers, task rows, Archive rows and interactive Statistics rows.
- Colors and shadows are tokens too (`--am-shadow-s` for chips and the composer, `--am-shadow-l` for menus and dialogs).

## Components

- `.am-card` is the one card look (agent cards, server sections); `.am-card-head` holds a title and a `.am-badge`.
- In Voice, use the page title for the section name and standard setting-label typography inside each card.
- `.am-field` is a label with a field under it.
- Notes about a screen (what works, what does not yet) go in a side column, not between the cards: `.am-server-layout` with `.am-server-aside`. In a window narrower than 1000 px the column moves above the cards.
- `.am-chrome-icon` shares the 28 px square, 16 px glyph box, 8 px corner radius and hover fill for standalone main-window controls.
- Task provider marks use 12 px. The chat author, access and context icons, computer and folder icons, and agent settings marks use 16 px. Provider logos in the Archive filter use the same 16 px box. Drop layout illustrations use 32 px. The Windows caption uses 14 px glyphs in system-style controls. The existing updater glyph retains its 18 px drawing box.
- The reply footer centers the model, access shield and context meter on the same line. The shield carries the permission in its accessible label, with red for full access, yellow for restricted mode and the neutral text color when the executor determines the access. The draft shield opens the permission menu. Attachment previews sit in one horizontally scrollable row inside the composer, above the input and its controls. Raster images show a thumbnail. Text files preserve indentation and line breaks in a short plain-text preview. Other files, folders and path references show their name and type. The slash menu opens above the composer. In the draft model menu, scroll the option list within the menu insets and keep search above it.
- `.am-icon-btn` is a square compact button; `.am-primary` the main action; `.am-danger` a destructive action.
- Status texts: `.am-status-good/-bad/-run/-wait`; dots: `.am-dot-run/-idle/-offline`.

Window-wide connectivity and launch warnings use the floating notification cards. Keep them right aligned. Move a card below the dialog close control if the two would overlap. Repeat results for the same download refresh the existing card.

Keep microphone, playback, attachment and send feedback with the affected composer. Use the same leading 18 px icon family for inline notices. A circled i indicates information, a check indicates success, a triangle indicates a warning and a circled exclamation indicates an error. Keep a text label with every icon. Use the progress glyph while work is running.

Default to automatic dismissal unless a preference was saved. Temporary outcomes share an eight-second duration in automatic mode. Center the leading icon and close glyph at equal distances from the card edges. Keep interactive notifications available during hover and keyboard focus. Follow the selected manual or off mode for optional cards. Do not hide required recovery commands. Progress follows its operation, validation follows its field, and task-edit acknowledgements and actionable updates retain their own dismissal logic. A button changing to Copied is local control feedback.

## Tooltips

Use the compact Statistics tooltip for window hints, including buttons, clipped labels, task metadata and paths. Use the borderless theme surface, small radius and compact type from D-294 and D-295. The shared component supplies placement, hover delay and keyboard focus behavior.

## Checking a change

Review interface changes in a running local preview of the real window assets. Start `node scripts/preview-window.cjs` and open the printed loopback address in the in-app browser. Use fictional data to try the affected interactions and refresh the preview as the changes are made. Share the live preview for design feedback.

Check the tasks, agents and server tabs, a dialog and a menu in both themes at 1100 and 600 px. Measure button and field heights against the 32, 28 and 24 px control tokens. Capture screenshots when needed for a verification report.

Standard dialogs share the 44 px header with 4 px vertical and 16 px horizontal padding. Dialogs that ask for a decision (`.am-alert`) use 16 px padding and a 12 px gap between the heading, text and actions. They use the standard 16 px section heading, muted text, the leaving or destructive choice on the left and the main action on the right. A destructive button (`.am-danger`) has red text on a soft red fill.

In a dialog or popover with an overflowing list, keep the title, search and filters in a fixed header. Scroll only the content below the header. Keep the scrollbar inside the content area, clear of the top edge and the rounded corners. The model picker and agent limits follow this pattern.

In My Network, append the server role after the computer name with a comma and muted text. Use the positive text color for online status and muted text for offline status. In My Network, match the sidebar row height and gap (33 px between single-line row centres at default size). Highlight a row on hover and keyboard focus. Give the update arrow its own hover and focus feedback. Keep management actions in My Network and version actions in both computer menus. Align action labels, status and version on the same left inset. Give both computer roster cards the standard 16 px side inset, 12 px above the heading, and an 8 px gap to the table. A visible table leaves an 8 px card inset below the final row, whose cells already include 4 px of padding. Align the computer roster under Name, Version and Status. Align the Name heading, computer icons and network group labels with the leading card inset. Align the Status heading and values with the trailing card inset. Align the Version heading with the values and add one control gap after the version column. Place the standard sidebar update arrow to the left of the installed version of an eligible peer. Use the same table in Team, with network group labels and a version when reported. Mark missing versions Unknown in both rosters. Omit update controls for team computers.

The limits popover remembers the selected computer and uses one borderless card per agent. Keep the usage label and percentage together at the trailing edge of each measured period. Reserve the provider heading for the name, plan and standalone status. Put the reset time under the corresponding 7 px track. Omit empty tracks for expired or unavailable readings. For an exhausted limit without a percentage, show red text and a last observation hint when known. Use the activity mark while checking initial sign-in. The popover dismisses on an outside click, including in an embedded chat pane.

Button hints use the compact radius, borderless light or dark surface, small shadow and 4 by 8 px padding. Separate label fragments with commas. Show the first hint after 250 ms of mouse hover and show nearby hints immediately for 500 ms after dismissal. Keyboard focus shows the hint immediately. Keep the archive toggle and filter at the same trailing inset.

Size the context popover to the tallest available panel and scroll long contents inside it. Check that the first row starts 16 px below the tabs even in the macOS web view. The limits and context popovers use `--am-space-4` (16 px) on every side. Compact menu item spacing belongs to action rows.

Use the common segmented control for task measurements, benchmark views, reporting periods and settings. Keep the moving selection free of outlines. Preserve visible keyboard focus. Fill a dedicated row for the statistics tabs. Leave the control compact alongside settings labels. Use the standard switch for each model variant, benchmark and profile setting. Lighten the switch on direct hover or keyboard focus. Keep row backgrounds and adjacent labels unchanged. Align all switches to the trailing edge of their list and place the profile label one control gap before its switch. Use the computer icon for the group heading and text only for model rows. Keep each name and level together on one line, followed by details in parentheses. Truncate with an ellipsis and expose the full text on hover in the picker and charts. Give model names about a third of a chart row. Keep scales and readings in the remaining two thirds, with missing results aligned to the trailing edge. Place a signed change before the scale so the scale stays still. Use equal-width model filters with right-aligned counts and full hover text. Inset the scroll area by the card radius. Show reasoning levels only for structured choices.

Text in a control is centred by eye, not by the line box: system fonts leave more room below the text than above it, so buttons, tabs, select fields and inputs get `--am-text-nudge` (4) as their top padding and none at the bottom. Measured: 11 px above the capitals and 11 below in a 32 px button.

The task sidebar uses a 4 px gap between New Task, Projects and the computer list. Projects starts on the icon column. Project folders show their current task total after the label whether expanded or collapsed, using the same muted numeral as the heading counts. An empty project shows zero once its list has loaded. Computer headings show the total when collapsed. Only outermost groups have a new task shortcut. The plus uses the row padding at the trailing edge and has a transparent hit area and appears on row hover or keyboard focus. Show it by default when hover is unavailable. Each task highlight starts at its nesting level. Task and archive buttons share 4 px vertical and 12 px horizontal padding. Both filters use a 16 px horizontal sliders icon in a compact button. The layers button groups tasks by computer, by project, by computer then project, or by project then computer. Folders and computers use the same 16 px box. Folder outlines use the action icon stroke throughout the window. Open and closed folders share a 20 by 16 drawing on a 24-unit grid, with a fixed tab and baseline. The closed front has a horizontal seam. In the open state the rounded front lip projects beyond the rear wall. Online computers use a muted server glyph. A slash and an accessible offline label identify disconnected computers.

In a split task workspace, place each tab directly above its conversation and divide panes with the standard rule. A drag highlights the half of the target pane that the moved conversation will occupy. Keep the standard thread, composer and bottom inset in every pane.

Extend the caption divider across the open archive when it is beside the file reader. Keep the archive toggle centered in the caption with the standard compact hover area.

Mutually exclusive settings pages can use `.am-segmented-tabs` with at least 16 px on either side of each label and a single inset indicator on a soft track. Only the indicator moves, over 160 ms after user input. Reduced motion switches it immediately. Use tab and tabpanel semantics, arrow-key navigation and a visible keyboard focus ring. Navigating between tabs changes the view only.

Use the same progress icon in computer rows, notifications, the installation dialog and component rows. Keep it through installation and restart, hide it on error and restore it on retry. An available download has a still muted arrow. During an active transfer or update, only the arrow moves down every 1.5 seconds. The tray stays still. Reduced motion keeps both paths still. Cancellable transfers show a cross on hover or keyboard focus. Align the API status with the explanatory text under the provider heading (T-525).

Speech voice packs use the same two-line rows, size column, transfer progress and neutral cancel action as dictation models. Both lists label ready files as downloaded. The voice selector above the list holds the playback preference. From the trailing edge, both lists place the transfer action first and size next. A downloaded voice has a sample button before its size on row hover or keyboard focus, always visible on touch screens and during its sample.
