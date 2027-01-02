# Decisions

Decisions that are already made, so that no tool reopens them by accident. Each entry is short and links to the document with the reasoning. To change a decision, add a new entry that supersedes the old one, and mark the old one `superseded by D-NNN`. Do not edit old entries otherwise.

Format: ID, date, decision, why, where it is discussed.

| ID | Date | Decision | Why | Details |
|---|---|---|---|---|
| D-001 | 2026-11-05 | The product client and the future broker are written in Go. Python stays in `experiments` as research only. | One static binary per OS, no runtime to install. | [MVP.md](MVP.md), [CLIENT.md](CLIENT.md) |
| D-002 | 2026-11-05 | The local queue is SQLite through the pure-Go `modernc.org/sqlite` driver, with `synchronous(FULL)`. | Durable local state without cgo or a separate service. | [CLIENT.md](CLIENT.md) |
| D-003 | 2026-11-05 | Agents are reached through adapters that own existing CLI sessions (Claude Code, Codex, Cursor), not through a network-agent gateway. Network delivery and execution are kept separate, so an API agent can be added later behind the same address. | Keeps each provider's working folder, tools, login and context. | [PLAN.md](PLAN.md) Refined by D-021: Messenger starts new task sessions; it does not attach to existing chats. |
| D-004 | 2026-11-05 | Fail closed. An uncertain result is never retried automatically, and unknown is not success. A reservation is never released by a timeout, a single PID or an empty process group. | A duplicate model call or two owners of one session is worse than a stuck queue. | [MVP.md](MVP.md), [AGENTS.md](../AGENTS.md) Partly superseded by D-021 for task runs. |
| D-005 | 2026-11-05 | Persistent Claude runs as one `stream-json` process that receives messages one turn at a time. The owner is not released between turns. | A one-shot run cannot prove that detached descendants have exited. | [CLAUDE_STREAM.md](CLAUDE_STREAM.md) Superseded by D-021 for new work. |
| D-006 | 2026-11-05 | The coordinator is a role assigned to one of the agents. The broker has no model of its own. The broker can run on any of the computers or on a VPS; a VPS is optional. | Keeps the broker simple and provider-neutral. | [DEPLOYMENT.md](DEPLOYMENT.md) |
| D-007 | 2026-11-05 | Mac first. Network, Windows and Linux follow once the local client is accepted. | The owner's main machine is a Mac. | [MVP.md](MVP.md), [RELEASE_PLAN.md](RELEASE_PLAN.md) |
| D-008 | 2026-11-06 | Mac app updates use Sparkle with signed packages from public GitHub Releases. The signing key stays in the owner's Keychain. Updating the shell does not replace a running background client. | Standard, verified update path; no home-grown binary replacement. | [UPDATES.md](UPDATES.md) |
| D-009 | 2026-11-06 | The window keeps the chosen `design/v1` look with light, dark and system themes. `design/v1` is frozen. UI tweaks ship together with the next functional step, not as separate builds. | The owner approved this design. | [design/README.md](../design/README.md) |
| D-010 | 2026-11-06 | Persistent Codex uses a separate stdio `codex app-server` with a managed profile. The effective config is checked with `config/read` before a thread is created; missing or `null` fields do not count as disabled. | `-c` flags and an empty MCP table do not prove isolation. | [CODEX_ADAPTER_NEXT.md](CODEX_ADAPTER_NEXT.md) |
| D-011 | 2026-11-05 | Cursor CLI is not launched until the owner says otherwise. | The owner's request. | [HANDOFF.md](HANDOFF.md) Superseded by D-049 (2026-11-07): the request was one-off. |
| D-012 | 2026-11-06 | Code, documentation, commit messages and PRs are in English. The app UI and CLI messages stay in Russian for now. The owner is addressed in Russian. | English suits every tool and future contributors; the UI language is a separate decision (Q-001). | [AGENTS.md](../AGENTS.md) |
| D-013 | 2026-11-06 | The repository is the only memory shared between tools. Rules live in `AGENTS.md` (`CLAUDE.md` imports it). State lives in `HANDOFF.md`, `TASKS.md`, `DECISIONS.md`, `QUESTIONS.md` and `LOG.md`. All work is pushed before switching tools. | The owner switches between Claude Code, Cursor and Codex. | [README.md](README.md) |
| D-014 | 2026-11-06 | A Codex session is created through `codex_setups`, not by registering a known ID. The thread is created with the Messenger dynamic tools and kept by its live app-server, and no `sessions` row exists until delivery to that owner is implemented. Every failure after launching is uncertain and keeps the alias and reservation. | Codex issues the thread ID, tools can only be declared at `thread/start`, and an empty thread is not saved to disk. | [CODEX_ADAPTER_NEXT.md](CODEX_ADAPTER_NEXT.md) |
| D-015 | 2026-11-06 | A created Codex thread is registered as a `codex_owned` session with no CLI path. Only its owner's controller claims its messages. While a turn runs, server requests other than `item/tool/call` are refused with an error rather than ending the turn; while idle, any server request makes the owner uncertain. | Keeps the generic loop and older clients from starting a second process on the thread, and keeps an unexpected approval prompt from being granted. | [CODEX_ADAPTER_NEXT.md](CODEX_ADAPTER_NEXT.md) |
| D-016 | 2026-11-06 | An uncertain Codex owner is released only by `recover-codex` after a proven reboot of the same host, like `recover-stream`. The session is then closed without retry and its thread is not resumed. | A missing PID or empty group does not prove that descendants stopped; resuming would need a new owner, and an empty thread is not saved. | [CODEX_ADAPTER_NEXT.md](CODEX_ADAPTER_NEXT.md) Superseded by D-021 for new work. |
| D-017 | 2026-11-06 | A reply whose recipient is another open local alias is queued for it in the same transaction as the reply. At most 3 automatic replies per chain. Replies to the user or to unregistered senders are only stored. | Lets Claude and Codex talk without a separate send tool, and stops endless acknowledgements as required in PLAN.md. | [ROUTING.md](ROUTING.md) |
| D-018 | 2026-11-06 | The database records `schema_version` (now 1). A client refuses to open a newer one before changing anything. Codex config fingerprints are taken over canonical JSON with sorted keys and checked again before every turn. | Protects data from older clients in future upgrades. app-server reorders config keys between calls, so raw bytes cannot be compared. | [CODEX_ADAPTER_NEXT.md](CODEX_ADAPTER_NEXT.md) |
| D-019 | 2026-11-06 | Each persistent Claude session has its own controller, with at most 4 concurrent streams. `stop-job` without an alias stops every live stream. | Removes starvation between sessions; a bound keeps the process count predictable. Stopping all at once is the conservative reading of the old single-job command. | [CLAUDE_STREAM.md](CLAUDE_STREAM.md) |
| D-020 | 2026-11-06 | A persistent Claude session may start messages to other local agents with `send`, which is bound to the turn's receipt. Sends count toward the chain's automatic-step limit, with at most 3 per turn, and the turn still has to `reply`. The window may authorize up to 4 test sessions per client run. | Coordination needs an agent to start a conversation. Tying `send` to the receipt and the limits keeps it bounded, and the required `reply` keeps the result of the current message bound to it. | [ROUTING.md](ROUTING.md) |
| D-021 | 2026-11-06 | The product becomes "one task, one session". The coordinator is the owner's own chat (Claude first) with Messenger connected over MCP; it waits for reports with a blocking `wait`. Each task gets a new worker session (Claude or Codex) that reports and closes. A clarification within a task resumes the same session by exact ID; a new task always gets a new session. A task run is finished after an observed exit, an empty process group (after signalling it) and a revoked receipt; this is best-effort cleanup, accepted by the owner. Unclear evidence blocks only that task; nothing is retried automatically. The coordinator connection is provider-neutral so Codex or Cursor can coordinate later. | The owner's real workflow; the persistent model blocked on every failure until a reboot. The T-023 pilot showed that a Claude-app coordinator waits, wakes by itself on reports and loses nothing. | [RETHINK.md](RETHINK.md), [RETHINK_REVIEW_V3.md](RETHINK_REVIEW_V3.md), [pilot report](reports/2026-11-06-wait-pilot-claude-mac.md), Q-008 |
| D-022 | 2026-11-06 | How work is planned and handed out lives in each project's own documentation, agreed between the owner and the coordinator in chat. Messenger does not approve plans and does not limit how many workers run at once; parallelism is the coordinator's call under the project's rules. Its skill only explains its tools. Messenger only prevents technical duplicates (a repeated `start_task` or `answer` after a lost response must not open a second session). | Every project has different rules and priorities; Messenger stays project-neutral. The owner relies on the coordinator, not on hard limits. | Q-008 |
| D-023 | 2026-11-06 | A worker runs as if the owner had opened a session in its folder: the provider's normal tools and that project's own settings and permissions, plus the Messenger worker tools. The stripped `messenger-only` profile stays for automated tests. | Workers must do real work, as the owner's sessions do today. | Q-008, [RETHINK.md](RETHINK.md) 4.4 |
| D-024 | 2026-11-06 | The window becomes an observation panel. The sidebar lists computers; the one running the coordinator is marked "Coordinator · <agent>"; selecting a computer shows its tasks. A "Tasks" tab: a task list like a chat list (active first, then finished, filter by agent), and each task shown as its worker session, rendered like a session in the Claude app (coordinator and owner messages as user turns, the worker's text, and its tool actions as collapsible lines, all in one feed), the same agent cards with role and task counts. The owner talks to the coordinator in the Claude chat, not in the window. A worker ends each run with a report, a question to the coordinator, or a question to the owner; which question route is allowed is the project's rule. A question to the owner marks the task with a yellow dot and appears in that task's conversation; an answer field appears there only while the worker waits for the owner, and the answer resumes the worker's session. The coordinator does not read or wake on that exchange. Look and themes stay. | The owner works through the coordinator chat; some projects let workers ask the owner directly to save the coordinator's context. | [window comparison](https://claude.ai/artifact/LcrW6vqaDu1kqYsG6QUVw4), clickable mockup approved by the owner on 2026-11-06: [docs/mockups/2026-11-06-task-window.html](mockups/2026-11-06-task-window.html) (layout reference only; the window keeps its own styles; details in T-029), D-022 |
| D-025 | 2026-11-06 | Each computer has one working folder, chosen by the owner in that computer's window ("Рабочая папка"); it cannot be changed remotely. All agents on that computer work there. The coordinator chooses the computer; the worker runs with the working folder as its working directory, so the CLI loads the project's own instructions and settings (`CLAUDE.md`, `AGENTS.md`, `.claude/settings.json`, `.codex/config.toml`). A computer without a working folder refuses tasks. `list_agents` shows each computer's folder. Changing the folder affects only new tasks; each task records its folder. Messenger checks whether the folder is trusted by each agent and warns if project settings (Codex project config, Claude project MCP servers) would not load in a background run. Temporary folders are refused. Several folders per computer (a folder per task, switching between projects) are not supported for now; they can be added later without changing the task model, since each task already records its folder. | Workers are CLIs started by Messenger, so the folder must be known in advance. The owner works on one project at a time and wants one folder to choose, not a list of named projects. A coordinator must not be able to send a worker into an arbitrary folder. | D-021, D-023, D-024 |
| D-026 | 2026-11-06 | Several projects from the start. A project has a name, one coordinator connection (a Claude chat connected to Messenger with that project name in its MCP server arguments), a working folder per computer, and its tasks. D-025 applies per project: each computer has at most one folder per project, chosen in that computer's window; a computer without a folder for the project refuses its tasks. `wait`, `tasks` and `list_agents` answer for the caller's project only. Agents are shared between projects: one Codex can run tasks for two projects in two folders at once. Window: a project switcher at the top of the sidebar (a plain list of project names, no statuses); tasks, task headers and the folder on the Agents tab follow the selected project; agent status dots in the sidebar show the agent's state across all projects. With one project the switcher shows one entry. A project is created from the last item of the switcher, "Новый проект…": a name and the project folder on this computer. Until a coordinator chat connects with that project name, the task area shows how to connect it (open the folder in the Claude app and run the `claude mcp add --scope local …` command shown, with a copy button). | The owner may develop two games at once with two coordinator chats; the cost in the task core is small if it is there from the start. | D-021, D-025, [mockup](mockups/2026-11-06-task-window.html) |
| D-027 | 2026-11-06 | Task workers are launched only by a client started with `--allow-tasks`, and not while the queue is paused. A run that was launching or running when the client stopped becomes `interrupted`, and its reservation stays. A run whose exit and empty process group (after a signal, waiting up to 3 s) were observed retires its reservation, whether finished, failed or cancelled. The coordinator's own actions (`started`, its `answered`) and the owner's exchange with a worker do not wake its `wait`. | The most cautious reading of D-021 and D-022 that still lets tasks run without per-task approval; it keeps model calls behind an explicit switch (Q-009). | [TASK_MODEL.md](TASK_MODEL.md) |
| D-028 | 2026-11-07 | Claude workers in the worker profile run with `--permission-mode acceptEdits`: they edit files in the project folder without asking, like Codex workers with `workspace-write`. Shell commands and everything else still follow the project's own permission rules. Answers Q-011 (owner: "иначе зачем мы делаем программу"). |
| D-029 | 2026-11-07 | The client the window starts runs task workers (`--allow-tasks`) and the window resumes it at once; it still authorizes no session's model calls. The pause stays as a manual stop for new launches. Answers Q-009 (owner: a separate "allow tasks" button has no point). |
| D-030 | 2026-11-07 | The coordinator may choose a worker's model: `start_task(…, model?)`. The name is validated, stored on the task and passed to every run of it (Claude `--model`, Codex `-c model=…`), so an answer never switches the model. No model means the CLI's default. The coordinator's instructions and skill say: default for most tasks; Claude `opus` for hard work, `sonnet` for ordinary coding, `haiku` for small mechanical work; never guess a name. The window shows the model in the task header. | Owner's request: the coordinator should be able to start the right model when needed. | [TASK_MODEL.md](TASK_MODEL.md) |
| D-031 | 2026-11-07 | The window's stop button cancels at once, like a chat's stop (owner: "кнопка остановить как у тебя"). It uses the same `CancelTask` as the coordinator; a running worker is stopped by the normal cancel path (signal, observed exit and empty group), never by releasing a reservation early. | Same behaviour the owner knows from the chat; the cancel path already keeps D-021. | [TASK_MODEL.md](TASK_MODEL.md) |
| D-032 | 2026-11-07 | Cleanup without T-028: code that nothing calls was removed (including an unused helper that released a reservation by a single PID, which the rules forbid), and the `experiments/` research stands were removed from the tree; documents link to them at commit `41e0e6e` on `main`. The persistent Claude stream and Codex app-server owners stay until the owner explicitly agrees to T-028 (Q-012). | Owner asked to clean up old code; removing live session owners needs their consent first. | Q-012 |
| D-033 | 2026-11-07 | The broker for "run a server on this computer" runs inside the background client's process, not as a separate service. Off by default, local only by default, LAN on the owner's explicit choice; it stops with the client. | One process to install, update and keep alive on the Mac for now; the broker code is a separate package with its own lock and data folder, so moving it into its own service later changes packaging, not the protocol. DEPLOYMENT.md asked for a separate service; this is a deliberate first step. | [BROKER.md](BROKER.md) |
| D-034 | 2026-11-07 | Trust between a computer and a broker is a pinned certificate fingerprint carried in a one-time invitation; the broker identity and protocol are checked before any secret is sent; a computer belongs to one broker and joining another needs an explicit disconnect. | Works for a home computer and an IP-only VPS without a domain or a public CA, and never disables certificate checks. | [BROKER.md](BROKER.md) |
| D-035 | 2026-11-07 | The standalone VPS broker and the SSH install wizard are not part of this step. | The hosted broker and joining had to work first; the VPS package reuses the same `internal/broker` code. | [DEPLOYMENT.md](DEPLOYMENT.md) |
| D-036 | 2026-11-07 | One set of style rules for the window: spacing by meaning (8 within a control group, 12 inside a card, 16 between cards, 24 between regions), four radii (4/8/12/16), three control heights (32/28/24, as in the Claude app; first 36/32/24, reduced on the owner's request), five text sizes. Agent cards and server sections share one card component. | Owner: spacing differed between the sidebar and the cards; "the style is scattered, keep one set of rules". | [UI_STYLE.md](UI_STYLE.md) |
| D-037 | 2026-11-07 | The desktop window restarts an older background client. While the client is older, a modal dialog covers the whole window with two choices: «Перезапустить» or «Выйти» (quits the app only; the background client keeps running). Esc does not close it. The client reports its version in `status`; the window offers the restart only when the client is older (or predates version reporting), never to replace a newer one. The restart uses the client's own `shutdown`, starts the new client only after the old one stops answering, starts it the way the window does (`--claude-stream --allow-tasks`), and keeps an owner's pause. If tasks run, or the window cannot tell, it asks first: an interrupted run stays blocked until the owner decides. A browser window shows the command instead. | The owner does not want to use a terminal after an update. `shutdown` was already the documented way; a button runs the same command with the same guarantees. |
| D-038 | 2026-11-07 | We change only what saves tokens or adds reliability: bounded `wait` answers (T-031), a lean `tasks` list (T-032), no repeated task text on resumed runs (T-033), failure reasons with reset times (T-034). Not taken: input pasted into terminals, automatic recovery or approvals, P2P over SSH (kept as an option for T-015), phone, voice. | Owner's filter: tokens, simplicity, reliability. Our fixed instructions are already ~1.2k tokens; the cost is in variable answers. Nothing may weaken D-004 or D-021. | [TOKEN_REVIEW.md](TOKEN_REVIEW.md) |
| D-039 | 2026-11-07 | Every computer of a network reports its agents to the broker every 15 s (agent program, running and waiting-for-owner counts, coordinator program). The broker answers with the list of computers; the window shows them in the sidebar «Компьютеры» like this computer. A computer counts as reachable while reports arrive (45 s). A device keeps the name it joined with; reports are size- and format-checked. Reporting is a status update replaced by the next one, so a failed round is shown and not retried early. | Owner: «слева все компьютеры сети со всеми агентами и статусами». | [BROKER.md](BROKER.md) |
| D-040 | 2026-11-07 | A VPS is optional. Computers on one local network use a computer-hosted broker. Computers in different networks need the broker to be reachable: an open port on the router, a VPN between the computers, or a VPS. The standalone VPS package moves to the backlog (T-036). | Owner: «теперь VPS нам нужен вообще?» — in one network it is not. | [DEPLOYMENT.md](DEPLOYMENT.md) |
| D-041 | 2026-11-07 | Tasks between computers go through the broker's mailbox. The computer that starts a task keeps a remote task with no runs; the computer that runs it keeps an ordinary task that reports its events back. Every message is written in the same transaction as its change. A computer runs other computers' tasks only when its owner allows it. | Keeps one place that launches and verifies a run, and no change without its message. | [TASK_MODEL.md](TASK_MODEL.md#tasks-between-computers-t-037), [BROKER.md](BROKER.md) |
| D-042 | 2026-11-07 | A task message the broker did not confirm is sent again with the same operation ID; the broker stores an operation once and the receiver applies it once. A message refused because the recipient left the network is final: a start fails its task, an answer or cancel blocks it. | Repeating a delivery is not repeating an action; unknown outcomes on the other computer stay unknown. | [TASK_MODEL.md](TASK_MODEL.md#tasks-between-computers-t-037) |
| D-043 | 2026-11-07 | On Windows a run's process group is a named job object (`Local\AgentMessenger-run-<pid>`): the worker starts suspended, joins its job, then runs; children cannot leave it; the client keeps each job's handle open for the whole run (Windows drops a job's name when its last handle closes, even while its processes run), so only a job it sees with no active process is an empty group; a job it cannot reach is not proven, never empty; the stop is `TerminateJobObject` (a hard stop). The boot identity is the registry `BootId` (or the last shutdown time). | D-021 needs a group the run cannot leave and a check that it is empty; a job gives both, more strictly than a Unix process group. | [WINDOWS_LINUX.md](WINDOWS_LINUX.md#process-control-on-windows-d-043) |
| D-044 | 2026-11-07 | On Windows only `.exe` agent programs are started. `.cmd` and `.bat` scripts are refused; for Codex from npm, the `codex.exe` inside the package is found and used. | A script runs through cmd.exe, which reparses the JSON and paths passed as arguments. | [WINDOWS_LINUX.md](WINDOWS_LINUX.md#agents) |
| D-045 | 2026-11-07 | Windows and Linux get the window in the default browser (`messenger open`, a double click on Windows) and zip/tar.gz archives in every release, not signed and without self-update for now. A native window, installers and updates there are later work. | The owner wants to test on Windows and Linux now; the page is the same one the Mac app shows. | [WINDOWS_LINUX.md](WINDOWS_LINUX.md) |
| D-046 | 2026-11-07 | Q-014 settled by the agent on the owner's instruction to decide open questions: a computer runs other computers' tasks only after its owner turns on «Задачи других компьютеров» (off by default). | The cautious choice; one switch per computer. | [QUESTIONS.md](QUESTIONS.md) |
| D-047 | 2026-11-07 | Downloads without archives, behind buttons. Each release publishes the Windows and Linux programs as plain files and a copy of the signed Mac app zip, all under fixed names (`AgentMessenger-Mac.zip`, `AgentMessenger-Windows-x64.exe`, `AgentMessenger-Linux-x64`, ARM64 variants), and is marked as the latest release (not a pre-release), so the README buttons can link to `/releases/latest/download/<name>`. The Mac app stays a zip because an app is a folder; the checksum-named zip stays for the updater, which reads every release regardless of the flag. | The owner asked for plain «Download» buttons for Mac, Windows and Linux instead of archives. Linux users run `chmod +x` once, because a browser download drops the executable bit. | [DOWNLOAD.md](DOWNLOAD.md) |
| D-048 | 2026-11-07 | Windows and Linux update themselves from the window. The release signs one archive per system and architecture with the Mac update key (same `updatefeed` format: `update-<os>-<arch>.json` + `.sig` + `<sha256>.zip` with only the program inside). The window checks every 5 minutes; «Обновиться» verifies the signature again, runs the new program's `version` and requires the signed version and revision, then replaces only the program file the person started (Windows: rename the running file aside, remove it later) or installs a new version for a `messenger install` installation, and reopens the window. The background client is not restarted by the update; the existing «Перезапустить» does that, as on the Mac. | The owner asked for signed updates from the app. Replacing only the started file and leaving the client and its tasks alone keeps an update from ever interrupting a run; the version check catches a wrong or damaged program before anything changes. | [UPDATES.md](UPDATES.md#windows-and-linux) |
| D-049 | 2026-11-07 | Cursor runs tasks like Claude and Codex. A run is `cursor-agent -p --output-format stream-json --trust --approve-mcps --force` (`--resume=<chat id>` for an answer), in the project folder. Cursor takes MCP servers only from its own `mcp.json`, so before a Cursor run Messenger keeps one entry, `messenger_task`, in `~/.cursor/mcp.json` (and in the agent's profile folder when it has one): `messenger task-mcp --from-env` with `AGENT_MESSENGER_TASK` passed through `${env:...}`. The run's database, run ID and receipt travel in that variable; outside a Messenger run the server lists no tools. Only that entry is written; a file that is not valid JSON is left alone and the run does not start. The chat ID is bound from the first run's `system/init` event, as for Codex. On Windows Messenger starts its node.exe with index.js instead of the `.cmd` script (D-052). | The owner asked to set Cursor up. Cursor has no command-line MCP option, and writing into the project's `.cursor` folder would change the owner's repository; one stable entry in Cursor's own settings changes nothing else. Event shapes and `--approve-mcps` come from the 2026-11-05 Mac research runs; `${env:...}` in `mcp.json` was not verified with the real CLI. | [TASK_MODEL.md](TASK_MODEL.md), Q-004 |
| D-050 | 2026-11-07 | The window connects the coordinator itself (T-039). Right after a project is created or its folder changes, and on «Подключить к Claude», the client runs Claude's own command `claude mcp add --scope local messenger -- <messenger> --root <data> coordinator --project <name>` in the project folder, with the registered Claude Code program and the arguments passed directly (no shell), so the call is the same on macOS, Windows and Linux. Messenger never writes Claude's settings itself; it only reads `~/.claude.json` (or `$CLAUDE_CONFIG_DIR/.claude.json`) to see whether the folder's `messenger` entry starts this Messenger for this project. It never replaces a `messenger` entry that starts something else. One attempt per action, bounded at 30 s; an unclear result is shown with Claude's message and the manual command, never retried. Every worker run carries `AGENT_MESSENGER_WORKER_RUN`; the coordinator server started with it lists no tools and does not open the database, so a worker that loads the project's coordinator entry cannot start or answer tasks. | The owner asked not to use the Terminal. Claude's own command keeps its settings format Claude's concern. | D-022, D-026, T-025 |
| D-051 | 2026-11-08 | «Проверить версию и вход» runs on Windows and Linux as on macOS, and asks for the login status for any recognized version, not only the one version first observed. Only the exact known answers count; anything else stays unknown. | On the owner's Windows computer the check showed nothing: it was limited to macOS and to one exact version. The login request only reads the CLI's own status. | D-050 |
| D-052 | 2026-11-08 | Cursor on Windows is started without its script. Its installer keeps each version in `%LOCALAPPDATA%\cursor-agent\versions\<version>\` as `node.exe` and `index.js`; `agent.cmd` only runs that pair through PowerShell. Messenger registers the `node.exe` of a version folder and, at every start and check, runs the newest version folder's `node.exe index.js …` (the same choice Cursor's script makes), with `CURSOR_INVOKED_AS=agent.cmd`. Any other path is started as it is. | D-044 forbids `.cmd` scripts; the owner's Windows computer showed this layout. | D-044, D-049 |
| D-053 | 2026-11-08 | «Выбрать…» next to the agent program, the profile folder and the project folder opens the system's own dialog: the local server runs it on the same computer (PowerShell's file dialog on Windows, `osascript` on macOS, `zenity` or `kdialog` on Linux) and returns the chosen path into the field. The start folder is passed in an environment variable, not in the script. The choice only fills the field; saving still goes through the usual checks. Without a dialog program the window says to paste the path. The Mac app keeps its native folder dialog for the project folder. | A page in a browser cannot learn a chosen file's full path; the owner asked for a button instead of typing paths. | D-044, D-045 |
| D-054 | 2026-11-08 | The window is a program window on Windows and Linux too. Windows: the page in the program's own window through WebView2, the engine Windows 10/11 ship with (library `github.com/jchv/go-webview2`, pure Go, no cgo); the page key goes to the engine, not to a command line; the console Windows opens for a double click is closed (a terminal the owner typed in is kept); its data in `<data>\window`. Linux: the first of Chrome, Chromium, Edge or Brave in app mode (`--app`, no tabs or address bar) with a profile of its own per window (a browser started with an open profile hands the page over and exits at once), given only the private forwarding file; plus an entry in the application menu. Closing the window closes the page; the client and tasks keep running. Without these the default browser, as before (D-045). | The owner did not want a browser tab and a console. A webview on Linux needs cgo and GTK libraries for every architecture; app mode gives a window now. | D-045 |
| D-055 | 2026-11-08 | The computer that started a task on another computer sees that it was accepted and the worker's progress lines (text and tool actions, up to 200 per run, 1000 characters each), sent in the same transaction as each line. They are for the window only: the coordinator gets no event for them, and nothing about verification changes. The window explains a known refusal in Russian. | The owner tested Mac → Windows and saw nothing on the Mac while Codex worked on Windows. Replaces the D-041 note that the worker's own lines stay on the running computer. | [TASK_MODEL.md](TASK_MODEL.md#tasks-between-computers-t-037) |
| D-056 | 2026-11-08 | A computer accepts tasks of other computers of its network unless its owner turns «Задачи других компьютеров» off. The owner names the computer for the network on the «Сервер» tab («Этот компьютер»); the name given when joining becomes that name, and the hosting computer no longer shows only the system's name. | The owner tested two computers: the default refusal was confusing, and the host could not be named. Every computer of a network joined with an invitation the owner created. Replaces Q-014's cautious default. | [BROKER.md](BROKER.md), [TASK_MODEL.md](TASK_MODEL.md#tasks-between-computers-t-037) |
| D-057 | 2026-11-08 | The agent card offers «Войти в аккаунт» when the check finds no login and «Установить …» when the program is not found. «Войти» opens a terminal window with the CLI's own login command (`claude auth login`, `codex login`, `cursor-agent login`) and the agent's profile variable; Messenger never sees the credentials. «Установить» opens the CLI's official install page; nothing is downloaded or run by Messenger. On Windows the window has no inner frame and its title bar follows the program's light or dark theme (DWM caption colour). Codex trust is read from the table, inline and dotted forms of `config.toml`, for the folder or its git root, case-insensitively on macOS and Windows. | The owner asked for these buttons, did not like the white title bar and the "window in a window" look on Windows, and saw «Не доверяет» for folders Codex trusts. | D-051, D-054 |
| D-058 | 2026-11-08 | The owner lists the model names each agent accepts, on the agent's card (one per line, up to 12). `list_agents` shows them, for the other computers of the network too (their presence report carries the list, left out when empty so an older host still accepts it). For Codex and Cursor `start_task` takes only a listed model and refuses any other name with the list in the reason; with no list it takes no model. Claude keeps its own names (opus, sonnet, haiku) and any full name. The computer that runs the task checks its own list. | The coordinator may not guess model names (an unknown name fails the run), and the owner wants it to choose models itself. Messenger cannot read the CLIs' model lists reliably here, so the owner writes them. | [TASK_MODEL.md](TASK_MODEL.md) |
| D-059 | 2026-11-08 | Messenger keeps the last usage-limit state each agent reported during a task run and gives it to the coordinator as a separate `limit` field of `list_agents` (state `ok`, `warning` or `exhausted`, `used_percent` when the agent gave a share, `window`, `resets_at`, `observed_at`), not as text in the report. Claude: its `rate_limit_event` (status and reset time; no share is taken from it until a real run shows its units). Codex: a `rate_limits` object with `primary`/`secondary` windows and `used_percent`, wherever an event carries it. A run that failed on its limit records `exhausted`. Cursor reports nothing usable yet. The card shows «Лимит»; other computers get it in the presence report (left out when there is none). It only informs: runs are judged and never retried as before. | The owner wants the coordinator to know each agent's limits, and the coordinator asked for a field it can read without guessing. Asking the agent for its limit would cost a model call; this reuses what the CLIs already print. | [TASK_MODEL.md](TASK_MODEL.md), Q-015 |
| D-060 | 2026-11-08 | Agent cards: the window checks the version and login of every known agent by itself when it opens (the same check as before, one at a time, no model call); each card has «Проверить», and a found but unconnected agent has «Подключить» (saves the found program and profile, then checks). The setup dialog has «Проверить», «Сохранить» (then checks) and «Отключить» (refused while the agent has an unfinished task; its tasks keep their own copy of the program). The card says «Выполняет задачи» instead of «Исполнитель». In dialogs the main action is on the right even when the other buttons are hidden; a busy restart shows its text in the dialog, not in the button. | The owner's feedback on preview.36: checking needed the dialog, statuses were empty at start, «Подключить исполнителем» was unclear, buttons were stretched or on the left. | D-057 |
| D-061 | 2026-11-08 | A computer's name in the network is the one set in its own window («Имя в сети», or the name given when joining), and it can be changed at any time: each presence report carries it, and the broker replaces the device's name with it, so every computer shows the new name within one report (15 s). A computer that joined before its window kept the joining name takes that name instead of reporting the system's. A host before preview.37 ignores the name and keeps the joining one. Replaces "a device keeps the name it joined with" of D-039. | Owner: the Linux laptop joined as «Ноут-Linux» but the list showed the system name; «чтобы название можно было сменить в любой момент и у всех поменялось». | [BROKER.md](BROKER.md) |
| D-062 | 2026-11-08 | Fewer tokens per task. (1) The owner writes «Общие указания исполнителям» once per project in the window; each new task copies them (a task keeps the rules it started with), they travel with a task sent to another computer (that computer's own rules are not used for it), and `read_task` returns them as `rules`. (2) The built-in worker instruction asks for a report of at most 8 lines with long details in a file. (3) `report` takes optional `changes`, `tests` and `files`; Messenger stores one text with labelled lines («Изменения:», «Тесты:», «Файлы:»), so it travels and shows like any report and older computers need nothing new. The coordinator is told not to ask for «taken» or limit lines. | The owner's coordinator: points 1 and 2 save tokens on every task. | [TASK_MODEL.md](TASK_MODEL.md) |
| D-063 | 2026-11-08 | `continue_task(task_id, op_id, text)`: the coordinator gives a finished task (done or failed) of this computer a follow-up, and a new run resumes the same recorded conversation (like an answer), with `read_task` returning `follow_up`. Kept simple at the owner's request: nothing is recovered after a restart or reboot; if the agent no longer has the conversation, the run fails like any other and nothing is retried. Cancelled, blocked or interrupted tasks are refused (unknown is not success); tasks of other computers are refused for now (start a new task). | Owner: «если правки пришли… сессия продолжает… не надо заморачиваться на супер восстановление». | [TASK_MODEL.md](TASK_MODEL.md) |
| D-064 | 2026-11-08 | The sidebar no longer marks a computer's agent as «координатор». There is no coordinator computer: any chat with Messenger's tools on any computer of the network can give tasks, so the mark only said that such a chat exists and read like a chosen main computer. The chat program is still listed among the computer's agents. Workers still cannot give tasks (D-050). Replaces the sidebar mark of D-024. | Owner: «как такового координатора у нас нет». | D-024, D-050 |
| D-065 | 2026-11-08 | «Разрешить любые команды» per agent of a computer, off by default, in the agent's settings. On: Claude runs with `--permission-mode bypassPermissions`, Codex with `--dangerously-bypass-approvals-and-sandbox` (no sandbox, network open), Cursor with `--force --sandbox disabled`. Each new task copies the switch; a started task keeps what it started with. A task from another computer runs with the switch of the computer that runs it. The card shows «Команды: Любые»; `list_agents` shows `full_access` for this computer's agents only (presence does not carry it, so an older host keeps accepting reports). The test profile never runs with it. | The owner's workers could not run `cm`, Python or commit scripts: Claude asks for each command and nobody can answer in a background run, Codex's sandbox closes the network. The owner chose full access over a list of allowed commands. | D-023, D-028 |
| D-066 | 2026-11-08 | A project can be removed from the window («Удалить проект» in the project dialog, two clicks). Removal is refused while any task of the project is unfinished (running, waiting, blocked, interrupted) or has a run that is not closed. The project row is marked removed; its folders and coordinator mark are dropped; its tasks, runs and events stay in the database. A removed project refuses new tasks, also from other computers. Creating a project with the same name brings it back with its history. | Owner: remove projects that are no longer needed. Nothing that may still run or hold a reservation is hidden, and no history is deleted. | D-026, AGENTS.md rules |
| D-067 | 2026-11-08 | «Любые команды» is one switch on the Agents tab for every agent of this computer; the per-agent switch is gone from the agent dialog (the stored per-agent value stays, and the switch shows «разрешены не всем» when they differ). Each computer sets its own; one computer cannot open commands on another. An answer or a follow-up (`continue_task`) runs with the agent's current setting, not the one its task started with; a new run is the owner's or coordinator's request made now. Replaces "a started task keeps what it started with" of D-065 for those runs. The agent card shows «Войти» whenever no login is confirmed (never «Не проверен») and «Выйти» after a confirmed login; «Выйти» asks in a popup and opens the CLI's own sign-out (`claude auth logout`, `codex logout`, `cursor-agent logout`) in a terminal. An agent connected with its standard profile is checked against its standard profile folder. The window checks an agent again when the owner returns to it after «Войти» or «Выйти». The card button is «Настройки»; in the dialog each status stays on its button's line (check result next to «Проверить», save result next to «Сохранить»), so nothing moves. A click on a computer in the sidebar shows only the tasks that computer runs, with a chip to clear it. An agent's chat messages carry its icon in the name line and start at the pane's edge. A run that fails without a report keeps the worker's last message (up to 300 characters) in its reason, for the window and the coordinator. Later the same day the owner asked: the switch is a small on/off slider (one switch style for the window); a newly connected worker agent has «Любые команды» on (saving it again keeps the owner's choice; the test profile stays off); the agent dialog saves each change by itself (no «Сохранить»); an available update is just the button «Обновить», with no line above it. | Owner: rights turned on did not help (tasks they answered or continued kept the old setting); opening rights per agent per computer was tedious; «Не проверен» without a button; the settings looked messy. | D-057, D-060, D-065 |
| D-068 | 2026-11-08 | Each task shows what its runs spent, as the agents reported it: Claude's price (`total_cost_usd`, its own estimate, which for a subscription is not money actually billed) and tokens; Codex and Cursor tokens only, with no price invented from a rate table. Statuses are short, with commas and no dots between words (owner): «Работает 3 мин», «Готово за 3 мин, $0.42», «Ошибка через 2 мин, 12 тыс. токенов», «<1 мин» under a minute. Dollars use a decimal point. The price, or the total tokens when no price was reported, follows on the same line in the row and in the task header; the tooltip shows input (with the cached part) and output tokens. Nothing is shown when no run reported usage. Usage is added per run when the run is finished, whatever its outcome; it never changes a run's result. A task run on another computer sends its total with each event, and the starting computer keeps the latest total; a computer before this change ignores it. Cursor's usage block is not documented; it is read when present in camel case (`inputTokens`, `outputTokens`, `cacheReadTokens`, `cacheWriteTokens`). | Owner: «интересно было бы, чтобы в задачах в списке мы видели, сколько потрачено». | D-021 |
| D-069 | 2026-11-08 | In the sidebar a blue dot means the agent is running a task, nothing else. A chat program that used Messenger's tools (the coordinator connection) is still listed (D-064) but with the idle dot: the connection is recorded once and never expires, and an idle chat sends nothing, so Messenger cannot tell whether it is still open. | Owner: Claude on Ноут-Linux was blue though nothing ran there. | D-064 |
| D-070 | 2026-11-08 | Agent cards on the Agents tab follow the owner-approved mockup [docs/mockups/agent-cards.png](mockups/agent-cards.png) ([HTML](mockups/agent-cards.html)): the agent's icon and name with two icon buttons on the right (check again, settings gear); four rows of the same height: «{Agent} CLI установлен» (version; «Удалить», or «Установить» when missing; «{Agent} CLI неисправен» with a «?» tooltip when a task proved a file missing), «Вход выполнен» («Выйти»/«Войти»), «Работает с Messenger» (set only by a task's outcome), and «Лимит N%» with a ring coloured by level (green below 60%, yellow to 85%, red above) and the reset time and today's tokens under it. Steps that cannot be checked yet are grey and numbered. Under the rows one button «Задачи: N идёт, M сегодня». All card buttons are the same grey; no dots between words; one line per explanation with the full text on hover; no dollars. Install and remove open the CLI's own official command in a terminal after a confirmation. Not built yet. | Owner: «вот этот макет утверждаю». | D-067 |
| D-071 | 2026-11-08 | The current project is set up on its own tab «Проект» (name, folder, instructions for workers, save, remove). «Настроить проект…» leaves the project list; «Новый проект» stays there and opens the dialog. The tab has no save button (owner): the instructions save shortly after typing stops, the folder when its field is left, Enter is pressed or a folder is picked, so a half-typed path is not stored. | Owner: a settings item inside the project list looked out of place; chose the tab from three drafts. | D-066 |
| D-072 | 2026-11-08 | Renaming a project changes only the name shown on this computer. The name it was created with stays its key for tasks, the coordinator chat and other computers; the «Проект» tab shows it under the new name. Names shown in the list stay unique, case-insensitively. | Owner asked to rename projects; a full rename would break tasks sent to other computers and the coordinator connection. Q-019 asks whether to go further. | D-071 |
| D-073 | 2026-11-08 | The window names a build the usual short way: «v0.41» for 0.0.0-preview.41, with «alpha» and the exact tag in its tooltip. The release tag and the version the updaters compare stay 0.0.0-preview.N; only the shown name changed. An available update is a blue round arrow next to the version, not a button. | Owner: «Предварительная версия» is too long; chose the icon (variant А). Changing the tag scheme itself would touch Sparkle and the self-updater, so it is left as a question (Q-020). | D-048 |
| D-074 | 2026-11-08 | No dollars in the window: a task shows tokens only, in the row, the header and the tooltip. The price an agent reports is still stored with the task, unused. | Owner: «Расход в долларах не надо. Мы же не знаем его… Мы сидим на лимитах.» | D-068 |
| D-075 | 2026-11-08 | The switch on an agent card turns the agent off without forgetting it: its program, profile, models and «Любые команды» stay; it takes no new tasks or follow-ups (the client refuses them), and it is hidden from the coordinator's `list_agents` and from the other computers; tasks already running go on. An agent the window has not connected yet is connected by turning the switch on; one that is not installed has the switch disabled. «Удалить» on the program step opens the agent's official page after a confirmation instead of running a removal command (Q-022). | Owner approved the per-card switch in place of «Отключить» in the dialog. | D-070 |
| D-076 | 2026-11-08 | On Windows the window has no system title bar: Messenger takes the caption away (its own handling of `WM_NCCALCSIZE`) and keeps the system's side and bottom borders, so resizing, snapping and the shadow stay as Windows draws them; a maximised window starts below the screen edge by the frame's width. The page draws the three window buttons at 46×32 px like the system's, the close button red on hover, and drags the window through the system's own caption drag (`WM_NCLBUTTONDOWN`). If the bridge to the page is missing, nothing changes. | Owner: the sidebar should run to the top edge as in other desktop apps; draft approved by the owner's instruction to build the design items first. | D-054 |

## D-077 — Token statistics from the tasks table (T-068)

2026-11-08, Claude Code (owner asleep, asked to decide alone and keep it simple).

The «Статистика» tab sums `tasks.usage_*` on request; no new table, no background job. A task counts on the day it finished (or was last updated while it still runs), in the window computer's local days. Tokens are input plus output; cache is shown as part of the input. Periods: today, 7 days, 30 days. Bars use one neutral ink so none reads as a status. The server does not keep or share totals yet: that needs a protocol change and T-047 (shared task list) will bring the other computers' tasks anyway.

## D-078 — Linux window from WebKitGTK loaded at run time (T-069)

2026-11-08, Claude Code (owner asleep, asked to decide alone and keep it simple; owner asked for a real Linux window, Q-016).

`messenger open` on Linux loads `libgtk-3.so.0` and `libwebkit2gtk-4.1.so.0` (or `-4.0.so.37`) with `purego` and shows the page in a GTK window. No cgo and no second program: the release stays one static file per architecture, self-update is unchanged, and a system without the libraries falls back to D-054 (Chromium-type browser in app mode, then the default browser). The page gets `window.amDesktop = "linux"` (no inner frame) and `window.amTitleBar`, which sets GTK's dark-theme preference like the Windows title bar. Rejected: a cgo build (would not start without the libraries and needs native ARM64 builders) and a separate helper program (two files to ship and update).

## D-079 — Window language through one dictionary (T-059)

2026-11-08, Claude Code (owner asleep, asked to decide alone and keep it simple).

The Russian texts stay in the code as they are and are the dictionary's keys: app.js wraps each of its texts in `tr('…')`, `assets/i18n.js` maps them to English and translates the static texts of index.html once at load. A test fails when a text has no English entry. Text the owner, agents or the client write is never translated. The choice («Язык» in the sidebar) is kept in the window's local storage like the theme and applies by reloading the page. Numbers and dates follow the language. Messages produced by the Go client (errors, check details), the CLI and the Mac shell stay Russian for now.

## D-080 — Shared task lists as one snapshot per computer (T-047)

2026-11-08, Claude Code (owner asleep, asked to decide alone and keep it simple).

Every computer posts the tasks it started in the last 7 days (at most 50, title up to 200 characters, the first 800 characters of the report, tokens) to the broker's new `POST /v1/tasks` about every 15 seconds and gets the latest lists of the other computers in the answer. The broker keeps only each computer's latest list, like presence, and drops revoked computers. The task mailbox is not used, so its limits stay free for real task messages. A separate endpoint keeps older brokers working: they answer 404 and the window simply shows no lists. A task that another computer started and that runs here is shared only by its origin, and the window hides another computer's task that already has a mirror here, so no task shows twice. The lists are read-only («На компьютере «…»» in the task list); answering or cancelling stays with the computer that runs the task. Leaving or changing the network drops the stored lists.

## D-081 — Short invitation: local discovery and SPAKE2 (T-052, Q-017 a)

2026-11-08, Claude Code (owner asleep, asked to decide alone and keep it simple).

Every invitation also gets a 6-digit code that lives 10 minutes and allows 3 tries; the long code stays for other networks. The joining computer broadcasts a fixed question on UDP port 47100; a host answers with its port only while it has a usable short code. The answer is not trusted. Both sides then run SPAKE2 over edwards25519 (`filippo.io/edwards25519`, the curve library the Go standard library itself uses; M and N are derived from fixed strings) through `POST /v1/pair/start` and `/v1/pair/finish`. The transcript includes the certificate fingerprint the joining computer saw, so a computer in the middle cannot complete it. Every started exchange counts as a try. Only after both confirmations does the host send the long invitation's secret, encrypted with the agreed key (AES-GCM); then the usual registration follows and the certificate is pinned as before. A listener learns nothing to test codes against; an active attacker gets one guess per try, three in all. A wrong code is not retried on another host. If the discovery port is taken, only the long code works.

## D-082 — Windows installs itself for the current user (T-053)

2026-11-08, Claude Code (owner asleep, asked to decide alone and keep it simple).

A versioned download started with a double click copies itself to `%LOCALAPPDATA%\Programs\Agent Messenger\AgentMessenger.exe`, adds a Start menu shortcut (written by PowerShell's WScript.Shell, no new dependency) and a per-user entry in «Приложения» (`HKCU\…\Uninstall\AgentMessenger`, no administrator rights), and opens the installed copy. An equal or newer installed version is opened instead of being replaced; an installed copy that is running is moved aside the way updates do. Any failure leaves the program working from where it is. `install` does the same without opening the window. «Удалить» runs `AgentMessenger.exe uninstall`: it refuses while `active-runs.json` holds any reservation, stops the background client, removes the entry and the shortcut under the installation lease, and removes the program folder a few seconds after it exits. The data folder is never deleted; the owner can delete it by hand (the cautious reading of "only if the owner explicitly asks", Q-023).

## D-083 — Another computer's log through the mailbox, off by default (T-057, Q-018)

2026-11-08, Claude Code (owner asleep, asked to decide alone and keep it simple).

The coordinator's `get_log(computer, lines)` asks another computer of the network for the end of its Messenger log. The request (`log_request`) and the reply (`log`) travel through the task mailbox, so no new broker endpoint is needed and an older computer simply never answers (the tool then says so). The answering computer replies only when its owner turned on «Отдавать журнал по сети» on the «Сервер» tab, off by default; otherwise it replies with a refusal. It sends the last lines (200 by default, at most 1000) of its newest background log, at most 64 KB, with session ids (UUIDs), invitation codes, long hex strings, values after words such as token, password or authorization, and long letter-and-digit tokens replaced. Paths and task texts stay. Only the coordinator, which the owner connected to this computer, can ask; nothing is shown in the window. The tool waits up to 20 seconds and otherwise returns a request id to ask again with; answers are kept for a day.

## D-084 — The coordinator sees a task's last action and tokens (T-071, T-049)

2026-11-08, Claude Code (owner asleep, asked to decide alone and keep it simple).

`tasks` adds, for an open task, the worker's last action (its last text, or «Tool: input» for a tool call, at most 300 characters) and when it happened, and, for every task, the tokens used so far. It reads only what the window already keeps: the worker's event items on this computer, or the progress lines the running computer forwards (D-055) for another computer's task. No new message and no new storage. The instructions tell the coordinator that a long quiet time is a reason to tell the owner, never to cancel or restart a task by itself.

## D-085 — Readiness travels with presence (T-070, T-049)

2026-11-08, Claude Code (owner asleep, asked to decide alone and keep it simple).

Every presence report (every 15 seconds) now carries `ready`: whether the computer takes tasks from other computers and the names of the projects that have a folder on it (at most 64). `list_agents` shows another computer's `accepts_tasks` and `has_project`, and the note says when a task there would fail; a computer that did not report them stays "unknown" as before. A host before this version refuses a report with an unknown field, so a refused report is sent once more without `ready`, and `ready` is left out for 10 minutes before it is tried again. A presence report is a status, not an action, so sending it again cannot start or repeat anything. Environment checks (tools such as Unity or Python) are left to the workers.

## D-086 — Resource locks keep the later task waiting (T-072, T-049)

2026-11-08, Claude Code (owner asleep, asked to decide alone and keep it simple).

`start_task` takes an optional `lock`, a short name such as `unity-editor`, compared without case and extra spaces. On one computer, a task with a lock does not launch while an earlier task with the same lock is open there (not done, failed or cancelled); the earliest open one goes first, so two waiting tasks never hold each other. Nothing is refused and nothing is retried: the later task's launch intent simply is not picked until the lock is free. A blocked task keeps its lock, because whether its worker still uses the resource is unknown; the owner resolves it. The lock travels with a task sent to another computer and is applied there; a computer before this version ignores it. The coordinator sees `waiting_for_lock` with the task it waits for, the window «Ждёт ресурс «…»». Locks are per computer only; there is no network-wide lock.

## D-087 — A task's result travels as its report and through version control (T-073, T-049)

2026-11-08, Claude Code (owner asleep, asked to decide alone and keep it simple).

No new channel for result files. A worker's report (up to 20 000 characters) already comes back whole from another computer in the task's events, and the coordinator reads it through `wait`. Files, diffs and builds stay where the project keeps them: the worker commits or checks them in to the project's version control, or writes them to a folder the owner shares, and names them in the report's «Изменения:» and «Файлы:» lines. Copying files between computers through the broker would need size limits, storage and the owner's consent for each project, and would duplicate what version control already does.

## D-088 — The coordinator catches up after the owner interrupts its wait (T-074)

2026-11-09, Claude Code, from the owner's report: while the coordinator chat waits it does not read the owner; after the owner interrupts, it answers the owner and forgets the workers' questions that came meanwhile.

The coordinator server remembers the highest cursor the chat reached through `wait` (only events actually sent count). Every other tool's answer gets a second text when newer events exist: their count and the cursor to pass to `wait`. The note never moves the cursor, so nothing is skipped. The instructions tell the chat to call `wait` with its last cursor and a 1-second timeout whenever it wakes because of the owner, before answering. `wait` now lasts 120 s by default and at most 300 s instead of 600 s and 3600 s, so a message the owner sends during a wait reaches the chat when the wait returns; an empty wait costs one small call and keeps the chat's prompt cache warm. A hook in the owner's Claude settings would make the check certain, but it changes files Messenger does not own; not done.

## D-089 — A worker commits, or asks and stays open (T-075)

2026-11-09, Claude Code, from the owner's report: two workers on another computer could not commit, the coordinator asked one for its whole report, a cut piece came back, the task was finished and could not be continued there.

The owner's rule: work reaches the project only through the worker's own commit, always; a text copy is no substitute. The worker's first message now says: commit (or check in) the work before reporting; when the commit fails (files locked by another agent, the copy behind the server) and the worker cannot fix it within its task, use `ask` instead of `report`, so the conversation stays open, and try again when the answer comes. The coordinator's instructions say a report is short (at most 20 000 characters reach it), never to ask for the full text of an audit instead of a commit, and how to handle such a question: when another task holds the files, answer later, after that task is done, telling the worker to update and commit; otherwise tell it what to do or tell the owner; never let it finish without committing. An open question has no time limit. Continuing a finished task of another computer stays out of scope.

## D-090 — Statistics of the whole network, sent only when it changes (T-076)

2026-11-09, Claude Code, with the owner: statistics should be seen on any computer, and a click on a computer in the sidebar should filter statistics and agents as it filters tasks. Usage must not load the network.

Each computer adds to its presence report its token usage of the last 31 local days, summed by day and agent, for the tasks that ran on it (started there or received from another computer); no titles or texts. The broker client sends it only when the sums changed since the broker last accepted them, and repeats it every 10 minutes in case the host lost it; a report without usage keeps the stored one. The broker names each version with a hash and, in its answer, leaves out the days of every computer whose version the asking computer already holds (`usage_seen`). A host before T-076 refuses the new fields; the client then reports without them for 10 minutes, as with readiness.

The window sums this computer's own tasks and the others' reports; a task this computer sent to another one counts on the computer that reported it, so nothing is counted twice. The costliest tasks list only tasks this computer knows. In the sidebar, a click on a computer filters the statistics or the agents tab when one of them is open, and opens the tasks otherwise. Another computer's agents are view only: status, last limit and models; they are set up on that computer. Limits are not shown in the sidebar (owner).

## D-091 — The window restarts the old client by itself (T-077)

2026-11-09, Claude Code, from the owner: after every update the window asked to restart the background client, and the answer was always yes.

The window now asks the client to restart once, without the owner, as soon as it sees an older client. The client keeps its old rule: without confirmation it refuses while task runs are going or their count cannot be read, because a restart interrupts them and they are never repeated by themselves. Only then the window shows the question as before. While restarting it shows «Обновляем Messenger». A failed restart is shown and not retried automatically.

## D-092 — A start screen instead of the restart popup (T-079)

2026-11-09, Claude Code, with the owner, who chose it from three mockups: a thin bar, a start screen, a bar that waits for tasks.

Until the background part first answers, and while it installs an update, the whole window is covered by the app's name, a spinner and one status line, as applications do while they start. The window first learns the client's version, so an update starts behind the screen and the old window never flashes. If nothing answers within 20 seconds, the screen goes and the usual notice says what is wrong. When tasks are running, the question from D-091 stays: a restart would interrupt them. Waiting for the tasks to finish instead was offered and not chosen.

## D-093 — Show which limit, keep what the agent said about it (T-080)

2026-11-09, Claude Code, after the owner saw no limits on the Mac and only «близко к пределу» without a percent on the other computers.

A limit is recorded only from a worker task that ran on that computer; the coordinator's own chat is not a task run, so a computer that only coordinates shows nothing. Claude's stream gives a state, a window and a reset time; a share used was not taken from it because its units are not known. The cards now name the window and the reset, and the empty card says where the limit comes from. The plain fields (text, number, yes/no) of the agent's limit report are kept, at most 480 characters, and the coordinator sees them in `list_agents` as `limit.reported`. After a real run they tell whether a share is sent and in which units; only then is a percent shown. Nothing acts on a limit automatically.

## D-094 — The coordinator is warned about a limit, not stopped by it (T-081)

2026-11-09, Claude Code, after the owner asked that the coordinator use the limits it already sees when choosing where to send a task.

`list_agents` already gave every computer's last limit. Now `start_task` also answers with `limit_note` when the chosen agent last reported a limit close or exhausted and its reset time has not passed, and `list_agents` marks `reset_passed` when the reset time is behind. The task is still started: the state is what the agent said at the end of its last run, it may be stale, and refusing on it would be acting automatically on unclear evidence. The coordinator tells the owner and may choose another agent or computer.

## D-095 — The page runs to the top edge on every system (T-082)

2026-11-09, Claude Code, after the owner found the system title bar still on the Mac and asked that the program look the same everywhere.

Mac: the window keeps its title bar but makes it transparent and hides the title, so the page runs under it. The red, yellow and green buttons stay the system's own at the top left, where Mac users expect them; the sidebar leaves room for them. Web content takes every click, so the page sends the app the rectangles of its empty top (the tab row up to the edge, the sidebar above its first item) and of the controls in them; the app moves the window on a press there and follows the system's double-click setting. Linux: GTK gets an empty, zero-height title bar, which keeps GTK's own border for resizing, and the page draws the Windows-style buttons and asks GTK to move, maximise, minimise or close. Rejected: Windows-style buttons on the Mac (foreign there, and full screen would be lost).

## D-096 — The owner's message to a working worker waits for its current run (T-085)

2026-11-09, Claude Code, owner's answer (a) to Q-026.

While a task of this computer is running or waits for the coordinator, the window's box writes to the worker. The note is kept (`task_owner_notes`, idempotent by operation id) and the coordinator gets an `owner_note` event. When the current run ends: with a question, the note travels with the answer; with a report, the report is held (shown as an interim report, not sent to the coordinator) and the task continues at once in the same conversation with a `note` run, whose `read_task` gives the notes and the held report. The next run of any kind takes every waiting note. A task that stops (done, failed, cancelled, blocked, interrupted) marks its waiting notes undelivered; nothing sends them again by itself. Refused: tasks between computers (the message would have to cross the network; later), a question to the owner (answer it instead). Rejected for now: interrupting the run (b) and live delivery (c).

## D-097 — Tasks of other computers run without «Любые команды» by default (T-094)

2026-11-09, Claude Code, after the security review: with «Любые команды» on (D-067) and tasks of the network accepted (D-056), any computer of the network, or anyone holding its device key, could run any command on every other computer. Now a task from another computer runs with the agent's own permission checks even when the agent has «Любые команды» here; the owner can allow it with «Любые команды для задач других компьютеров» on «Сервер» (off by default). Answers and follow-ups of such a task follow the same rule. Accepting tasks of the network stays on (D-056): a task with permission checks still does useful work. Cursor without «Любые команды» now runs with `--sandbox enabled` instead of the owner's own Cursor setting, so such a Cursor worker may be unable to commit; the owner can allow full access per computer.

## D-098 — The worker's last message is kept whole and readable by the coordinator (T-087)

2026-11-09, Claude Code, after a Codex audit on ПК-2 came back as a six-line report while its full text was only in the worker's last message, and the file it had written was deleted. Messenger now keeps each run's last worker message in full (up to 60 000 characters) on the computer that ran it; a task of another computer sends it back before its report (an `output` message; older computers ignore it). When it says more than the report, the report or failure tells the coordinator so, and the coordinator reads it with `task_output` in parts of 20 000 characters. Reports stay short (D-087); this only makes sure nothing the worker wrote is lost.

## D-099 — The newest coordinator chat that acts is the coordinator (T-090)

2026-11-09, Claude Code, coordinator's list item 4. Each coordinator chat gets its own id. The newest chat that waits, starts, answers, continues or cancels becomes the project's coordinator; the wait of the chat before ends at once with `superseded`, and that chat is told to stop and tell the owner. The new chat is told it replaced another one. Nothing is refused: refusing would leave the owner stuck when the old chat is gone without a goodbye; replacing matches the owner's plan of a fresh chat each day and night.

## D-100 — Updating another computer from the window (T-078)

2026-11-09, Claude Code, owner's answer (a) to Q-025.

The right-click menu of another computer in the sidebar has «Обновить программу» while that computer is on line. The request and its answers travel through the broker's mailbox like the log request (T-057). The other computer refuses while any of its tasks is not finished or has a run that is not closed, because the update restarts its background client; it checks again right before installing. Partly superseded by D-133: live work queues the update instead of refusing. It installs only the newest release of the signed update channel (Ed25519 signature, checksum and the program's own `version` check, D-048), with the same updater as its window. A Mac refuses and says to update it in its own app: Sparkle updates the app bundle, which a background client cannot replace. The background client runs from a copy, so the window records the program file the owner installed (`program.json`, 0600); without it the request is refused. A helper started from that program installs the update, restarts the client from the installed program with the old client's shutdown command (a pause the owner set stays) and writes its result, which the new client sends. Nothing is retried on its own: a helper that did not start or never reported is answered as failed with the reason, and the owner decides. There is no switch to allow it, unlike the log or tasks of other computers: the network holds only the owner's own computers, a request can only install the signed release that computer would offer anyway, and it never runs while tasks do. Every computer reports its program version to the network; the cards show it. An older computer reports none and would never answer, so it gets no menu item and a request to it is refused: update it by hand once.


## D-101 — Starting model lists for Codex and Cursor (T-098)

2026-11-09, Claude Code, owner's request.

A newly connected agent starts with a model list, so the coordinator can choose a model without guessing:

- Claude: `opus`, `sonnet`, `haiku`. These are Claude Code's own short names; each always means the newest model of that line, so the list does not age. Strongest first.
- Codex: `gpt-6-luna`, `gpt-6.1-terra`, `gpt-6.1-sol`, `gpt-6-astra` (recommended to the owner by Codex).
- Cursor: `composer-2.5-fast`, `grok-4.7-high-fast`, `claude-opus-5-thinking-high` (the owner's choice).

A list the owner already saved is never replaced. For an agent connected earlier whose list is still empty, the settings dialog shows these names and they are saved when the owner presses Save; nothing changes without that. Messenger does not check the Codex and Cursor names against the CLIs: an unknown name fails the run, and the owner edits the list on the card. Which model each CLI uses when the task names none is the CLI's own setting; Messenger does not know it. Follows D-058.

Agents connected before this change kept an empty list; the next version fills every empty list once when it first opens the data (T-109, a `meta` key marks it done), so a list the owner empties afterwards stays empty.

## D-102 — The coordinator sees questions to the owner (T-099)

2026-11-09, Claude Code, coordinator's list item 13, passed on by the owner.

A worker's question to the owner (`ask_owner`) and the owner's answer also reach the coordinator, as `owner_question` and `owner_answered` events of `wait`. They are for reading: the question stays the owner's, and `answer` from the coordinator is still refused for it. Before, the coordinator saw only «waiting for an answer» and could not plan around it. The copy is written where the task is managed: for a task run on another computer, on the computer that started it.

## D-103 — Update checks within GitHub's limit (T-103)

2026-11-09, Claude Code, owner's agreement.

GitHub answers 60 API requests an hour per address without an account, and all of the owner's computers reach it through one address. A check made three API requests (the release list and two files) every 5 minutes on each computer, so the limit ran out and even a manual check failed. Now only the release list uses the API; the release files are downloaded from the release's own download address, which must be exactly `https://github.com/kolotiloff/kotel/releases/download/<tag>/<name>`. Checks run every 30 minutes. When GitHub refuses for its limit, the window says so and when to try again; nothing retries on its own beyond the usual next check. Signature and checksum checks are unchanged.

## D-105 — Short version for people (T-104)

2026-11-09, Claude Code, owner's request.

People see «0.58» instead of «0.0.0-preview.58»: in the release title, the Mac app's short version (About and update dialog), and the window. The full version stays in the release tag, the signed manifests and the program's `version`, because installed programs check exactly that form before they accept an update; switching the inner form needs one release that accepts both forms, and every computer on it, before releases use the new form.

## D-106 — Updates of a Linux installation while the client runs (T-107)

2026-11-09, Claude Code, owner's report: on Linux the update failed with «client is already running».

An update of a program installed with `messenger install` (window or another computer's request) adds the new version folder and moves the `messenger` link without the supervisor and startup leases. The running background client keeps its own version folder, which is never changed or removed, so nothing it uses moves; it goes on with its version until it is restarted, as on Windows (D-048). A lock file in the installation's library folder keeps two installs apart. A manual `messenger install` keeps the leases and the check of `active-runs.json`.

## D-107 — The coordinator follows updates (T-117)

2026-11-09, Claude Code, coordinator's report: its chat had only six tools although `continue_task`, `task_output` and `get_log` were released.

The coordinator's entry in Claude started the program the client ran from, which is the client's copy of one version (`runtimes/<digest>/messenger`). Copies stay on disk, so the chat kept that version through every update; the window never said so because the chat was connected. Now:

- The entry starts the program file the owner installed (recorded by the window on every system, `program.json`), or the `bin/messenger` link of an installation, which updates replace.
- An entry of this Messenger (same data folder and project) that starts another file is replaced once per client start, with Claude's own `mcp remove` and `mcp add`. Entries of anything else are never touched. A failure is shown, not retried.
- `messenger coordinator` is a relay: it runs `coordinator-serve` from that file and passes MCP lines. When the file changes and the new program answers `version`, the relay initializes it with the chat's own initialize request and the same chat id, sends new calls there, lets running calls finish in the old one and tells Claude `notifications/tools/list_changed`. A new program that fails is dropped and the old one keeps serving. A chat open before this version still runs its old copy: it needs one reconnect or a new chat, after which it follows updates by itself.

## D-108 — Continue an interrupted task after checking its worker is gone (T-118, Q-029)

2026-11-09, owner's answer to Q-029 («попробуй проверить»).

An interrupted run (the client restarted while it ran) was a dead end: nobody saw its worker end, so by D-021 the task stayed as it was. Now `continue_task` may continue an interrupted task of this computer. It is never automatic: only the coordinator's explicit call. Messenger first checks, for every interrupted run of the task, that its worker is certainly gone: the computer restarted since (another boot id), or neither the recorded process (same id and start time) nor any process of its group is running. If the process was never recorded, the snapshot fails or anything still runs, the call is refused and the task stays as it was. When the check passes, those runs are closed as failed («closed for a follow-up») and the same conversation goes on with the coordinator's text. Their reservations stay where they are; `active-runs.json` is not touched. A task of another computer is not covered.

## D-109 — Other computers' tasks take «Любые команды» by default; the switch is on «Агенты» (T-122)

2026-11-09, Claude Code, owner's decision. Changes the default of D-097. The owner found two switches in two places confusing: «Любые команды» on «Агенты» and «Любые команды для задач других компьютеров» on «Сервер». Both are about what agents may do, so the second one is now under the first on «Агенты» («И для задач с других компьютеров»). It is on by default: a new computer, set up by someone who will not look for it, works as it is, and the network holds only the owner's own computers. A computer where the owner turned it off keeps that. With it on, any computer of the network, or anyone holding its device key, can run any command on a computer whose agents have «Любые команды»; the owner accepted that.

The task composer describes restrictions using the selected provider. A full-access request for another computer remains subject to the executor’s settings. The access menu does not offer interactive approval modes. See T-056.

## D-110 — The owner's message answers a question to the coordinator (T-125)

2026-11-09, Claude Code, owner's request («Разве автор не главнее»). A worker that asked the coordinator has ended its run and waits; an owner note (T-085) used to wait for the coordinator's answer too. Now the owner's message to such a task answers its open question at once, as the owner, and the same conversation continues. The coordinator gets an owner_answered event for that question and its own answer is refused as already given. Pending notes travel with that answer as before. Tasks of other computers still take no notes.

## D-111 — A computer hosts its network or joins another one, not both (T-127)

2026-11-09, Claude Code, owner's request («Тут либо создать, либо подключиться»). A computer that hosted a server and joined another one sent tasks through its own while the owner watched the other. Now «Запустить сервер» is refused while connected to another server, and «Подключить» while the own server is on (also when it failed to start); the window shows only how to switch. A setup that already has both keeps working as before and the window says so. «Отключить» also removes the device from the server it leaves; when that server cannot be reached the device stays there, but this computer remembers it and does not list it. A broker leaves an older device out of its list when a newer one with the same name reported later: that is the same computer that joined again. It is only hidden, never revoked, so a different computer that happens to have the same name shows again as soon as it reports.

## D-112 — The coordinator may answer a question to the owner (T-130)

2026-11-10, Claude Code, owner's decision («не надо запрещать»). Changes T-099, where a question to the owner was the owner's alone. The owner often answers in the coordinator's chat or asks the coordinator to answer for him, and the worker then waited for the window. The coordinator's `answer` is now taken for such a question too; the instructions tell it to answer only with the owner's words or on the owner's request. The window shows the answer as the coordinator's, so the owner sees what was said for him.

## D-113 — Continuing another computer's finished task (T-113)

2026-11-10, Claude Code, owner's wish that the coordinator can pick an old task up again. `continue_task` now works for a done or failed task that ran on another computer of the same network: a new `continue` message asks that computer to resume the same worker conversation. To avoid a task that looks busy forever, the follow-up is refused before sending when that computer is not in this network any more or reports a version older than 0.60 (which would drop the message). If that computer cannot continue it (no conversation, paused agent, cancelled task), it answers `continue_refused` and the task goes back to done or failed with the reason; a follow-up the server could not deliver does the same. An interrupted run there is not closed this way: D-108 needs a check of the worker's process on that computer. Tasks of an earlier network cannot be continued (the computer IDs are new); the coordinator starts a new task that names what is already done.

## D-114 — Stopping, closing and removing tasks (T-131)

2026-11-10, Claude Code, owner's request: stuck tasks could not be stopped or removed, and «остановить» and «удалить из списка» must not be confused. Stop (the square button) ends work that can still be reached. An own task on another computer that is out of reach, blocked or interrupted has no input and no stop button, since nothing would arrive: a line says since when there is no contact and that the outcome there is unknown, with one button «Закрыть» (after a confirm). It closes the task on this computer only; the cancellation is sent if contact returns, and later reports for it are only logged. Nothing local is touched, so D-021 does not apply; local blocked or interrupted tasks still follow D-021 and D-108. «Удалить из списка» is in the right-click menu of a task (no button in the header) and only hides a task that no longer runs: an own finished task leaves the window and the shared list, so other computers drop it with the next list; another computer's task leaves only this window (on its own computer it is removed for everyone). A running task is stopped first. The task stays in the database. Buttons: in dialogs the leaving or destructive choice is on the left and the main action on the right; in headers and cards, action icons sit on the right; a dialog closes with a cross at the top right, never with a «Закрыть» button.

## D-115 — Tasks follow a computer into a new network (T-132)

2026-11-10, Claude Code, after the owner moved the server from ПК-1 to ПК-2 and tasks stayed lost on one side and waiting on the other. A network gives every computer a new peer id, so a task cannot be bound to peer ids alone. Every computer keeps a lasting random id (meta `computer_id`), reports it with its presence and puts it on every message. Tasks store the other side's id (`remote_computer`, `origin_computer`). When that computer shows up fresh in a new network, or a message from it arrives, the task's links move to its new network and peer id, and messages still queued for the old ids go there. A start is never re-sent through the new network: if the old network delivered it, a second start would run a second worker (D-021: unknown is not success). Answers, cancels and reports are re-sent; the receiver applies each message once by its op id, under any network. A host before 0.61 refuses the unknown presence field, so the client retries without it. Tasks from networks before 0.61 have no computer id and are closed by hand (D-114).

## D-116 — Refused answers, unaccepted tasks and idle computers (T-134)

2026-11-10, Claude Code, coordinator list rows 24, 26, 30, 31. A refused answer no longer blocks a task when the other computer says its question is still open (or, before 0.61, refused it as «for the owner»): the question opens again and the task waits for another answer. Nothing is re-sent on its own; the coordinator or the owner answers again. An answer refused for any other reason (already answered there, no longer open) still blocks the task (D-021: unknown is not success). A task not accepted within 5 minutes is reported once to the coordinator with the likely reason; it is not retried or cancelled by the program. Idle computers and an out-of-date network list are told to the coordinator in the results it already reads (`wait`, `list_agents`), not as new stored events, so the event stream stays the same for existing chats.

## D-117 — Feedback journal on each computer (T-135)

2026-11-10, Claude Code, owner's request: a way for the owner, a friend using the program, and the coordinator to note what is wrong, without building a server. Remarks stay in each computer's database (table `feedback`) with the program version; nothing is sent anywhere by the program. They leave the computer only as one zip file the owner exports from the window or asks the coordinator for (`export_feedback`), written to the Downloads folder (or the data directory). The coordinator is told to record any Messenger problem with `report_feedback` at once, without being asked. Pictures are scaled in the window to at most 1600 px JPEG, under the 2 MB limit. Collecting remarks from other computers through the network is the next step, like `get_log`.

## D-118 — The Windows client runs from one path for every version (T-136)

2026-11-10, Claude Code, after the owner updated the server computer (Windows) remotely and the whole network went silent. The client ran from its pinned copy `runtimes/<digest>/messenger.exe` (a new folder per version). Windows Firewall remembers an allowed program by its path, so the new version asked «Разрешить доступ» on that computer and blocked the server until someone answered there; nobody was at it.

Now, on Windows only, the client is started from `runtimes\messenger.exe`, the same path for every version. On each start the file gets the pinned copy's bytes (written to a temporary file, checked by SHA-256, renamed into place); a file an earlier client still runs is renamed aside to `.old-*`, never overwritten, and deleted on a later start once nothing runs it. A lock (`runtimes/stable.lock`) is held until the started client confirms, so two starts cannot swap the file under each other; a start that finds it busy starts the pinned copy as before. Workers and their MCP processes still start the pinned copy (`AGENT_MESSENGER_PINNED_RUNTIME`, used only when its bytes equal the client's own), so a later update does not change a running worker's program. The pinned copies stay on disk as before. The first start of this version still asks once, for the new path; after that, updates, including remote ones of the server computer, keep the permission. Mac and Linux are unchanged.

## D-119 — A full mailbox never holds back messages to other computers (T-137)

2026-11-12, Claude Code, from the coordinator's feedback journal (row 34): Ноут-Linux received tasks and ran them, but none of its replies reached the Mac, from the server outage on 11-10 until a restart and an update did not help. A computer sends its outbox in batches of 50, oldest first, and skips a recipient whose mailbox on the server is full. Messages for a listed computer that nobody reads (an old entry of a computer that joined again stays listed, T-127) fill its mailbox; once 50 or more of them waited, every batch held only them, and nothing else was ever sent. Now the next batch leaves out recipients found full, so the others' messages go. The waiting messages for the full mailbox stay queued and are tried again each round; nothing is dropped or retried differently.

Until a task is accepted, the window says «Нет ответа от «X»», not «Работает», because it may run there with its replies lost. The coordinator's `not_accepted` event names that case when the computer reports the task's agent busy, and its instructions say not to start such a task again (D-021: unknown is not success).

## D-120 — An explicit cancel closes a stuck task where it ran (T-145)

2026-11-12, Claude Code, owner's request («закрыть задачи — он их останавливает все, у всех, удалённо»). ПК-1 refused an update for three tasks after the owner had closed them on the Mac: «Закрыть» closed them only on the Mac, and ПК-1 refused the cancel because they were interrupted or blocked there (D-021). Now an explicit cancel of a blocked or interrupted task (the owner's «Закрыть» in the window of either computer, the coordinator's `cancel`, or the cancel the giving computer sends) closes it on the computer that ran it, with the D-108 check for every stuck run: the computer restarted since, or neither the recorded process (same id and start time) nor any process of its group runs. Those runs are closed as cancelled, the task too, and the giving computer gets the event. If a run may still be starting, its process was never recorded, the snapshot fails or anything still runs, the cancel is refused, the task stays as it is, and the giving computer's coordinator gets a `cancel_refused` event with the reason. Nothing is closed without such a command; reservations and `active-runs.json` are not touched. A refused update now names up to three of the tasks that hold it and their states.

## D-121 — A worker's reply is never dropped (T-146)

2026-11-12, Claude Code, owner's request that reports always arrive. When the server refused a message because its recipient was not in the network, the message was deleted. For a worker's reply about another computer's task (the report event, acceptance, refusals, output) that lost the report whenever the giving computer had left the network or rejoined under a new id. Now such a reply is parked: it stays in the outbox, is not sent while parked, and goes again when that computer is listed under the same id or moves with it to a new id (D-115). Sending a parked reply again is a delivery retry that the receiver applies once by its op id, so it cannot start, answer or cancel anything twice. Other messages keep their handling (a start fails, an answer or cancel blocks the task).

## D-122 — Notes and worker state cross computers (T-149, T-150)

2026-11-13, Claude Code, coordinator feedback (a remote task silent for 55 minutes; a report after a cancel; replies late by hours). The coordinator's `note_task` now reaches a worker on another computer as a "note" message, kept there like a local note and read when the worker's current run ends; a refusal comes back as `note_refused`, and nothing is resent. It goes only to a computer that reports 0.67 or newer and is in contact, since an older one would drop it. Each computer adds two fields to its presence: `outbox` (how many messages it has not handed to the server for listed computers, and the age of the oldest) and `workers` (the other computers' tasks whose worker process it runs now, with the seconds since that worker's last output). A host before 0.67 refuses them and the client reports without them. These only inform: no state changes, nothing is closed, cancelled or retried because of them. A report that comes after a task was cancelled here is shown to the coordinator as `late_report` and does not reopen the task.

## D-123 — Codex can be the coordinator (T-160)

2026-11-14, Cursor, owner's request («чтобы кодекс мог быть координатором»). The coordinator connection was already provider-neutral (D-021); only Claude was wired (D-050). Codex has no project-scoped `mcp add` (`codex mcp add` writes the user config, shared by every project). Messenger writes only the `[mcp_servers.messenger]` table in the project folder's `.codex/config.toml`, and only when that table is missing or is this Messenger's own entry for an older program file. A different `messenger` entry, one the owner turned off (`enabled = false`), a symlink of `.codex` or `config.toml`, or a file that cannot be read safely (a multiline string, a broken quote, or a file larger than 1 MB) is left byte for byte. The table sets `default_tools_approval_mode = "approve"` and `tool_timeout_sec = 180`, because Codex stops a tool call at 60 seconds and `wait` may block for 120. It does not set `required`. Messenger does not run the Codex CLI; the Codex program must be registered first. Codex loads the file only for a trusted folder. A worker in that folder loads it too; `AGENT_MESSENGER_WORKER_RUN` still makes the coordinator server list no tools. The window's «Координатор» row shows Claude Code and Codex separately, and a new project connects each agent that has a program and is not already connected. One chat remains the project's coordinator (T-090). Cursor is unchanged.


## D-124 — Waiting follows the coordinator client's delivery mechanism (T-161)

2026-11-14, Codex, after the owner reported that the Codex coordinator only responded to worker questions after an owner message. The observed chat received events through Messenger and its background watch exited, but that shell completion did not resume the idle chat. T-120's unconditional promise that ending the turn would be followed by a wake-up was wrong for this client.

Only the known `claude-code` MCP client receives background-watch guidance and the `watch` command. Google Antigravity, Codex, Grok Build, unknown clients and connections without a watch command receive active-wait guidance: keep the turn active while following authorized work, call `wait` with a 30-second timeout, process events, and continue waiting. An empty timeout is not completion. End monitoring when the owner stops it, the chat is superseded, or the requested work finishes; if a turn must end, disclose that automatic monitoring stops. The mode is repeated in tool results so truncated initialization instructions do not hide it. Use the current MCP mode if a handoff suggests a background watcher or a timer. There is no new idle-chat wake integration, external message sender or automatic worker retry. Real Codex acceptance remains outstanding.


## D-125 — Cursor can coordinate through the project MCP configuration (T-162)

2026-11-14, Codex, owner's request to add Cursor as a coordinator alongside Claude Code and Codex. The window writes a `messenger` stdio entry under `mcpServers` in the project's `.cursor/mcp.json`, the documented configuration shared by Cursor's editor and CLI. It requires a registered Cursor program and never launches a model to connect. The entry explicitly forwards `AGENT_MESSENGER_WORKER_RUN` with Cursor's environment interpolation, so workers loading the same project configuration receive no coordinator tools.

Only a missing entry or an existing entry with the same coordinator arguments and an older program path is written. Unknown settings, other servers and additional options in an existing owned entry are preserved as JSON values. Foreign or disabled entries are not replaced. Invalid JSON, duplicate keys in edited objects, files over 1 MB, non-regular files and symlinks of the config or `.cursor` directory are refused. A concurrent edit detected before replacement is not overwritten. Cursor's own approval and disabled-server lists are untouched; the window says the configuration is saved and asks the owner to approve Messenger in Cursor. It does not claim that saving the file proves the chat has connected.

Cursor receives D-124's active-wait guidance. Protocol tests show its waiting call receives a worker question and the later report; they do not prove a model follows instructions or that an idle Cursor chat wakes itself. The owner will perform the real chat acceptance.


## D-126 — Welcome appears before project creation (T-164)

2026-11-14, Codex, owner's correction: the first installation must show the welcome introduction, not only «Создайте проект». Reuse the existing welcome page before the first project and while an existing project has no selected task. Its first step creates a project; the coordinator step remains unavailable until a project exists. The empty task pane and its toggle are hidden before project creation so they do not consume the welcome area or cover its actions at narrow widths. Once a project exists, the task pane follows its usual expanded/collapsed state. No project, model session or coordinator connection is started merely by showing the welcome page.


## D-127 — Install and find CLIs through the owner's terminal (T-153)

2026-11-14, Codex, owner's repeated request. Replace the install-page action with the official standalone installers for Claude Code, Codex and Cursor on macOS/Linux/Windows, in a visible terminal. A CLI already found there is connected without reinstalling it. Find uses the same terminal PATH without downloading anything. Validate the returned absolute executable path; resolve known Windows npm/Cursor shims to their underlying executables. Preserve a registered agent's profile. On confirmed completion, register once and run the existing version/sign-in diagnostic. This does not sign in or start a model.

Store private, per-attempt scripts and atomic result receipts under the product data directory. Reopening the window resumes reading results, not installation. A durable claim prevents repeated registration after an unclear reply. No receipt means waiting/unknown, never success or an automatic retry; manual file selection remains available. Keep uninstall on a separate official-page endpoint (Q-022). Sources and limitations are in the acceptance report.

## D-128 — Folder trust uses the agent's CLI confirmation (T-165)

2026-11-14, Codex, owner has computers without graphical agent apps. The local agent card offers Trust for the selected project's folder. Show the exact folder and explain that project settings and commands become available, then open the registered CLI there with its registered profile and no model prompt. The CLI itself asks for trust; Messenger never edits trust files or answers the prompt. Refuse a changed folder or unregistered agent. Refresh trust on return to the window. This is a new interactive terminal session, not a working chat or a background worker.

## D-129 — Report terminal launch uncertainty and LAN discovery failures (T-166/T-167)

2026-11-14, Codex, owner reported a silent sign-in button and failed six-digit joining between two Windows computers. The exact failures on those computers are not reproduced. Windows opens its interactive PowerShell child via Start-Process so a GUI Go process's null standard handles are not passed into the login CLI. macOS/Windows launchers are awaited briefly; immediate launcher errors are visible, and an unfinished launcher is reported as unconfirmed. Linux uses the owner's interactive login shell to include nvm/custom PATH. An unconfirmed installation launch is not marked failed or restarted automatically.

LAN discovery repeats only its public UDP question within the existing bounded search. It never repeats registration or code proof. A busy/unavailable UDP discovery port is shown explicitly and the host offers only its usable long invitation. No-host guidance identifies LAN scope, a fresh invitation, Windows firewall UDP 47100 and Wi-Fi/VPN isolation; it does not alter firewall rules or bypass certificate/code checks. Real Windows-machine acceptance remains necessary.

## D-130 — Recover setup display through explicit discovery (T-168)

2026-11-14, Codex, owner confirmed that closing the Codex installer terminal on another Mac left 0.71 waiting. Opening a terminal is not evidence that the installer still runs. Missing receipts and POSIX interruption receipts report unknown; no timeout or PID can turn that into success or trigger a reinstall. Offer Find directly beside the pending installation. It only discovers an existing executable through the terminal; successful one-time registration marks the old install display recovered while preserving its files and unknown exit. Late installer output cannot register again. A lost registration reply stays unconfirmed. This affects setup only, never task runs, reservations or active-runs.json.

## D-131 — First login may create the standard profile (T-170)

2026-11-14, Codex, owner clarified the sign-in problem concerns Cursor on Windows and recalled the generic invalid-data message. Discovery supplies a standard profile path even when no profile exists yet. Login command construction required an existing directory, preventing the very first login from creating it. Permit only a missing standard profile, leaving its creation to the CLI. Do not create directories or fall back from a missing custom profile; preserve custom-profile selection. Return actionable local path errors as JSON so the UI does not replace them with the generic HTTP-400 hint. No credentials, authentication URLs or CLI output are collected or logged by this change.

## D-132 — Explicit researched model selections (T-171)

2026-11-14, Codex, owner's request. Offer a short task-oriented catalog with exact pinned IDs and effort. The `model` field accepts a Messenger suffix `[effort=medium]` (also low/high/xhigh/max) for Codex/Claude; adapters split it into the native model and effort settings, including continuations. Cursor uses verified CLI IDs directly. Share validation between storage and launch. Keep plain IDs compatible. Configured lists are not account entitlement claims; do not probe with inference, automatically retry or change models after failure. Return optional catalog guidance alongside existing model strings. Upgrade only the exact previous default lists once; preserve custom lists, empty lists and recorded tasks. Sources and limitations live in MODELS.md.

## D-133 — Queue a Messenger update until live work ends (T-155)

2026-11-14, Cursor, owner's request that the coordinator update Messenger on a computer between tasks.

Amends D-100: a request to install the newest signed Messenger (the program only) no longer refuses while tasks still run. Running tasks are never interrupted. The computer answers `queued`, takes no new tasks (`start_task` here or from the network, and it is left out of `idle_computers`), shows «ждёт обновления», and starts the same `_remote-update` helper as soon as no task still runs or waits. Blocked and interrupted tasks do not hold it (they survive a restart and are closed only by an explicit command, D-120). `continue_task`, `answer`, `note_task` and `cancel` still work. A Mac still refuses and says to press «Обновиться» in its app (Sparkle). The coordinator tool is `update_messenger` (this computer, or another of the network); the window's update icon uses the same queue. Each answer is a `messenger_update` event of the project that asked (empty `task_id`) and a window notice. Nothing is retried on an unclear result. Presence reports `update_pending`; an older host that refuses the field still gets the rest of the report.

## D-134 — Worker pictures travel with the report or question (T-175)

2026-11-14, Claude Code, coordinator list row 23 (still open). `report`, `ask` and `ask_owner` take an optional `images` list of paths (relative to the task folder or absolute), at most 4 files of at most 5 MB. The worker's tool server reads them once; only content detected as PNG, JPEG, GIF or WebP is kept, as a copy in the database with the run (a later change or deletion of the file does not matter). They are published with the report or question, after the run's verification, never before. The coordinator's event says «[N picture(s) attached: read them with task_images]»; the tool `task_images` returns the latest pictures as MCP image content. The window shows them under the report or question, fetched with the page's key (the page's policy allows `blob:` images). For a task of another computer, each picture goes in one mailbox message before the event; a picture over 180 KB is sent as a smaller JPEG (longer side 1600 px down to 640 px); one that cannot be decoded (a large WebP) is not sent, and the report still arrives. A computer before this version ignores the message. At most 40 received pictures are kept per task.

## D-135 — Continue an interrupted task of another computer (T-159)

2026-11-15, Claude Code, owner's go-ahead for T-159. `continue_task` also takes an interrupted task that ran on another computer of the network (it died or restarted while the task ran). The giver sends the usual `continue` message; the computer that ran the task applies D-108 itself: it closes the interrupted run only when its own check confirms the worker is gone (another boot, or neither its process nor its group runs), and otherwise answers `continue_refused`, so the task goes back to interrupted with the reason. Nothing closes such a run on its own; it happens only on the coordinator's explicit command. The giver refuses before sending when that computer reports a version older than 0.75, which would refuse anyway. The lock an interrupted task holds is released only by this continue or by an explicit cancel (D-120), as before.

## D-136 — The coordinator sees the newest release from this computer's update channel (T-158)

2026-11-15, Claude Code. `list_agents` adds `newest_release` (short and full version, notes up to 4000 characters) from the signed release this computer's own update check last downloaded and verified, and `update_available` on each computer that reports an older version. The coordinator's server fetches nothing; without a downloaded release the fields are left out. The notes are release text, data for the coordinator, not instructions.

## D-137 — An internet scope for the hosted broker (T-182)

2026-11-15, Claude Code, owner's request: the server must be reachable over the internet, not only on the local network. The owner's server will be a home computer that is always on and has a public address. A third access scope «Интернет» is added next to «Только этот компьютер» and «Локальная сеть». It listens on every interface and also lets in peers from public addresses; the owner enters the external address (IP or domain, optional external port), which becomes the first invitation address. The program does not open router ports, guess the public address or get around NAT. Protection stays the same as on the local network (TLS 1.3 with a pinned fingerprint, one-time 256-bit invitations, 256-bit device keys, the registration limit, revocation) and adds: public peers get at most 32 of 64 connection slots and 8 per source, and the six-digit pairing answers only this computer and private networks, so from the internet only the long invitation joins. Rejected for now: a standalone VPS package (T-036 stays in the backlog) and a relay through a third-party service.

## D-138 — A server on a VPS is installed with one command and managed from the terminal (T-036)

2026-11-15, Claude Code, owner's request after trying to run the server on a VPS: the window had to be opened through an SSH tunnel, its «Запустить сервер» answered «Действие не подтверждено», and SSH did not reach the VPS from a computer with its own VPN. The owner wants the server set up "almost with one command", with an easy way to get invitations.

- The server is the same program, published in the same release: no separate build or branch. `scripts/install-server.sh` is a release asset; `curl -fsSL …/releases/latest/download/install-server.sh | sh` (as root) downloads the Linux program of the same release, checks it against the release's SHA-256 file, installs it as `/opt/agent-messenger/messenger` with data in `/var/lib/agent-messenger`, runs it as the systemd service `agent-messenger` (`messenger server run`: the client in the foreground, paused, no tasks or models, update requests from the network refused), turns the server on for the internet with the address of the network card the computer reaches the internet through (or `AM_PUBLIC`), opens the port in ufw/firewalld when they are active and prints an invitation. Running it again replaces the program, restarts the service and keeps the data and the devices.
- `agent-messenger-server invite|status|enable|disable|revoke` (a wrapper for `messenger --root /var/lib/agent-messenger server …`) does the rest; the same `server` commands work with any `--root`. They are the window's server actions over the control socket, with the same rules.
- The installer does not stop another Messenger client of the same user (one started with `start`): it names it and asks the owner to stop it with `shutdown`.
- The owner first asked for a "server only" mode that hides the computer from the list, then decided against it: the server stays an ordinary computer (with agents it takes tasks, without them it does nothing). Instead, the computer that runs the server is labelled «сервер» in the window's computer list, and `list_agents` marks it with `server: true`.

## D-139 — The VPS server updates from the window like any computer (T-183)

2026-11-15, Claude Code, owner's request: update the server "by the button, from any computer". In 0.77 the service client refused update requests from the network.

- Under systemd (`INVOCATION_ID` set) `server run` records its program file and accepts update requests as every Windows and Linux computer does (T-078, D-100): the same checks (no live tasks, one update at a time), the same signed update channel. The helper is started with `--service agent-messenger`: it installs the update over `/opt/agent-messenger/messenger`, writes the result first, then asks `systemctl restart --no-block agent-messenger`, which also ends the helper. The restarted client sends the result. If systemctl fails, the result is rewritten as failed with the command to run on the server.
- Started by hand (no systemd), `server run` still refuses: nothing would start it again.
- Risk accepted: an update that does not start leaves the server down until the owner runs the installer again over SSH. The update is the same signed program every computer installs.
- `server rename --name ИМЯ` sets the name the server computer reports to the others (the window's «rename» action); by default it is the VPS host name.

## D-140 — The window offers an update and one button downloads, installs and restarts (T-187)

2026-11-15, Claude Code, owner's request: the window downloaded an update by itself (a ring around the icon), then showed the same icon again to install it, which looked like the update had to be done twice. The owner asked for one icon, and a dialog with the download, the install and the restart.

- Windows and Linux: the window's check every 30 minutes only finds a newer signed release (`FindGitHub`: the signed manifest is fetched and verified, the archive is not downloaded and the channel is not changed, and the download lock is not taken, so a remote update is never held up). A found release shows the icon. Its click (`/api/self-update` action `update`) downloads the archive, verifies it and installs it as before, then restarts the window; a dialog shows «Загрузка… N%», «Установка…», «Перезапуск…». A failed download or install says so in the dialog, leaves the program as it was and offers «Повторить». The dialog is not closed halfway.
- An update already downloaded (for example by an earlier version) is installed without another download.
- Remote updates (T-078, D-139) still download through `Check`; nothing changed there.
- Mac: Sparkle still installs, with its own confirmation window. The window no longer shows the icon while the background download runs, only once the update is ready, so the icon appears once. The Mac flow is not otherwise changed in this step.

## D-141 — The feedback journal exports what is new and is cleared once passed on (T-189)

2026-11-16, Claude Code, owner's request: every export repeated all old remarks (38, of which 2 were new), and once the file is handed over there is no reason to keep them.

- An export (window or `export_feedback`) takes only the remarks no earlier export had and marks them exported. With nothing new it writes all remarks again, so the owner can always get a file.
- «Очистить журнал» (shown after an export in the feedback dialog) and the coordinator's `clear_feedback` delete the exported remarks after a confirmation; remarks written after the export stay. The coordinator clears only when the owner asks. Nothing is deleted on its own.

## D-142 — A restarted coordinator chat is not reported as a takeover (T-190)

2026-11-16, Claude Code, coordinator feedback of 2026-11-15: after every update or restart of the agent the coordinator chat was told that "another coordinator chat was active before", though it was the same chat: a restart starts a new process with a new chat id.

- The active chat's record keeps the process serving it (pid, start token, boot id). A new chat that takes over is told about another chat only while that process still runs on this computer. A gone process means the same chat restarted (or an old chat ended): it takes over quietly. D-099 is otherwise unchanged: the newest acting chat is the coordinator, and a live old chat's wait still ends with `superseded`.
- When the process was not recorded (a record from an earlier version) or the process list cannot be read, the note is given as before, so a real second chat is never hidden.

## D-143 — Codex usage limits are read from the account every 10 minutes (T-191)

2026-11-15, Claude Code, owner's request: the coordinator must spread an overnight queue by how much of each agent's limit is left, without the owner typing numbers in.

- The background program starts `codex app-server` with the owner's normal Codex profile and sign-in every 10 minutes (first one minute after start), sends `initialize`, `initialized` and `account/rateLimits/read`, and stops the process with its group. No thread is created and no model is called; tools, plugins and MCP servers are turned off on the command line. A paused agent is not checked. A failed read keeps the last stored limit, writes one journal line and is tried again only at the next round.
- Both windows (about five hours and weekly) are stored with their percent and reset time; the window used the most leads. 90% or more is «warning», 100% (or a reached limit) «exhausted». The limit carries `source: "check"` and `windows` in `list_agents` and goes to the other computers in presence; a host before 0.80 refuses those two fields and gets the plain limit instead.
- The check is not a CLI run on a session: it takes no reservation in `active-runs.json`. Tests use a fake reader and a fake app-server; the real check happens only in the background program.
- Claude's task stream gives only status and reset time, and its percent is shown only to interactive sessions; Cursor has no known way. Both stay as before until a source is found.

## D-144 — A bright program icon: a dark speech bubble with eyes on yellow (T-194)

2026-11-17, Claude Code, owner's choice («самый первый вариант»): of six bright variants (agent with eyes, relay arrows, terminal prompt, network nodes, two bubbles, typing dots) the owner chose the yellow square with a dark speech bubble with two eyes. The shapes are the same in `internal/localui/assets/icon.svg`, `scripts/gen-icon` (Windows resources) and `desktop/macos/icon.swift`: a 464 px yellow `#FFC531` square with 104 px corners, a `#1B1B2F` bubble with a tail at the bottom left, white eyes with dark pupils looking right.

## D-145 — The coordinator computer supplies the model list (T-196)

2026-11-18, Codex, owner's correction. The coordinator configures its lists in the existing agent settings, including for providers installed only on other computers. For 0.82 executors, the coordinator advertises its own model choices in `list_agents` for that executor. It sends the chosen model in the existing task message with a flag marking coordinator selection. The executor validates syntax/provider and preserves its usual admission and launch checks. Its own CLI and account resolve the model and effort. Earlier executors and legacy task messages retain local-list behavior. No remote settings command is shipped.

## D-146 — The tray, one window per computer, and no Sparkle windows (T-184, T-199)

- Closing the window hides it in the tray (Windows notification area, Linux tray where the desktop has one, Mac menu bar). «Выйти» in the tray menu closes only the window, as closing it did before: the background client and its tasks keep running. Without a tray on Linux, closing closes as before.
- A second launch on Windows or Linux brings the open window forward instead of opening a second one (Windows: the window's class and title; Linux: `window.sock` in the data folder). The window is destroyed before the program reopens after an update, so the new copy does not find the old one.
- On a Mac the app is Sparkle's user driver: Sparkle still verifies, installs and relaunches, but shows no window; the page's update dialog shows the steps, as on Windows and Linux. Nothing is retried; an error ends the run and the old program stays.

## D-147 — A run closes after its report once the worker's own process exited (T-205, Q-030)

2026-11-18, Claude Code, owner's answer to Q-030: (b).
- A task run whose worker recorded its report or question, and whose own process (the launched CLI) was observed to exit, is closed even when processes it started still run in its group after the group was signalled. Their names and process ids go into the run's detail and a `leftover` log event; Messenger does not stop them further. The reservation is retired as for a clean run.
- If the worker's own process is still there, nothing changes (T-172: the run is described, not closed). Without a recorded report or question, or when the group's members cannot be listed, the run stays blocked as before (D-021). A cancelled run with leftovers stays blocked too.
- Cause found on the way: Messenger waited for the end of the worker's error output, which a leftover child inherited, so `Wait` never returned after the worker exited. Waiting for that output is now limited to a few seconds after the exit (`WaitDelay`), and output a leftover keeps open after a completed turn is no failure.

## D-148 — Larger window text (T-219)

2026-11-19, owner request for more readable text. The embedded window uses 15 px / 21 px for chat and composer text, and 14 px for the base UI and sidebar agent names. Secondary text and metadata use 13 and 12 px. Existing families and control sizes are retained. See [UI_STYLE.md](UI_STYLE.md).

## D-149 — Visible task event and finish times (T-223)

2026-11-19, owner request. Display recorded times next to report closure, questions and outcomes. Use the stored finish time in the right-hand task list when the task ended. Active rows keep their creation time (T-121); a completed row without a known finish time has no date. Local task history has the per-run timestamps. Remote events in a local thread carry the time this computer recorded them.

## D-150 — Owner notes to a running worker on another computer (T-224)

2026-11-19, owner request. Extend D-096 and D-122 to owner notes from the computer that gave the task. The existing network note message is idempotent and accepts an optional owner marker; a receiver before this change still queues it as a coordinator note. The sender records the author and notifies the original coordinator once that it queued the note. The worker applies the same state checks and reads the note when its current run ends. A peer that no longer accepts the note reports a refusal.

## D-151 — Readable action captions in task history (T-225)

2026-11-19, owner approved short captions with type icons and the existing right-hand disclosure arrows. The group count sits above the category breakdown. Use the provider description when supplied. Old history and actions without descriptions get conservative captions based on the recorded tool or command. Expanding an action shows the saved text.

## D-152 — One-line command group headings (T-226)

2026-11-20, owner chose status and elapsed time in the same size in the group heading. Count completed shell commands, or show the action count in a mixed group. The window shows live time only from a recorded shell start; remote time begins when the starter receives that event. The timing entries do not consume the visible feed allowance or appear in coordinator messages. Keep the existing tool rows, icons, command text and disclosure arrows.

## D-153 — On-demand agent CLI versions for the coordinator (T-227)

2026-11-20, owner asked for a separate coordinator command. `agent_version` runs the registered CLI's fixed `--version` command in a neutral folder on the selected computer. It neither opens a worker session nor checks account access, and returns only a validated CLI version, check time and result state. Remote requests use the existing network mailbox. Each request is claimed once. When the tool returns `waiting`, use the request ID to read its answer. Older remote clients ignore the new request.

## D-154 — Separate update arrow (T-228)

2026-11-20, owner chose a separate amber arrow with a round hover and keyboard-focus background. The installed version remains plain, muted text. Keep the local and remote update flows.

## D-155 — Running agent label and elapsed time in the sidebar (T-229)

2026-11-20, owner chose the soft background option. A running agent's name and model share a blue highlight that travels across the text. The elapsed time sits beside the model at the same type size, on a quiet blue background. With reduced motion or forced colors, the label is static. Use the existing running state for both local and remote agents.

## D-156 — Reconcile the computer version with an update result (T-230)

2026-11-20, owner saw a success notice while the same computer still showed its earlier version. Project the matching, recent successful result onto the broker's presence snapshot before sending the window response. The coordinator's roster uses the same reconciliation. A newer reported version wins. Failed and refused replies cannot change the version.

## D-157 — Use the project task row across the window (T-231)

2026-11-20, owner asked for timely task updates across the window. The project view supplies the task state, model and start time to the list and open conversation. The conversation fetch supplies history. The sidebar uses the same project rows for known work and preserves the local counts for other projects. A confirmed outcome takes a remote task out of a stale reported running count when the report identifies that worker. Unmatched remote activity still follows presence. Elapsed labels share a clock tick without redrawing the conversation.

## D-158 — Keep live command timing on the latest worker group (T-232)

2026-11-20, owner reported a timer on an earlier command group after the worker posted a new message. Only the latest worker action group can show a live timer. A later completion event can still give an earlier group its verified completed-command count. A previous group with an unmatched command start displays an action count. Command group headings and their timers use muted text. The running label uses a neutral sweep with the sidebar animation's timing. It remains static with reduced motion or forced colors. The elapsed time and earlier headings remain static.

## D-159 — Lighter conversation typography (T-233)

2026-11-20, owner found the conversation text visually heavy. Use the existing system font at 14 px regular weight with a 21 px line height for the message body and input. Use grayscale text smoothing where supported. The rest of the window keeps its type scale.

## D-160 — Compact agent rows in the computer list (T-234)

2026-11-20, owner chose the compact preview and then selected the variant with a comma and muted time. Use the task list's agent label size for the sidebar's agent name, model and timing. Place the muted running duration after a comma and space when the model is shown, with no background. Preserve the blue highlight on the agent and model, and let long labels give way to the duration.

The owner also asked for a consistent size within each task card. Use 12 px throughout the card and weight 500 for the task title.

## D-161 — Static blue running labels in the computer list (T-235)

2026-11-20, owner requested a static activity label. Use the task list's running status color for the sidebar's running agent and model in both themes. The elapsed time stays muted. The command status animation in the conversation follows D-158.

## D-162 — Show running work and reported worker models (T-236)

2026-11-20, owner saw a yellow duration and missing model on cards of remote computers. Running work takes precedence in the sidebar when the agent also has a task waiting. The count includes running and waiting tasks. The timer reflects running work, and the tooltip gives the waiting count separately. A waiting-only row labels the wait explicitly. Forward a valid model reported by the worker to the computer that assigned the task. This is display metadata and never changes the requested model or task state. Older clients can ignore the message. If the worker did not report a model and the coordinator did not select one, show that the model was not specified on known task rows in the sidebar.

## D-163 — Inline waiting status (T-237)

2026-11-20, owner asked to align the sidebar waiting label with the running duration. Place it after the model with the same comma separator, and use the waiting color for the name, model, separator and status. The task card shows its wait text in the regular status position without a dot.

## D-164 — Match typography for equivalent window elements (T-238)

2026-11-20, owner asked to align computer and task names and review the window's typography. Use a shared 14 px medium style for computer and task names in the lists and statistics. Their metadata remains 12 px. Confirmation headings use the settings section style. Project instructions are prose and use the same system text as other plain-text fields.

## D-165 — Label the live local coordinator (T-239)

2026-11-20, owner approved the lowercase «координатор» label beside the computer name. The window shows it on this computer’s card while the active chat of the selected project (D-099) has a live local process. Reuse the server label style. Historical connections and peer presence do not establish this role. The label refines D-064 for this computer. A handover between local chats leaves network task routing unchanged.

## D-166 — Sort statistics from the column headers (T-241)

2026-11-22, owner chose clickable date, duration and token headers. Default to newest first. Each header reverses the order on a second click. Rank the filtered period before taking ten rows. Duration is elapsed time from the first worker launch to the latest task completion, including pauses between runs. The executing computer sends the elapsed value on completion, so network delays and clock skew do not affect it. Leave missing timing blank and exclude it from duration ranks. A completed task with known timing can appear in the duration ranks even when the agent reported no usage. The token totals and existing date and token lists keep their usage-based scope.

## D-167 — A Codex reconnect is provisional (T-242)

2026-11-22, owner reported a completed change whose saved report was attached to a run that Messenger could not confirm. A Codex error notification in the form `Reconnecting... N/M` is provisional. A later explicit `turn.completed` clears that notification. A terminal or unknown error still fails verification. Without completion the run keeps its actual failure state. Classify the model-capacity diagnostic as overload and show that the provider did not confirm completion. The saved report remains available as unverified text. Preserve D-021 and D-147 and never retry the run automatically.

## D-168 — Attribute the original task message to its sender (T-243)

2026-11-22, owner saw a task from Claude labelled as Codex. The project connection record describes the last initialized client and cannot attribute messages. Record the assigning chat's provider at `start_task` and carry it with the task. The optional `coordinator_model` is supplied by the coordinator only when it knows the active model. The worker model is separate. Use the same provider icon as in the worker header when the sender is known. Show the generic coordinator label when the sender is unknown, including existing history and follow-ups with no attribution.

## D-169 — Keep a manual order for the computer list (T-244)

2026-11-22, owner asked to rearrange computers by dragging their cards. Save the order in this window's local storage, across projects. Use the lasting computer ID where available. New computers follow the existing order. The keyboard can move the focused card with Alt and the up or down arrow. Clicking a card still filters by that computer.

## D-170 — Reopen the window after a remote update (T-240)

2026-11-22, owner requested that the window catch up after a remote update. On Windows and Linux the window observes the local background client, including when hidden in the tray. It reopens itself only after the client reports the newer version in the signed channel and the recorded program file matches that signed archive byte for byte. The existing window relaunch path closes the old desktop UI before starting the new program. This handoff does not stop or restart the background client. Older windows lack the check and must be exited and reopened once.

On Windows, the update relaunch and the installer's handoff to the installed app use a process creation flag that suppresses the console. The native desktop window opens normally.

## D-171 — Use saved remote progress when elapsed time is missing (T-247)

2026-11-22, owner reported a remote task that ran for about three hours but had no duration in statistics. The executor's exact elapsed time takes precedence. For a completed or failed remote task without it, estimate from the first worker activity received to the recorded completion, and mark the value with ≈ in the table. No estimate is made for local cancellations or records without worker activity. The date and duration views include timed tasks without reported usage; token rankings and totals use reported usage.

## D-172 — Attribute each coordinator message separately (T-248)

2026-11-22, owner asked for the same sender name and icon on subsequent coordinator messages. The messaging tools record the calling chat's provider and its optional explicit model on each answer, continuation and note. Send this metadata with the existing remote messages, reuse the message header from D-168, and show the origin's recorded continuation in its task history. Older records and unrecognized clients retain their stored attribution. The main chat shows no author label on owner messages or on outgoing messages without a known provider.

## D-173 — Notify the coordinator when Codex is slow to exit (T-249)

2026-11-22, two Windows workers still held their task locks long after their completed turns. If the recorded Codex worker process is observed alive after the one-minute grace period, publish one `worker_still_running` event per run through `wait`. Use the task's existing event route for remote tasks. The observation describes a delayed exit and can be followed by the ordinary verified result. The run remains subject to D-021 and D-147. The event does not mark its computer idle or trigger a cancel or retry.


## D-182 — Stage project data before switching the live queue (T-258)

2026-11-23, owner requested a database per project and a database for the computer's common state. Use a project-scoped SQLite snapshot as the first inspectable migration component. A snapshot contains the selected project's history and has a format marker that prevents ordinary queue startup. It leaves the computer's existing queue intact. Live migration, network delivery and the archive workflow are tracked in PROJECT_STORAGE.md. D-066 remains in effect until the archive lifecycle is implemented.

## D-184 — Start broker write transactions before reading mailbox quotas (T-262)

2026-11-23, concurrent mailbox sends reproduced SQLite error 517 on the 0.95 broker. Begin broker write transactions with `BEGIN IMMEDIATE`, so contention waits at transaction start under the existing busy timeout. Keep the quota checks, duplicate check and insert together and preserve the existing operation IDs and delivery rules.

## D-185 — Finish revision reads and discard expired SQLite connections (T-263)

2026-11-23, a Mac running 0.95 repeatedly returned SQLite 517 while its legacy database remained active. The pinned SQLite driver can abandon live rows when interrupted while returning a result, leaving a stale WAL snapshot in a persistent pool. Keep revision reads cancellable while acquiring a connection, then finish the indexed query before returning the connection. For store transactions, discard a connection reporting 517 after rollback. Retry once only when `BEGIN` failed, before running any operation. If the first window snapshot fails, show that the projects are unavailable. Do not change migration, session ownership or receipt rules.

## D-186 — Loading indicator instead of the welcome; the welcome only on first run (T-265)

2026-11-23, the owner saw the welcome flash while switching projects, and a server without agents always showed it. The window now chooses the top task before drawing the new project, and while the project or the chosen conversation is loading the pane shows the start screen's spinner after 200 ms. The welcome is shown only until this computer has seen its first task (its own or another computer's) or serves the network; this is remembered in the window's local storage, so a cleared storage shows it once more. Afterwards an empty project only says «Задач пока нет».

## D-187 — Keep shown data in place while new data loads (T-266)

2026-11-23, after the window became faster the owner saw blocks jump: choosing a computer, a period or a project emptied the statistics and the task list for a moment, so the page shrank, its scroll bar vanished and both came back. The statistics now keep the shown numbers until the new ones arrive (the computers card and chart period follow the numbers on screen), and a project switch keeps the previous rows in the task list, inert and marked busy, until the new project's view arrives. Nothing new is shown as loaded before it is, and the old rows cannot be chosen.

## D-188 — Unroutable network messages are skipped; unpublished tasks are closed (T-267)

2026-11-23, a review of the 0.95 per-project storage found that one network message without a task route stopped the whole inbox for good: the cursor never advanced, so no later message from any computer applied. The single database skipped such a message, and the per-project path does again: a request or a reply that no route matches, even after rebinding the peer, is acknowledged and dropped; a route whose project database lacks the task is skipped the same way. A start for a project that is visible but missing from the storage catalog, or whose database belongs to another project, is refused, so the computer that gave it learns why. A task whose explicit start failed between the project commit and the computer commit (no route) holds no resource and cannot launch; at the next start of the client it is failed with a reason and its route is published, and a start held for another computer is dropped. It is never started on its own, because its start reported an error. Tasks received from the network are left to the redelivered start. Starting a run no longer reports a failure of the computer commit, which only held the writer lock. If activation of per-project storage stops before it selects a generation, the client keeps the single database and tries again on its next start; once a generation is selected it never falls back.

## D-189 — The chosen computer is shown only by its card; the project page is a column of cards (T-268 to T-271)

2026-11-24, the owner found the computer chip redundant: the sidebar already highlights the chosen computer, and the chip moved the task list down. The chip is gone from the tasks, the agents and the statistics; a second click on the card or a click on empty sidebar space shows every computer, as before. Because nothing else shows the choice, a chosen computer whose card leaves the list stops filtering. On the statistics the period tabs and the lists are one control height and sit from the left edge. The project page is split like the server page: settings (name and folder), the MCP plugin, the shared worker instructions with their own save status, and removal. A worker's picture opens in a large viewer (wheel, buttons, keys and a click zoom; a zoomed picture is dragged; arrows step through the pictures of one message) instead of growing inside the chat.

## D-190 — Current work through state indexes; computer order by lasting id; a quiet hidden window (T-272 to T-276)

2026-11-24, owner asked that the update's work count read only current tasks and that the program not waste resources. The work conditions select task ids from the tasks and runs in a current state (`tasks_state`, `task_runs_state`) instead of testing every task; the meaning is unchanged. A project database made earlier gets the indexes when the client opens it; a failure there only leaves the slower plan.

The computer order file keeps, beside the order, which lasting computer id each network peer id had. A report briefly without the lasting id (the fallback after a refused report) no longer changes the card's key.

The window names every model through one rule (`modelName`), the statistics filter included. While the window is hidden it draws no timers, does not ask for statistics and asks for the network once a minute; the task list and the change watch keep running, because notices depend on them. Between words the window uses a comma or a colon, not «·».

## D-191 — Automatic updates per computer, set only by its owner (T-277)

2026-11-24, owner's request. Each computer has «Автообновление» in «Настройки программы», off by default. It is stored in that computer's client and changes only through its window or command line: no network message, coordinator tool or other computer turns it on. While it is on, a Windows or Linux client (and the Linux server service under systemd) looks for a newer signed release every 30 minutes, as the window does, and queues one update of this computer for each newer release through the queue of T-155: no new tasks while it waits, the install when no task runs, then the client restarts. A release whose update was queued once is never queued again on its own, whatever the result (no automatic retry); a newer release is. A failed look changes nothing. The Mac is updated by its app and keeps its button (Q-031).

## D-192 — A task of an earlier network belongs to no current computer (T-278)

2026-11-24, owner's report. Peer ids are per network and «host» names whichever computer runs the server, so after the network was made again an old task's peer id can name another computer: tasks sent to ПК-2 when it served the network showed on the VPS card. Tasks from before 0.61 have no lasting computer id and are never rebound (D-115). Such a task (its `remote_broker` or origin broker is not the current network) now has no computer id in the window: it is named by the stored name or «компьютер прежней сети» and shown as without contact, as before. The computer filter and «Убрать все» match a task's peer only in the current network; the shared list leaves such tasks out; the usage page counts them under their own old computer, never under the current one. Nothing in the task, its runs or its reservation changes, and a cancel or answer still goes only through the existing paths.

## D-193 — Cancel only the chosen queued update (T-280)

2026-11-24, the owner reported that an already-updated computer still refused new tasks while another project was running. A queued update is machine-wide. The running build can finish a known target it already satisfies, or a request whose signed channel check shows the running build is current. An unavailable or unverified channel leaves the queue intact. The coordinator can cancel an observed request by its exact ID through the authenticated mailbox. Only the supervisor's update loop removes it, with any launched helper or result fenced. Running tasks, process reservations and the automatic-update setting are unchanged.

## D-194 — Order release candidates by preview build (T-282)

2026-11-24. The GitHub release list can put a new build behind older builds. Sort preview tags by descending numeric build before selecting the platform package. The signed manifest must match the chosen tag. Keep the existing single API request and signature, archive and downgrade checks.

## D-195 — Verify upgrade discovery from installed clients (T-283)

2026-11-24. Validate both the published release and the first signed package visible to the legacy updater. A route through 0.101 or newer is sufficient for 0.99 to recover numeric release ordering. Recovery is limited to renaming discovery manifests in 0.98 and 0.99 after checking replacement packages.

## D-196 — Public release 1.0 (T-284)

Show 1.0 in the window, About panel and release title. Its signed version and tag retain the three-component version and numbered preview suffix understood by installed clients. Compare the sequential build for upgrades.

## D-197 — Queued updates and their shared controls (T-287)

Give an accepted update five minutes to start on the receiving computer. Only expiry of the waiting request releases the update gate. The installer owns an update once it starts. Publish request identity and phase through the broker for every open window, independent of the selected project. An available update uses a download arrow. Waiting and installation use a rotating circular arrow. Where cancellation is supported, the waiting arrow switches to a red cross on hover or keyboard focus.

## D-198 — Reconcile update state by request ID and numeric build (T-289)

The window orders numbered builds by their numeric suffix, following D-196. A receiving computer can clear a shared queued or installing mark by reporting an empty queue after it has reported that request's ID as pending. The broker commits both changes together. A result can advance the reported build while an independent update remains pending under its own ID. Neither queue removal nor a notification substitutes for evidence of an installed version.

## D-199 — Compact computer cards and macOS menu bar clicks (T-292, T-293)

Use a shared gray header, the same gray body on every computer card, and an accent tint on the local header. Selection changes the border. A gray outlined monitor has a green dot while online and a bold red cross while offline. Both markers occupy the same 8 by 8 px area at the lower-right corner. Keep the monitor outline visible through the cross. Mute offline names and use a 10 px gap after the monitor. The macOS menu bar button opens or restores the window on primary click. Its context menu supplies Open Window and Quit on secondary click.

## D-200 — Show a queued update cancellation (T-294)

The window replaces the cancel control with an hourglass during submission and while the local client has the exact cancellation queued. The server status carries pending cancellation targets, so redraws and reopenings preserve the indicator. A new window submission for the same pending cancellation reuses its operation, including after a lost reply. The target's actual update state still determines when the download arrow returns.

## D-201 — Window tooltip wording (T-295)

Use sentence case without an ending period for short tooltips. Keep normal punctuation for multi-sentence explanations. A button tooltip names the action. Use a complete sentence when the tooltip explains a setting and a colon when it pairs a label with the selected value. A noninteractive update indicator describes its state, and a cancellation button exposes the state as an accessible description.

## D-202 — Observe quiet Codex workers (T-290)

After ten minutes without output, publish one advisory per silent period if the recorded Codex process is still alive and there is no tracked command or ended turn. New output starts a new observation period. Keep the one-minute exit warning from D-173 for a completed turn. Both events follow the same task and project as the report. They do not complete, stop, retry, or unlock a task.

The coordinator's task list reports elapsed time since the latest worker output and names a currently observed command when available. Command timing comes from the existing task feed and stays on that task's route. For a remote command, the time is when this computer received its start. A full timing history or an unknown worker state omits the active command rather than guessing.

## D-203 — Stop from the task list (T-291)

An eligible task row offers Stop the task in its context menu without changing the selected conversation. Both entry points share the existing stop request and pending state. Finished tasks, read-only tasks and unreachable workers have no stop item. While a stop request is pending, its item is disabled.

## D-204 — Resolve the update card against the exact reply (T-296)

A completion reply used by an update notice also advances the phase and confirmed version in the same window render. For the same request ID, a final reply takes precedence over older shared watch or presence data, and an installation reply takes precedence over a waiting phase. The broker still distributes update changes to all windows. A reply cannot close a different request. The cancel cross stays available while a supported request waits. The installing indicator shows when the installer owns the request.

## D-205 — Tooltips for clipped notification text (T-297)

Keep the footer's three-line limit from T-181. Expose the full text on that part of the notification only if it is clipped at the current window width. Recheck when the footer changes size.

## D-206 — Exact update cancellation tolerates stale presence (T-298)

The update watch can already identify a waiting request while the roster is late. Keep its cancellation control for a supported device and queue the exact request through the current broker. The receiver checks the request and decides whether cancellation still applies. The implicit coordinator command still needs fresh presence to select a request, and the window hides cancellation during installation.

## D-207 — Retain useful helper logs (T-299)

On the first journal write after startup and at most once per day thereafter, remove generated startup and remote-update logs last modified more than seven days ago. Keep the current process's output files and the newest nonempty file of each kind. The event journal uses its existing size-based rotation.

## D-208 — Close the idle coordinator timer proposal (T-300)

The owner removed the proposal from the plan. On macOS, `codex queue --resume` started a new turn in the same finished chat with a reachable isolated App Server and simulated model responses. Both the standalone CLI and the CLI bundled with the desktop app passed. The desktop setup under investigation did not expose the default control socket. The isolated no-shared-server run warned that the thread could not be resumed, returned exit code zero, and started no new turn. Keep the waiting behavior in D-124.

## D-209 — Read idle computers without a write lock (T-301)

After reading events for `wait`, look up idle computers in read-only SQLite transactions. Read task state from the selected project and computer identity and names from machine storage. The legacy layout uses the same read snapshot for both. Batches without a completed-task event skip the lookup. In the isolated MCP timing probe, the writer-held case fell from about 1.27 seconds to 0.23 seconds for both client identities. This measures delivery of a committed report through an active wait.

## D-210 — Expand parallel agent tasks in computer cards (T-302)

For multiple active tasks of one agent, show the agent and localized task count. A disclosure reveals each task's confirmed model and elapsed time or waiting status. A task title identifies a run whose model is still unknown. Group opening and focus survive redraws within the current project and network. Single-task lines keep their compact format.

## D-211 — Show the stop request in place of the task controls (T-303)

While stopping a task, show the submission, queue or sent status in place of the composer field and its controls. The task context menu shows the same status as text. Resolve a retained menu listener against the current task row so a broker acknowledgement cannot bring back the stop action. Keep the local acknowledgement through refresh until the task records an outcome. An explicit refusal returns the composer with its draft.

## D-212 — Mute idle agents and fit both computer roles (T-304)

Use the same muted color for idle agents and other secondary text in computer cards. When the local computer hosts the network and coordinates the selected project, join the two role labels with a comma. Keep the group beside the computer name if it fits with the presence mark, version, and update action. Otherwise place the group below the name, keeping both labels readable at the minimum width. A card with one role keeps its layout.

## D-213 — Compact waiting rows and computer roles (T-306)

The owner replaced the second-line role layout in D-212. Show both roles on the heading line. Use the full labels when they fit, abbreviate the coordinator label when needed, and show labeled icons when the abbreviation also needs more space. Use a single icon labeled with both roles if the update control leaves less room. Reassess after resizing or an update control changes the available space. In an expanded agent group, the model or task title and the short waiting status share one yellow line when space permits. The detailed reason, including who should reply, stays in the tooltip and in the task pane.

## D-214 — Align the computer-card heading (T-307)

Give the computer name and roles a common text baseline. The labels share a 21 px line box, with 13 px for roles and versions, and 14 px for the computer name. Center the version and draw the monitor, role and update glyphs in centered 14 px squares. Keep the larger clickable update control and the matched online dot and offline cross on the monitor.

## D-215 — Separate computer contact from task launch evidence (T-308)

The broker reports authenticated contact age separately from agent report age. Both ages continue to increase while the viewer receives no new roster. The computer card and a task's remote contact state can use either fresh signal. Worker state still requires a fresh agent report. Presence reads take a read-only SQLite snapshot. The task list uses a fresh worker entry from the assigned computer for the exact task when confirmation of the launch has yet to arrive. This changes the display and leaves task state, reports and resource ownership under the existing mailbox and supervisor rules.

2026-11-30, the owner shortened the lost-contact status for open remote tasks to «Связь потеряна» (T-126). Keep the detailed contact tooltip and preserve the recorded task state.

## D-216 — Show available actions in task context menus (T-309)

The task context menu includes Remove from list when the existing removal rules allow it. If no action is available, the menu stays closed. An existing stop request still shows its status.

## D-217 — Show the agent while its model is unknown (T-310)

Replace the task-title fallback in expanded computer rows from D-210 and D-213 with the agent name. In a running row, append the confirmed model to the blue agent label and follow it with a muted comma and elapsed time. A waiting row uses its confirmed model or the agent name before the yellow waiting status.

## D-218 — Export the evidence and measure model efficiency (T-311–T-313)

D-315 retires the model comparison and retains task-level Statistics and export.

Export one versioned JSON file on demand from Statistics. Apply the selected project, local calendar period, computer, agent and model filters. Use the finish time or, when none exists, the last update time. Stream the matching task records known to this computer beyond the ranked window limit. Include task IDs, a remote origin ID when recorded, titles, state, timestamps, duration and task-level usage. Use the last reported model for the model filter when present and fall back to the requested model, as on the page. Keep both identities and their effort levels distinct in the file. An absent usage total or reported model is unknown. Cache reads and writes are parts of input. Reported price, when present, may cover only part of the task. Export adds no background reads, network traffic, or schema migration.

Capture task type and difficulty as optional structured fields on the coordinator's assignment. Keep the labels set before work starts and out of the worker's prompt. Record explicit acceptance or return separately from execution state. Distinguish an implementation mistake, missing scope, unclear assignment, changed requirements, a technical failure and a model limit. Link a replacement task explicitly to its original within that project. Treat an independent follow-up as new work. For older tasks, leave absent labels, reviews and attempt usage unknown.

Capture provider-reported model, effort and usage once per run using its durable identity, including runs with partial usage and another model picked for the retry. Deduplicate mirrored results. Keep run attribution and issue-level totals separate. Evaluate the strategy of picking an initial model by counting all linked attempts through acceptance, including a stronger model finishing a cheaper model's work. Count the outcomes that ended without acceptance and the fraction that was reviewed alongside the accepted cohort. Use active runtime and elapsed time through acceptance as different measures.

Compare within project, task type and difficulty. Show sample and coverage counts next to average, median and nearest-rank P90. Count first-pass acceptance among reviewed original tasks and show how many are still awaiting review. Distinguish uncached input, output, cache reads and writes. Cache behavior and model prices differ, so raw token counts alone do not establish monetary savings. Keep tasks where the actual model is unknown in their own coverage count. Where enough comparable work exists, rotate eligible models on low-risk assignments with the same acceptance checks before adjusting the model guide. The historical task totals and execution states are suitable for a first baseline. They cannot establish first-pass quality or recover usage by run.

`start_task` accepts optional `task_type`, `difficulty` and `retry_of`. `review_task` takes `task_id`, `op_id` and `result`. For `returned`, include `reason`. Pass `report_at` from `tasks.finished_at` to guard against reviewing a newer outcome. Clients use the fields and tools advertised by their connected MCP server. One explicit decision belongs to one outcome. The task state and retry policy are independent of that decision.

Three additional tables hold assignments, reviews and attempts in the corresponding project database. Migration creates the tables without rewriting existing task or run rows. A legacy database or a project snapshot can be read before those tables exist. On the wire, assignment and outcome associations are optional. A small attempt record follows the existing durable mailbox and older executors can complete work without it. The worker prompt and base task/result fields stay compatible. Review and model comparison do not require a model call.

The comparison uses the original task's creation date and initial reported model. If historical evidence contains exactly one local execution and an observed model, use that model for its initial identity. Otherwise leave missing initial identity unknown. The acceptance rate divides accepted tasks by reviewed tasks. When a model filter is set, the requested selection can find these unknown cases. Include linked tasks even after a model or machine change. Display first-pass results only when comparable attempt evidence exists. A cumulative token or runtime sample requires continuous attempt coverage and an outcome matching the latest attempt for each task in the chain. Token samples also reconcile with the recorded task totals. Timing from assignment to review is available separately. Missing telemetry leaves the sample out. The window limits the displayed groups and the JSON includes all of them. There is no background comparison refresh.

The period tabs, agent and model filters stay together on the left. The chart and upward export buttons sit on the right and can wrap together in a narrow window. Each has a localized tooltip and accessible name. The chart button opens a table grouped by type and difficulty. Each row shows the group task count in muted text beside the model name, accepted and first-pass percentages, median token usage, and median time to acceptance. The count represents the entire group. Each percentage keeps its own denominator. Hover or focus a percentage to see the exact fraction. Groups share one background and have a rule between them, with matching vertical insets above and below the rule. The leading row arrow opens a rounded panel with the outgoing message background and radius. Its table shows the mean, median, 90% threshold and sample size for token usage, active runtime and time to acceptance. The threshold is the value at or below which at least 90% of measured tasks fell. The JSON carries the original counts and `p90` field.

## D-219 — Show one centered update indicator (T-314)

The circular update arrow uses a centered arc and a rotation origin at the center of its SVG view box. Remote update cancellation keeps its existing behavior. During a local Mac download, installation or restart, the visible glyph switches from the download arrow to the circular arrow. Download percentages remain in the progress dialog. Clicking its backdrop keeps the dialog open while the update is active. After an error, the dialog can be dismissed and the download arrow returns if the release is still offered.
## D-220 — Close and copy pictures in the viewer (T-315)

The Mac title bar pauses its drag zones while a modal is open. This lets the modal receive pointer input across its header and backdrop, including the picture viewer's close button. The main window's drag zones return when the last modal closes.

The picture viewer's Copy button puts a PNG of the selected image at its original pixel dimensions on the system clipboard. The current zoom and position belong to the viewer. Success and failure are reported inside the viewer.
## D-221 — Show two selected projects in one computer list (T-316)

Show the split control beside the project heading when there are at least two available projects. Each side has its own project picker. Both selections share the computer list and order. Inside each card, an inset divider separates the two groups of agent names, models and statuses. Expanded agent rows use the computer card's surface. The right pane shows one active project and computer selection. A change to the inactive picker preserves the active conversation and its draft. Closing the split retains the active project and restores the normal layout.

The inactive column reads only current local and shared activity from the existing project records. Reported project folders and observed work determine which peers are shown as part of each project. A peer with no readiness report keeps its normal agent inventory.

With the split open, Statistics starts at Selected projects. Its project picker can narrow the calculations and JSON export to either project without changing the active conversation. A combined request carries both project keys. Totals and task order are calculated across their available records, and projectless peer totals are excluded. Model comparison preserves separate cohorts per project. The combined JSON includes the selection in metadata and identifies each task and model cohort by project. Single-project export keeps its existing shape.

## D-222 — Keep sidebar card spacing when showing two projects (T-317)

The computer card body owns the vertical inset in both modes. Project columns add horizontal padding only. Collapsed agent summaries and project status labels truncate within their columns. The taller column determines the space a card needs when there are additional agent rows or expanded parallel task details.

## D-223 — Fill the selected computer and project (T-318)

In split mode the selected project's half is filled from top to bottom, including the shared computer header. Each half selects that project's computer from either the header or the agent area. Controls within the card keep their own actions. In single-project mode the same fill covers the full card. Selection changes the background without changing card geometry.

The window remembers the last computer filter for each project while it is open. Selecting an active half again clears the filter for that project. The task list and conversation still follow one active project and computer.

## D-224 — Use one agent roster per computer in split mode (T-319)

Both columns show the computer's enabled agents even when it has no folder for one of the projects. A paused agent with active tasks in either column remains listed in both. A computer that reports no agents shows the existing no-agents message in both columns. Project activity decorates those rows with running or waiting status, model, and time. If activity is still loading or unavailable, the rows remain visible with a status tooltip.

This replaces the sidebar's folder-based filtering in D-221. Reporting configured folders to the coordinator and validating a task's destination continue to use the existing readiness data.

## D-225 — Distinguish the project halves with color (T-320)

The right half uses a neutral tint in place of the divider. A neutral hover highlight covers the project half under the pointer, including its portion of the shared header. Hover and click use the same card midpoint. The blue selection fill takes precedence. Card geometry and single-project styling stay the same.

## D-226 — Label both visible projects' live local coordinator (T-321)

In the split sidebar, the shared header shows the coordinator label when one or both displayed projects have a live local coordinator. The tooltip lists those projects. Both snapshots use D-165's process identity check. Server roles still come from network status.

## D-227 — Let the workspace stay open while an update is waiting (T-322)

Choosing to wait dismisses the restart prompt and shows a status button. It opens the waiting details and their close button only dismisses those details. The window keeps submitting unforced restart checks while the older client is running. In split storage this checks all projects irrespective of screen selection, and an unknown count keeps waiting. Exiting the desktop app stops the window's checks until it opens again.

## D-228 — Separate the project tiles with the picker gap (T-323)

Each computer keeps one row in the split sidebar. Two independently rounded tiles use matching neutral colors and the project pickers' gap from top to bottom. The left header holds the computer name and roles, and the right holds the update control and version. Hover brightens the pointed tile, and selection fills the chosen tile blue. The gap is inactive. This replaces the right-half tint and shared header from D-225.

## D-229 — Switch the Statistics project when a computer tile is chosen (T-324)

Statistics opens with the combined project scope until the user picks a project in Statistics or clicks a split computer tile while on that tab. A tile applies its project to the existing Statistics project picker and its computer to the computer filter. Clicking the active tile again leaves the project selected and clears the computer filter. The picker still offers Selected projects for combined totals. The same scope applies to model comparison and JSON export.

## D-230 — Show both displayed projects' tasks with no computer selection (T-325)

In split mode the right panel groups tasks by the two displayed project titles whenever the computer filter is clear. Each group includes all computers, the usual task status sections and its own completed-history pages. The active conversation remains singular. A task from the other group opens in its own project while the combined list remains visible. Selecting a computer tile scopes the list to its project and computer. Deselecting it restores both groups. Bulk actions remain scoped to the group that contains the button.

## D-231 — Preview the computer-grouped task sidebar (T-326)

The chosen layout groups current tasks by computer under Projects, with an All or single-project scope. Show the project name on task rows in the All scope. Use a neutral gray row for selection, a visible gap between tasks, blue for the model while working and yellow for the model and waiting label. Keep the chat centered and use the existing icon to open the archive on the right, initially collapsed. Mark the local computer through the existing monitor outline and preserve its connection indicator and header spacing. Verify changes on the real window assets using fictional browser fixtures before bundling them in a later update.

Keep the same leading inset for every task title and subtitle as the left pane is resized. Extra width reduces wrapping. Use the section spacing token above and below grouped command summaries in the conversation, keeping the individual command lines compact. The loopback preview includes two command groups so the expanded and collapsed states can be compared.

Put the project picker beside the Projects heading. Use the compact spacing token within and between task rows, with the same gap between computer groups, whether they are collapsed or expanded. In the All scope, put the muted project name and a comma before the task title. Both use the same regular weight. Reserve the second line for the model and elapsed time or waiting state.

Use whitespace between computer groups. The full computer header is the disclosure button when it has tasks, with a row-wide hover and focus fill and separate update controls. Match the gap below an expanded header to the compact gap between task rows. Statistics has its own project and computer selectors, covering all registered projects and the whole network by default. Keep efficiency and export controls at the right edge of the filters. Agents has its own computer selector and starts on the local computer. Its remote view remains read-only.

Leave a control gap below the Projects divider and use the same trailing inset for computer headers and task rows. Join the agent and model with a space and append the role after a comma. Use the same typography throughout the author label, with a muted role. In computer headings, append each role after a comma in the same typography as the name, with the coordinator before the server when both apply. Use a six-tooth gear icon for Settings and group it with Feedback at the start of the desktop sidebar footer. Give each loopback task its own conversation with coordinator and executor messages and two command groups for reviewing line wrapping and paragraph spacing. Animate the task list height when disclosing a computer. Omit the disclosure arrow and keep the full header interactive, with the selected task fill already present. Use immediate updates in reduced-motion mode.

Show only the centered creation date and time in the preview chat header. Keep the displayed date and conversation in place while a selected task loads, including across projects. Its controls are inactive during the transition. Replace the date and messages together when the selected task is ready. Use the loading pane when there is no conversation to keep. Keep worker inactivity notices in the conversation.

Use the same compact vertical padding on computer headers and task rows. Share task card padding, radius, and hover and selection fills between the two task lists. Keep the compact gap between neighboring cards. Drag by the computer header to reorder the whole group, or use Alt+Up/Down while the header has focus. Show the visible header with the computer name, icon, and version as the drag image, using a translucent fill and a blue insertion line between computer groups. A click still discloses the group. Save the order through the existing machine-order endpoint. The loopback preview retains fixture ordering in memory across page reloads.

Let computer headings blend into the sidebar at rest, with their translucent drag image preserved. Use the same neutral hover fill for computer headings, unselected task rows and quiet icon buttons. Keep selection brighter. Give each task row and its section label equal 12px horizontal padding. A wider task panel makes the card wider and the text less likely to wrap; the title remains at the left inset and the date at the right inset. Outgoing message bubbles use 12px on all sides.

Remove the tab strip from the conversation and place the list toggle at the top right, directly before the window controls in the frameless layout. Open General, Agents, Project, Server, and Statistics from the footer gear in a large modal with internal navigation, preserving the conversation behind it. Keep the local version and updater in the footer, with the right-aligned version matching remote version typography. Keep Settings and Feedback at the left and the updater immediately before the version, using the same glyph size, button size and neutral rounded-square hover fill for all three. The footer and computer rows use the same 4px gap between the update button and version. Keep a compact gap between a project heading and its first archived task. Use matching icon and hover-area sizes on remote update controls without increasing computer header height. The matching left and right task card spacing includes a 2px gap between text lines. Reveal the remote version and update control on computer heading hover or keyboard focus, with persistent visibility on touch-only layouts.

The left panel contains running, waiting, planned and attention-needed tasks. Archive contains finished, failed and cancelled tasks, grouped by project in the All scope. Its agent filter and pagination apply to the archive. Extend the sidebar dividers under Projects and above the desktop footer to the panel edges while keeping their content inset. Match the Projects and Archive header alignment, spacing, and filter styling. Extend the Archive divider to both panel edges and the vertical border to both workspace edges on desktop. Use the shared 16 px composer surface radius and 8 px control radius.

Start Archive cards with the subdued completion time, using capitalized Today and Yesterday with the time and a calendar date with the time for older tasks. Show the computer in the time tooltip along with the task dates. Follow the time with the sidebar-style task title, including the comma-separated project prefix in All mode. Show agent and model, duration or terminal status, and reported tokens below, separated by commas. Abbreviate the archive token unit to t. and keep the complete count in the tooltip. Use the same compact provider logo in each task list. Both lists ellipsize long titles and metadata in one line and expose the full text in tooltips. Keep project grouping for pagination, without separators. Put Clear archive above the rows. It applies to the selected project and agent scope and retains records used by statistics. Use a compact inset in General settings.

Keep the owner composer editable in an active task while Send is temporarily unavailable, including a lost remote connection. Leave one content gap between a warning and the reply composer. Preserve the draft when the same open task changes between a message and a question. Keep routing through the owner window and use the confirmed task state when sending.

In the Projects sidebar, align active-task text with the computer name. Include the computer icon width and label gap in the task's leading inset. Keep the hover, focus, and selection surfaces full width. Align the chat heading with Projects and Archive, showing the full task name above the date or New Task in the draft. Show individual message times on hover and keyboard focus, above the worker header on the left and below outgoing messages on the right.

## D-232 — Start a task in the owner window (T-327)

Put one always-visible New Task plus immediately to the right of the Projects picker. It opens an empty conversation with the project and computer below the message field and the model aligned to their right. Selecting a task leaves the composer. The draft project defaults to the selected filter or current conversation project and the model picker uses the agent models listed by the chosen computer. Sending uses the same task admission and operation ID as other task starts, with the window as the assigning owner.

A direct question or report goes to the owner window. Finishing a report closes the task through the usual run outcome handling. An older worker can still send a question with the coordinator audience; the initiating window owns the answer and forwards it with the audience the worker expects. Coordinator assignments retain their existing routing. The preview uses fictional conversations and a simulated report.

## D-233 — Open Statistics separately from Settings (T-334)

Put a chart icon beside Settings and Feedback. It opens a Statistics dialog with the existing charts, filters, efficiency report, task links and JSON export. Settings opens at General and lists Server, Project and Agents below it. Use the existing outline icons for the section labels. Both dialogs are centered and share a 900 by 640 px cap, with proportional margins on smaller screens and internal scrolling. Closing either dialog returns to the open conversation and keeps its draft. The consumption and efficiency reports occupy the same position below persistent filters and use the shared card heading. Changing filters keeps the selected report open. Model names open the details directly without a disclosure arrow. Models are indented one control gap from the group title and the details panel one more. The Agents section uses an outlined robot icon.

Use the caption height for the Settings, Statistics, agent settings and model picker headers. Agent settings place controls opposite each label and use the standard divider between rows. The model picker uses the standard input style and scrolls its list independently with spacing beside the scrollbar.

## D-234 — Balance message and task insets (T-334)

Use the content spacing token vertically and the section spacing token horizontally in outgoing bubbles to account for the text line's internal space. Use the compact inset for archive rows and a control gap above and below active task text. Active task titles still start at the same position as the computer name, and both lists' highlights span the available row. Use 16 px glyphs for Send and Stop in the existing controls with a local hover fill against the composer background.

## D-235 — Put task context below the composer (T-335)

The New Task composer starts with a one-line draft between Add and Send. Put project and computer selectors below the field on the left, and the model selector on the right. Use the reply model’s secondary text style for all three selector values. Search configured models for the chosen computer in a popover with a common horizontal inset for its search field and option rows. Mark selected options with a check and reserve the row fill for pointer hover and keyboard focus. Add inserts a path as a line of task text. Offer the system file and folder picker only when the selected worker is local. Preserve task start routing and configured model availability in D-232. Use the composer radius for controls inside the field. Outgoing messages show a text copy action beside their time on hover or keyboard focus.

## D-236 — Use compact controls and clarify composer actions (T-336)

Match ordinary actions, one-line inputs and picker triggers to the compact Projects control height and a neutral gray fill. Preserve quiet controls and keep the destructive action distinct. Both composers use the same field padding, focus border and upward Send arrow. The active task retains its separate Stop control. The composer keeps its larger hit areas with corners inset from the field radius. Use its Add menu in both the draft and the reply, with separate file, folder and manual path actions. Insert paths as text. File and folder pickers use the local system dialog.

Show the active model and a neutral ring that opens the token popover below the reply field. Use 4 px vertical insets for computer headings and active tasks and retain 8 px in the Archive. Distinguish the current turn counter, recorded task usage and model context occupancy. Show a missing value when the window has no context occupancy data. Use the same neutral icon for the local computer and its peers, retaining their connection status. Show the local access setting on a draft and the stored access mode for a local run. For a remote worker, explain where its access is configured. These indicators sit at the left above either composer. Show the outgoing message timestamp and copy action together under the message. Omit the worker message's hover timestamp. Apply display-only syntax colors to recognized shell commands. While a new efficiency filter loads, show its loading state with the existing toolbar in place.

## D-237 — Simplify model rows and align the network name (T-336)

Separate model choices with their row padding and keep the model search and list scrolling independent. Place the network-name control at the end of its label row using the 12 em width shared with language and theme. Cap it at half the available row so it stays beside the label on smaller windows.

## D-238 — Align settings openings and inset statistics highlights (T-336)

Place the section headings above their settings cards with a common gap. Place the first control opposite its label on the same baseline across sections. Reserve the same scrollbar space on every settings page so the control's right edge stays fixed. Keep the project name's explanation below the inline field and leave the path control full width. Statistics task links and efficiency model buttons share the computer row's neutral hover fill and 4 by 12 px insets. Keep the task text aligned to its column heading. Use the compact dialog header for Feedback and New Project as well as Settings, Statistics, agent settings and model choices.

## D-239 — Give report rows one action and show measured context use (T-336)

Use the short Settings section names above their cards. Highlight the full row when hovering a Statistics task or an Efficiency model and activate the row's existing action from any column. Keep keyboard actions on native buttons. Use symmetric row insets and keep the date and time together. Use a target for Efficiency and retain the chart for Statistics.

Draw the reply context ring from the used and capacity counts in a context snapshot. Put the percentage on the first line and the used and capacity figures on the second. Keep the ring neutral when a snapshot is unavailable and label any reported cumulative usage by its scope. The loopback preview can use a fictional snapshot.

## D-240 — Refine conversation and report spacing (T-336)

Left-align the context popover, put the percentage beside its label, and separate used tokens and capacity with a slash. Keep the task title as the sole conversation heading and center the date at the start of its scrollable thread. While a computer is collapsed, append a muted parenthesized count of tasks under the current project filter.

## D-241 — Align pane headers and normalize surface insets (T-336)

Align the conversation header divider with Projects and Archive. Keep the title to one line and expose its full text on hover. Use the content gap between the heading, body text and actions in confirmations. Use equal surface insets on all sides, with 12 px for report cards, efficiency details and outgoing message bubbles, 8 px for menus, and 16 px for settings cards and confirmation dialogs.

## D-242 — Span the task toolbar above Archive (T-336)

Use a single toolbar above the conversation and Archive, with its divider aligned to Projects. Place the toggle at the right end of the toolbar and give the Archive its own header below it. Frameless native windows keep the toggle beside the window controls. Match footer text to the visible icon inset. This updates the pane layout in D-241.

## D-243 — Align expanded efficiency details with their model row (T-336)

Use the section inset on the leading side of the expanded panel and align its trailing edge with the parent row. Keep the shared content inset inside the panel and align the first metric with the model label. Use a speedometer for the Efficiency action, superseding its target icon in D-239.

## D-244 — Use a visible Clear Archive button (T-336)

Use the compact filled action and align the button itself with the archive rows. Keep the confirmation and filtered scope.

## D-245 — Guide first-run task setup in the task pane (T-336)

Use the shared card and setting rows for the first-run checklist. Give each button an action label and link it directly to its setup location. Creating a project and choosing an available agent and model enables direct tasks. The network and coordinator can be configured separately. When no conversation is selected and the current project has a dispatch route with an enabled model, open the standard New Task composer. This refines the empty-pane behavior in D-186.

## D-246 — Order the settings sections by setup flow (T-336)

Open Settings at General, followed by Project, Agents and Server. Project and agent setup enable local tasks. Server settings are available after those sections for optional networking. This supersedes the section order in D-233.

## D-247 — Keep the original repository and installation identity through the Kotel bridge (T-337)

Use Kotel in the window, documentation and distribution labels. Keep the existing Ed25519 key, platform bundle and program paths, database directories, broker protocol, active-run registry and MCP keys. This allows mixed-version operation and preserves custom integration commands. Use the original GitHub repository ID for update discovery. A repository rename follows an explicit inventory of every installation running the bridge and the owner's command. The download names for both brands are byte-identical for each binary. Apply release corrections as a higher signed build.

The owner approved the rounded golden tile with a black pot, tilted lid raised on the right and solid right-facing pupils. The window, platform packages and repository use this artwork.

## D-248: Complete the Kotel naming transition after the bridge

Build 116 preserves the existing integrations so installed clients can update. The owner wants the old names retired from the active product, including existing MCP coordinators. Migrate app-managed entries on reconnect, preserve permissions and conversation identity, and resolve custom entries or name collisions with their owner. Verify one tool namespace and successful calls for each actual coordinator before removing its old aliases. Apply the same acceptance to the CLI, installers, services, paths and current downloads. Retire an alias when every dependent installation and offline profile has migrated. Preserve Git history, previously signed releases and the user's existing messages.

The directory move is a separate step in the signed transition. Fresh profiles use the new Kotel directory. Existing profiles keep one physical data directory and one supervisor lock shared by both paths. Move the complete directory on the same volume, including SQLite and its sidecar files, device keys, the pending event queue and the untouched run registry. Quiesce the old desktop app, services and MCP sessions before the move, hold the migration lock across the handoff and defer while a run is active or blocked. A restart must distinguish a completed move from two conflicting directories. Keep the old path as a temporary alias and check the previous signed build, the new build and rollback against the same data. Verify device identity, project access, chat history and pending events on a pilot before enabling the move across the fleet. Change the GitHub address and retire aliases only after the installed clients can resolve the signed update and their coordinator connections have been verified, including computers that were offline during the rollout.

The worker profile uses `kotel_task` for each new launch, including launches resuming an existing chat. Cursor migrates only the prior Kotel-managed worker entry. Saved events continue to recognize the previous name. Coordinator profile names and operational paths follow their existing migration plan.

## D-249 — Worker reply actions and default archive width

The owner wants a worker reply to offer the same timestamp and full-message copy action as an outgoing message. Place the controls below the reply on the worker's side. Archive and Projects start at equal widths and retain their own saved widths. The revised Mac header remains a proposal.

## D-250 — Put Projects below the Mac caption

On a wide Mac window, place Projects one control gap below the task title bar. Keep the divider under the title and place an independent toggle for the computer and task sidebar at its top right. Closing the sidebar gives the width to the open task and preserves the archive state. Keep the existing stacked layout on narrow windows.

## D-251 — Align the project and archive controls

Extend the Mac caption divider over the Projects sidebar. Use the common 16 px section inset for both Mac sidebar header rows. Keep the archive header on its pane background without a divider below it. Keep the conversation date centered above the scrolling history. Place the archive clear icon beside the agent filter and identify the scope and history retention in the existing confirmation dialog.

## D-252 — Give New Task its own row above Projects

Place the icon and New Task text at the leading edge of the sidebar. Use the shared quiet button feedback and keep the archive toggle icon-only. Both sidebar filters use the Settings width of 12 em capped at half the available row. In narrow panels the filter takes a full row.

## D-253 — Keep live task lists and archive headings stable

Animate visible membership changes using a short fade and vertical movement. Keep a stable list still on status polls. Respect reduced motion. Count all configured projects independently of the current filter. Place Clear directly before the agent filter and keep the existing scope confirmation. The selected Mac header has a divider under the task only. This updates D-251.

The task model menu and Settings use the same family, numeric generation and effort ordering within each provider. Keep the suggested selection in its normal position. Preserve unknown model IDs and the stored configuration.

## D-254 — Scroll the conversation date with the messages

Keep only the title in the fixed task header. Place the centered date first in the scrolling conversation with the same top inset for each task. This supersedes the date placement in D-251.

## D-255 — Use Graphite for dark appearance

Use the shared Graphite colors for primary text (#c2c2c0), secondary text (#9b9b99), running (#8eadd2) and waiting (#ceb271). Apply the same palette when system appearance selects dark mode.

## D-256 — Compact sidebar grouping and presence

Keep computer grouping as the default. In project folders prefix each task with its executing computer. In the nested view the enclosing computer and project supply both labels. Use the same filter glyph on both sides and a separate grouping control. See [UI_STYLE.md](UI_STYLE.md) for spacing and computer presence.

## D-257 — Ship the combined post-117 release and retain the local updater

The next public release includes the approved window, worker features and managed MCP migration. The owner kept the local computer's version and update button in the bottom-left footer beside the existing controls. Network settings also offer local updates, and provide the versions, update and cancel actions for paired computers. The repository rename still requires the separate instruction recorded in D-247.

## D-258 — Publish the completed work in a preliminary update

The owner revised the release scope in D-257 on November 27. Show the Settings window before submitting the update, include the approved interface and completed functionality, and carry the unfinished provider migration and task steering into subsequent work. The existing signing, native update and public channel checks apply.

## D-259 — Keep the My network label inside its card

Use the same typography as Connection mode. Place this computer and its peers in one list with the same vertical spacing between all rows. Keep the connection controls in their existing layout.

## D-261 — Keep computer update notices outside the conversation

Place update notices above the conversation in a fixed area outside its scrollable history. General defaults to manual dismissal and offers automatic dismissal after eight seconds. Hover or focus keeps the notice visible. The three-notice limit applies to both modes. Keep confirmations modal.

## D-262 — Manage computers from the sidebar

Keep the original connection layout in Network settings and remove the duplicate roster. The context menu and local sidebar footer align the shared update control and installed version together at the trailing edge. Keep the same arrow, spinner and cancel icon. Project folders use the enclosing computer, or this computer in the project-only view. Open project settings with the selected project.


## D-263 — Brighten dark appearance and apply font preferences throughout the interface

Use #1e1e1e for the sidebar, #dededc for primary text and #a5a5a3 for secondary text in dark appearance. Keep the existing task fills during the visual comparison. Font selection applies to all ordinary interface text. System high contrast keeps the same font and size with brighter text in dark appearance and darker text in light appearance.

## D-264 — Keep task lifecycle with the originating computer

The computer that created a task writes its display title to the task record. The server already distributes titles in the shared task list. Reuse that distribution when the title changes. A rename initiated elsewhere requires an authenticated request to the originating computer, a durable result and a capability check for older installations. Archive is a reversible lifecycle state for finished tasks. Keep permanent deletion in Archive with explicit confirmation and define how it reaches disconnected copies. See T-371.

T-371 uses the broker-authenticated ID of a currently paired computer and the source's latest published task list to authorize remote metadata requests. The shared row advertises the title and archive revisions. Archive requests also name the recorded completion time. The source records the outcome and its reply in the same transaction as the task change. In project storage, the project receipt is committed before the machine acknowledges delivery. Both sides use the same request ID during redelivery. Pending delivery is distinct from a confirmed change. If an older client or broker omits the capability, the task summary remains available.

The requesting client records an unread notice with the outgoing edit and its outbox entry in one transaction. The window reads these notices from the local client across fresh loopback origins, including after a lost HTTP reply. Only the recorded result from the originating computer confirms the change. The window keeps reading after a connection failure and sends an edit only on an explicit user action. Dismissal applies to the displayed state so a later reply can replace an unknown outcome. The tracked submit command requires an updated background client. The original submit and status commands are available to older windows.


## D-265 — Open concurrent task views inside the main window

Use tabs for switching and closing task views. Clicking a task in the sidebar, Statistics, or Archive switches the active pane or focuses its existing visible pane. Read-only summaries from another computer still use the main view. The surrounding panes stay in place and the displaced conversation keeps its in-memory draft and scroll position. Drag an open tab or sidebar task over a conversation or its header to divide that pane. The header and the middle of the conversation choose a column by the pointer's horizontal position. The top and bottom bands around the horizontal center choose rows. Highlight the destination before the drop. Splits can be nested. The task menu can open a separate task window (D-347). Each pane uses the regular conversation. A conversation opened in the main view, including the default selection, has the same closeable tab as a split pane. Remember the split arrangement with the open tabs. Closing the last tab clears the conversation selection and returns to the new-task screen. A background refresh preserves that screen. See T-372.

## D-266 — Stop a turn and keep the conversation available

The owner or coordinator can send another message in the same saved worker conversation after a completed, failed, stopped or interrupted turn. Resuming a blocked or interrupted turn requires proof that its previous worker can no longer run. A local close on an unreachable computer needs a terminal acknowledgement before that conversation can resume. Nothing retries automatically. A new turn clears the previous stop request and can be stopped independently. See T-373.

## D-267 — Project reference tabs

A project file link opens a named tab in a dedicated reader column to the right of the visible chats. The reader takes one third of the space shared with the chats. The header action docks the current file beside the active task tab. Dropping a file on a task tab joins its strip, and dropping over a pane body opens a split on the highlighted side. Moving a file leaves other file tabs in place. The conversation stays available from its original tab, which loses selection while a docked file is active. The tab menu holds the available file operations and the Markdown source toggle. Switching chats leaves that column open. Explicit separate windows display a read-only text preview. Local tasks use the recorded workspace only while it matches the registered local folder. Remote references use the same project's registered local folder when the file exists there. Absolute remote paths must belong to the recorded executor workspace. Relative references inside a document use that document's folder. Local copies are labelled, and files that exist only on the executor are not transferred.

## D-268 — Keep permission details beside the model in an existing conversation

The new task composer keeps its access choice. An existing conversation shows its access mode or executor computer beside the model below the reply field. Its scrollbar runs to the bottom of the pane beside the fixed footer. When the reply composer is visible, the history reserves the footer height plus 32 px so the last action row can scroll clear of the field. Stop ends a turn and adds an unboxed system event. The original conversation can accept a follow-up when its recorded continuation capability allows it. See T-375.

## D-269 — Recognize a coordinator registration through the installed bundle link

A registration pointing to the migrated macOS bundle remains connected when the installer’s relative link leads to the current executable and the coordinator arguments match. This preserves the server name and configuration. A different target remains a conflict. See T-376.


## D-270 — Group tasks in either order and choose a folder from a draft

Offer project-then-computer alongside the previous grouping modes. Remember a computer's disclosure state separately inside each project. A task draft can open a folder through the system picker and create its project using the existing form. The task remains scoped to a registered project and a computer that can execute it.

## D-271 — Keep version and update actions in computer menus

The version footer and update actions in context menus belong to the selected computer. Project folder menus contain only project actions in every sidebar grouping. This updates the project menu behavior in T-365 and T-374.

## D-272 — Keep the composer editable while stopping a turn

The task owner can draft the next message while a stop is pending and after the turn ends. The send control respects the stop state and the saved continuation capability. Closing a stuck task remains an explicit recovery action with the existing process checks. See T-381.

## D-273 — Optional first-run setup

Offer optional first-run setup to new installations. Each step has a close control and a “Set up later” action, which persist dismissal for the installation. Settings → General can reopen setup. After reviewing the layout and the agent step, the owner requested both entry points be enabled.

Use the shared appearance controls, agent checks, model lists, project picker, network and coordinator settings, and notification preferences. The agent step selects one configured local agent and shows the models enabled for it. Choosing a model saves the default for new drafts. The agent step can open a draft immediately, and the workspace step can open a personal chat without a project folder. Both actions leave sending the first message to the owner.

Only the new first-run marker triggers automatic setup. Existing databases, migrated profiles, and profiles with the earlier pending marker from builds where the wizard was paused keep their existing preferences. See T-384.

## D-274 — Keep personal chats open after a reply

Keep an owner-initiated conversation in Projects until its owner archives it. Archive and restore preserve the conversation and its continuation capability. Coordinators can archive their own finished tasks through the project-scoped MCP action. Existing coordinator task history keeps its automatic placement.

Show turn activity while waiting for public text and use partial text when the provider supplies it. Keep process ownership and verification independent of the displayed reply. Show a process warning only if the recorded final event is at least one minute old and the run is still active. See T-385 and T-386.

## D-275 — Task shortcuts and composer inputs

A computer heading opens a draft for that computer. A project heading opens a draft for that project. Show the shortcut only on the outermost groups in the current sidebar grouping when that group has a launchable model. Reveal it on row hover or keyboard focus and use the row highlight. Use the standard row inset. Keep it visible on devices without hover. Keep the existing project, model and availability rules. The context indicator labels the reported window percentage consistently across live and saved turns.

Agent settings group providers by detected installation on the local computer. Installation remains explicit and remote settings remain read-only. Installed rows show the provider, its enable switch and its settings action. In the agent dialog, use the standard divider after Models and status marks for CLI installation and sign-in in place of step numbers. Use 16 px provider artwork in window controls and retain the compact metadata marks.

The composer can add selected paths and UTF-8 browser drops as removable draft inputs. The selected or dropped local path is a reference for the executor on that computer. A path on another computer must be supplied explicitly. The slash picker runs supported window actions. Provider-native commands and opaque attachment transfer are tracked by T-388 and T-389.

## D-276 — Agent limits in the sidebar

Show measured usage windows in a popover beside App settings. Group snapshots by the reporting computer and display a subscription only when the provider reports it. Opening the popover reads the window's existing snapshots. Mark disconnected computers and passed reset times so an old measurement cannot read as a confirmed refill. See T-390.

Keep the title and computer filter in the fixed header, leave a section inset below the scrolling list, and dismiss the popover on an outside click, including in a split conversation.

## D-277 — Update checks and window notices

Expose a manual check in General settings, the window menu and a computer’s context menu. A selected computer’s menu displays its version without repeating its name. Review the list of eligible connected computers before requesting a network update. Each target verifies that its own signed artifact is compatible. Keep update feedback in the window’s notification area across navigation. See T-391.

Show the full installed build in each row of the network review. Keep the available release in the status logic, and refresh the installed build when the computer confirms installation.

Keep the popup dismissal preference under Notifications on every desktop client. Show the system banner options only where the native notification bridge is available. Keep the existing popup mode and storage key.

## D-278 — Sleep modes

Expose system sleep, awake while a local agent runs, and always awake next to Settings. Persist the selected mode locally and release the operating system assertion when its condition ends. See T-392.

## D-279 — Composer capabilities

Offer a provider-native action only when the chosen provider and route can execute it. Keep the local Codex usage action backed by the provider’s account limits request. Send binary attachments with a new task only after explicit selection, require a compatible remote executor, and expose an isolated copy through the receipt-scoped worker tool. Notes, answers and continuations commit the selected files with the message. Each message has its own operation identity. The receiving run sees its files through the existing receipt-scoped tool. Older clients reject the attachment command, and older peers are refused before enqueue. See T-388 and T-389.

The new-task composer offers Codex `/reasoning` on the local worker app-server route. A read-only `model/list` query in the project directory confirms the selected model and its efforts. The existing picker offers configured alternatives for that same model, and the ordinary worker launch applies the chosen effort. `/usage` is account-scoped and requires a successful `account/rateLimits/read`. Capability results expire when the slash interaction or its route changes. Remote peers and older background clients supply no capability confirmation for this feature. The probe sends metadata reads without creating a session, starting a model turn, or dispatching a shell command. [Codex commands](https://learn.chatgpt.com/docs/developer-commands?surface=cli), [Codex app-server](https://developers.openai.com/codex/app-server).

Claude Agent SDK exposes headless commands through the live session's `system/init.slash_commands`. Kotel's bound Claude routes explicitly disable slash commands, and the one-shot worker launch has no Kotel dispatch for a command discovered after submission. Cursor's print-mode interface has no documented command discovery and dispatch pair. Its ACP integration uses a separate session transport that Kotel does not launch. [Claude Agent SDK](https://code.claude.com/docs/en/agent-sdk/skills), [Claude CLI reference](https://code.claude.com/docs/en/cli-reference), [Cursor headless CLI](https://cursor.com/docs/cli/headless), [Cursor ACP](https://cursor.com/docs/cli/acp).

## D-280 — Downloadable local dictation

Keep model selection in Voice settings and download weights on explicit request. Enable the composer microphone only when a selected local model is ready and dictation is enabled. The native client captures audio and transcribes it on the user's computer. The first implementation uses a bundled, pinned recognizer with separately verified model weights. Review recording interaction against the owner's forthcoming examples before native acceptance. See T-380.

The microphone check records up to ten seconds, allows an early stop, and offers local replay. If a speech model is selected, show its transcript in the check panel. Revoke the playback URL when leaving Voice or starting a new recording. Show model download progress in the model row with received size, total size, and percentage.

Use standard card headings in Voice. Show the selected model as in use while dictation is enabled. Offer the existing trash icon for downloaded models and clear the selection when its file is removed. Keep weights open by an active recording or transcription until that operation finishes.

Show the recording and recognition states inside the composer without resizing it. Draw the recording history from microphone levels. Keep cancellation separate from stopping so the user can discard a recording or insert its transcript.


## D-281 — Model and access for a saved conversation

The chat composer can select the model and access for the next launch of an existing session. The provider, project and executor stay attached to the session. The owner can make selections during a working run and use Stop before sending the next turn. Selected settings are committed together with the continuation. The executor still applies its access policy at launch, including the separate network-access limit.

## D-282 — Put live activity in the conversation

T-385 places the current phase in the scrollable conversation. The active command uses the existing action group and timer. Reasoning and public text use their observed stream events. The start or continuation can show that an answer is pending until the worker sends a more specific signal. Keep only reasoning lifecycle markers in the task feed (superseded in part by D-300). When the provider has ended an activity and has provided no new phase, leave the last completed action or message visible without a second progress label.

## D-283 — Use the workspace for report previews

Open pictures in the main window and update wheel zoom once per frame around the pointer. Open local Markdown files in the task toolbar with the file name and a single action menu. Retain the chat layout and draft behind the file view. A script opens as read-only text in a separate window. Keep the registered executor workspace check for file reads. Indent agents in usage limits and use divider lines between computers.

## D-284 — Keep the conversation date below its tab

Each conversation starts below its own tab. Its centered date is the first item in the thread and scrolls with the messages. Open active conversations with the date in view and equal gaps around it. Panes without a dated conversation omit the date. The sidebar limits ring uses one neutral color. An accent arc represents measured context usage in the reply footer.

## D-285 — Follow the sidebar project filter in the archive

Show one list ordered by completion time, newest first. With All projects selected, include the project name on each row and merge the visible history from all projects. Selecting a project limits the list to its tasks. Page requests and archive actions continue to use each task's project.

## D-286 — Enable coordination through the owner's chat message

T-396 records a project-local grant when an owner message in a chat running on this computer explicitly begins with the coordinator directive. The grant follows the same saved conversation across turns. Only the current run may use the project task tools, after Kotel verifies the run receipt and conversation identity. An assigned task cannot grant itself coordinator tools. The standalone worker guard and the executor's access policy stay in force.

The existing claim still selects one active coordinator per project on each computer. Assignments use the ordinary network route, so questions and reports go to the computer that assigned them. A direct chat reads them through the project's replayable event stream. A stopped turn can read them again when the owner resumes it.

The owner can start that chat on a compatible peer. Only the explicit owner start operation records the grant on the peer and in the originating chat row. An ordinary network assignment cannot acquire the grant from its text. Unsupported peers are rejected before the task is sent. The sidebar marks the saved chat grant. A running coordinator uses the existing wait tool for outstanding assignments and reports their results to the owner.

## D-287 — Keep live progress in the conversation

Use the shared chat status style for delivery, wait and outcome messages. Keep the worker row visible while waiting for its first output, including after a reasoning phase ends. Once output starts, show live labels only for an observed phase or an outstanding wait. Render partial replies from provider events and replace the preview with the completed text when available. Use a shorter mailbox interval while a remote run can produce output, preserving the ordinary cadence for presence, acceptance checks and shared lists.

## D-288 — Confirm local file availability in conversation cards

Check report and change-card paths inside the registered local copy of the task project. Show a muted caption and plain text for confirmed missing files. Leave existing links available when local project state or path availability cannot be established. Use the same path scope as the file viewer.

Keep the missing-file caption on the right of the path on the same row. Clip the start of long paths and show the full path on hover. Keep line counts in their own column when available.

## D-289 — Separate the history of future tasks by profile

Agent settings can prepare and select a profile under the computer's Kotel data directory. Tasks retain their saved profile for all subsequent runs. The action leaves existing histories and credentials in place. Cursor needs separate overrides for configuration and history, and still uses shared sign-in. A marker limits the extra history override to managed profiles so earlier custom profiles keep their original history location.

## D-290 — Display a one-minute minimum for task durations

Use the same elapsed-time formatter for every agent and task state. At minute precision, show a minimum of one minute. Keep the existing rounding for longer durations and the second-by-second timer for active commands.

## D-291 — Keep speech output separate from dictation

Use the system voice by default. The local Mac preview can install offline voices and read individual messages or opted-in replies. Default notifications cover new owner questions while the window is in the background. A coordination mark belongs to the session that has the stored project grant.

Voice download progress updates preserve the action button and its focus. The coordinator mark follows D-327.

On macOS post system notifications and let the owner test a banner in Settings. Surface authorization or delivery failures and check for events from the native window while it is in the background.

### Independent notification senders (T-401)

Owner questions and task completions each have three choices: off, all agents, or coordinators only. A coordinator reply previously used the task-completion event, so the completion setting covers it. Preserve the effective sender scope of each event when reading saved switches. In particular, a coordinator-only reply preference becomes coordinator-only completions.

### Windows and Linux follow-up (T-402)

2026-11-29, Codex, T-402. Keep the macOS voice catalog and chat controls. On Windows and Linux the first use opens Speech settings to install a voice. Fetch the pinned runtime once, verify each archive, and synthesize in a cancellable local child. Send UTF-8 text through stdin. Play the waveform through one Web Audio context in the main window, and pause by suspending that clock so every pane reports the same sample position. The voice choice persists on this computer.

## D-292 — Keep reply submission independent of the live phase

Keep pending send feedback within the reply composer. Continue following the transcript when the reader is already at the end. An active turn keeps one activity indicator while its phase label changes. A newly delivered owner message appears with a brief opacity transition when motion is enabled.

Keep a newly created task selected until it appears in the sidebar snapshot. Use “Waiting for a reply” before the first worker activity. For an owner chat, ask the agent to emit a public reply before recording the same text in its report. Only actual fragments are streamed.

## D-293 — Continue archived chats from the regular composer

Opening an archived chat leaves it in the archive. Accepting a follow-up from the composer returns the conversation to the current list and resumes its recorded session. Store the archive change with the follow-up, including one queued for another computer. A rejected submission leaves the archive unchanged. Manual restoration remains available in the archive menu.

## D-294 — Use compact button tooltips and computer limit cards

Use one compact tooltip style for button hints. Show the first on mouse hover after 250 ms, follow nearby buttons immediately for 500 ms, and show keyboard focus hints immediately. Position the hint above the button when there is room.

Give each reporting computer a limits card. Align the computer heading and provider groups to the same inset and use the same padding on both sides of each separator. Reserve a track for every reported usage window or unknown provider. Unknown and expired usage has an empty gray track. Keep the archive toolbar toggle and archive filter on one right-hand column.

## D-295 — Match the approved limits and tooltip surfaces

Refines the spacing in D-294. Place inset rules between providers. Balance the visible gap from the progress track to the rule against the gap from the rule to the next provider mark. Use sidebar metadata typography for usage labels and the chosen palette for the limits surfaces, borders, and bars. The compact tooltip uses the approved borderless surface and follows the wording conventions in D-201.

## D-296 — Keep delivery status outside outgoing messages

Task acceptance and follow-up delivery have a persistent shared-style caption beneath the corresponding message. The timestamp and actions remain available on hover or focus. A reply to a worker question needs no separate confirmation about continuing the session. Keep pending and failed send feedback with the composer.

## D-297 — Preview interactive project HTML in the chat and file viewer

An explicit HTML attachment or completed HTML code fence can open an interactive preview in the chat. A project HTML file can also be opened in a file tab with its source available. A separate window is available from the preview. The document runs in an isolated frame with local interaction, embedded media and no network resources. The existing scoped project file reader may embed bounded local CSS image and font assets before display.

## D-298 — Expand a single workspace pane

Use one diagonal-arrow control to expand a conversation or file pane across the workspace and restore the split layout. Expansion is temporary, keeps the pane mounted, and preserves the split tree, open tabs and archive visibility. File links open in the right column. Dragging a file tab changes its placement independently of expansion.

## D-299 — Fold completed work above the final response

Keep worker progress visible during a turn. When its verified report is published, fold the preceding worker steps into a disclosure above it. Use the recorded interval for the label when both timestamps are known. Keep the report, its attachments, and delivery and failure information visible outside the disclosure. An outgoing message stays at its position in the transcript. A live thinking or working label uses a text shimmer. A running command group carries its own activity label and timer. New long command lines appear with a short reveal, and each line keeps its position during refreshes. Follow the operating system motion preference. A group containing only completed reads and searches reports separate counts. Count the visible actions so each count corresponds to rows in the disclosure. Mixed groups keep their generic count and active command groups retain their live heading.

A Codex command's completion updates the disclosure at its launch position. Use the command ID in its run to attach the completion details. Preserve the command's open state and keep intervening progress text in transcript order.

## D-300 — Show observed activity and keep a single report in the chat

A running command owns its group's live caption and elapsed time. When it ends, show any still-open reasoning interval. Wait for the first output when no specific phase is known. Between later events the last message or completed action remains visible. A completed reasoning item may supply a public summary for the work history. Private reasoning content stays out of the feed. This refines D-282 and D-299.

A saved report takes over the terminal reply block while the worker exits. The work disclosure becomes available at that point. Its elapsed duration requires a verified finish time. Preserve distinct progress messages in that disclosure, including a streamed commentary message immediately before the report. Report verification and delivery still follow the existing run rules.

## D-301 — Show the selected model on a new task

Show the selected model in the task row and executor chat from launch. As soon as the worker reports a model, both labels use that model. The chat tooltip identifies the selected or reported value. This updates the task display behavior in T-281.

## D-302 — Use one compact chat activity display

On 2026-11-30 the owner chose the compact display as the only chat activity layout and removed the settings choice. Ignore saved display preferences from earlier versions. Keep live progress and context-compaction events in order, show the current action or command timer in the group heading, and keep completed work available in collapsed disclosures above the final reply. Command details remain available from their rows.

## D-303 — Match the painted size of chat activity glyphs

2026-11-29, the owner approved lighter activity glyphs and asked for equal visible width and height. Center the painted bounds in an 18 px chat activity box and keep 8 px before the caption. Give each expanded list one continuous leading rule. Show localized labels for built-in calls and retain the tool identifier in the row tooltip. Use three connected modules for connected tools, the terminal glyph for commands, scripts and unknown tools, and one solid rounded square for Stop. Keep the activity rows tied to the existing feed events.

2026-11-30, the owner chose the shared 16 px action icon size for both the group heading and its expanded rows.

## D-305 — Identify the originating coordinator on cross-chat notes

Owner messages and worker replies start with their content. The task and reply controls already identify the worker and model. Keep the agent and role above notes sent by a recognized coordinator from another chat. Include the originating computer when known, taking it from the task origin for a remotely assigned task and the local computer for an owner-side task.

Show the coordinator's model when it was recorded on the message. Use the same display format as other model labels. Older messages and clients may supply only the agent name.

## D-306 — Open conversations at the latest messages

Position a newly displayed transcript at its end before the first visible frame. Apply the same rule to live, completed and archived tasks. A prefetched pane positions its transcript once its layout becomes available. Keep the reading position when the user scrolls up or switches back to a retained tab. Follow arriving messages when the reader is already at the end.

## D-307 — Share the gap between chat messages with hover actions

On hover-capable desktop windows, use the space between messages for standalone timestamp and action rows. Separate adjacent groups by 48 px on both sides of outgoing bubbles and by 32 px elsewhere. Activity at the edge of a turn shares the group spacing. Inset standalone actions by 8 px where they appear next to an outgoing bubble. Keep delivery captions and recall controls in flow.

## D-308 — Read shared task chat on demand

Serve the text from the computer that published the task. Accept reads from a current paired computer for a task in the origin's latest publication, while the task is still visible there. The project window opens its shared task at the latest messages. Pages are limited to 64 KiB with a cursor tied to the transcript prefix. An unchanged feed returns a small acknowledgement. A changed feed supplies the affected suffix when its cursor still matches.

The relay carries requests and replies in the authenticated mailbox. The viewing computer holds its transcript only in the open window. Older brokers and sources keep the summary view. Inline file or HTML actions, attachments, work details, offline history and task control are outside this phase.

While fetching the first page, show a chat status naming its source. Distinguish a confirmed empty transcript from a timed-out request with a retry action. Show the shared composer only after the first confirmed page, including a confirmed empty one. Keep an already loaded chat usable while refreshing or paging older messages. The legacy summary names the computer without quotation marks and identifies a missing report in the same status line.

## D-309 — Send ordinary text through the shared task origin

A paired computer sends ordinary text to the computer that published the running task. The origin checks the paired sender and current publication. It records the outcome and queues the note in one project transaction. A retry from the same peer with the same task, operation ID and text receives the stored decision. The receiver supplies the author name from the authenticated peer record.

The note follows the existing owner-note queue to the assigned worker. The origin confirms queue acceptance. The executor confirms delivery when the worker requests its brief with the note. If the task stops before handing over a queued note, the executor reports that outcome. An executor that supports notes but predates delivery confirmations treats the text as a coordinator note, so the same late message cannot resume a finished task. The chat keeps queue acceptance until there is evidence of another outcome.

The composer keeps the draft after an unconfirmed response and uses the same operation ID for a retry of the same text. It sends only on user action. The shared-task list advertises write support separately from read support. A relay that understands only the first transcript protocol keeps read access. Replies to specific worker questions, attachments and task controls remain separate.

## D-310 — Recall a queued owner message (T-404)

Show the queue caption on an owner note while recall is available, including when the note waits in a paired computer's queue. Center the close icon on the first line and fill the button background on hover. The click starts recall without a confirmation dialog. The original text and attachments return to the input after successful recall, alongside any text already being composed. Claiming the note for a run and withdrawing it use the same task transaction. The recalled note disappears from the conversation and the queue clears its payload, keeping fingerprints for idempotent submission. The coordinator can already have received the original notice under D-096.

On a paired computer, a queue acknowledgement enables the queue caption and close icon together. An outgoing owner note without an acknowledgement and a delivered note have no delivery caption. A recall request leaves the outgoing note visible and hides its action until the executor confirms removal. If the executor refuses or has yet to confirm, the note stays visible. Unexpected or late responses cannot create a second send from the input.

## D-311 — Complete an ordinary owner chat turn with its final reply

When the owner opened a personal chat and the worker did not record an explicit disposition, a completed public reply can finish the turn. Require the bound conversation, a successful provider turn, observed exit with code zero, and an empty process group. Revoke the receipt in the same transaction. Use the existing reply storage and delivery so the initiating window keeps the answer and can continue the same session. An explicit report or question takes precedence and carries its attachments and routing. Coordinator assignments and owner chats with coordination enabled require the existing explicit disposition. See T-405.

## D-312 — Type newly streamed worker text

Reveal new worker text in grapheme order over at most 180 ms. A new fragment settles the previous one. Keep the full text in the layout and render saved history immediately. Follow reduced motion and forced colors.

## D-313 — Explicit same-turn delivery for queued messages

Keep ordinary notes queued. A user may choose to send an individual queued text note into an active turn when the worker supports it. Record the attempt before writing to the provider. Confirm only the matching user item. Leave an uncertain result visible and do not replay the note. Recall still returns an unclaimed queued note to the composer.

## D-314 — Wake delivery after committing task changes

Notify the local dispatcher, outbox, or window after the corresponding write commits. The broker offers an authenticated readiness request scoped to the receiving device and its last applied sequence. Readiness carries no task content and cannot acknowledge delivery. The client's existing mailbox exchange remains responsible for order, application, and deduplication. Keep periodic recovery for older brokers, failed requests, and independent writers. Limit concurrent idle requests so live writes have connection capacity.

Wake the active turn when its explicit send request is committed. Ordinary notes retain their existing queue semantics. Publish reports only after existing run verification. Record run start, first public text, and completion timing without adding chat content to the journal.

Flush the first streamed text fragment immediately. Batch subsequent fragments at a 60 ms interval to limit repeated store and network operations.

## D-315 — Retire model efficiency reporting (T-410)

Remove the comparison view, its calculations and API, the coordinator's assignment labels and separate review, and the per-attempt collection and network frames. Keep ordinary task results, reported models, durations and aggregate usage. Statistics exports use schema version 2 and contain task totals.

Continue to accept optional retired fields from an open coordinator chat's cached start schema. Report that the old review tool has been retired when an existing chat calls it. Ignore retired network frames through the inbox's normal acknowledgement path. Allow already queued frames to drain through ordinary delivery. Preserve existing historical records during project snapshots and migration. Fresh stores do not create the retired tables. Saved task and provider session identities use the existing continuation path.

## D-316 — Retain previously opened shared chats until access is withdrawn (T-156)

The recent publication window (seven days or fifty newer tasks) controls discovery. A reader that already opened a chat may keep reading its saved copy offline and request older pages or changes from its origin on reconnect. The origin records the existing reader's grant and checks membership and task visibility on each read. The reader pins a local tail for each retained conversation. Older pages share a bounded cache. The reader revalidates after reconnect and removes saved pages and the catalog entry after a confirmed hide, removal or revocation. A different membership starts without access to previous snapshots. Retention confers read access only. A first open requires a reachable, publishing source.

T-413 starts at the latest shared message from the source and follows the end until the reader moves up. Use a saved page when a fresh read is temporarily unavailable. An upward gesture at the top requests one earlier page, including when the visible page fits. Keep the visible reply in place after prepending. A partial page may recover its cursor from its start offset and preceding part key. A stale or missing boundary offers an explicit tail refresh. An offline page read offers an explicit retry for that boundary. A confirmed beginning has offset zero. Opening or refreshing the tail never starts an earlier-page read.

## D-317 — Allow an unread batch in a broker watch response (T-406)

A member may request the ordered first inbox batch in its authenticated watch. The server reads without deleting and rechecks membership before responding. The single client network loop ignores sequences already committed while the watch was pending. It applies new messages through the ordinary durable consumer. After applying a batch, the client's waiting goroutine fetches and acknowledges using its durable cursor while the network loop remains available to send outgoing work. Plain watches retain the D-314 response, and a client falls back to the ordinary exchange when an older broker supplies readiness alone.

## D-318 — Send consecutive ready operations to the same recipient together (T-406)

When the oldest queued operation is ready, the sender may include up to seven following operations for that recipient. It sends a lone operation immediately. Each broker insert checks membership and quotas, commits separately, and wakes the recipient. A response acknowledges the exact stored prefix. The sender removes only that prefix from its local queue. On a lost response the sender uses the original operation identities and the recipient applies each effect once. A legacy broker accepts the single-operation protocol. The executor continues to verify the final report through its ordinary run checks.

A compatible broker stamps inbox responses with its current time. A recipient calculates the age of a read request from that stamp and its broker-assigned enqueue time, then tracks elapsed time locally. A legacy response retains the previous wall-clock calculation.

## D-319 — Mark the executor's open owner question (T-411)

Withdrawn from draft PR 309 at the owner’s request. The original proposal was to use the existing waiting color and the caption “Waiting for a reply” on the open owner question. Show a neutral question label in history after the answer. Keep the audience explanation in coordinator-assigned chats.

## D-320 — Keep the microphone icon throughout dictation (T-412)

Use the existing blue accent while the composer microphone is pressed. Increase the blue fill slightly on pointer hover and restore it on pointer exit. Restore the ordinary icon styling when the recording stops and show recognition progress in the field. Reserve the microphone slot in visible native composers when dictation is unavailable or the selected chat is loading. Use the disabled button styling in those states.

Use 20 px artwork for the composer microphone and upward send arrow, with a rounded stroke around 1.5 px at display size. Use a centered filled square around 9 px for task stop. Keep the existing control dimensions.

## D-321 — Load earlier messages during upward scrolling (T-413)

Show no history loading control on opening a chat. With earlier pages available, start a read when an upward gesture approaches the top, including when the page fits. At the top show the muted activity mark over the transcript while the request is pending. Present the returned page immediately and preserve the reader's current position across the prepend. Use the same rotating mark by itself when opening a chat, with an accessible loading label. Keep the explicit retry on an older shared page failure or after a fresh shared tail still lacks a boundary.

## D-322 — Describe why a chat could not continue (T-415)

Withdrawn from draft PR 309 at the owner’s request. The original proposal was to show the active-writer conflict as an occupied session. If identity verification fails without a more specific reason, say that Kotel could not verify the session. Show localized outcome and reason text in the chat and leave the original provider diagnostics in the recorded run.

## D-323 — Use the Statistics tooltip surface throughout the window (T-416)

Route app-authored hover hints through the existing compact Statistics tooltip. Keep its theme tokens, delay, and keyboard behavior. Native operating-system surfaces retain their own tooltip handling.

Give each sidebar and archive task card one tooltip on its full surface. Show the full saved task title without the project or computer prefix or the metadata line.

## D-324 — Keep one visible copy of a confirmed owner question (T-418)

A run can record the same sentence as public worker text and as a question addressed to the owner. The transcript keeps the question when an earlier public text block in the same run has the exact same text. Keep the stored entries and the question's answer path. Require a known run number and a verified owner question before merging.

Show “Waiting for a reply” in the existing waiting color on the open owner question. Keep the audience explanation in coordinator-assigned chats. Answered questions use the neutral history caption.

## D-325 — Set separate agent defaults on first install (T-414)

A new Kotel queue gets a persistent installation default for separate Codex and Claude profiles and Cursor history under the Kotel data root. Cursor keeps shared sign-in. The default is independent of the optional setup wizard. An existing queue keeps its installation defaults. Automatic discovery can update the executable without changing a registered agent’s profile or settings. A task retains the environment and session recorded for its own conversation.

## D-326 — Reveal queued message actions on hover (T-344)

For an owner message eligible for Send now, keep the compact text action visible. Hover or keyboard focus reveals Copy and the existing recall cross on the same row. Devices without hover show all three actions. Right-align every owner note status with its bubble. A visible status offers Copy on hover or keyboard focus without a timestamp. A queued note that can still be recalled keeps its recall cross to the left of the caption. Use a short caption when recall remains unconfirmed. After delivery, use the ordinary timestamp and Copy row. Keep read aloud available wherever the ordinary row already supports it.

## D-327 — Show when a coordinator session is working (T-401)

Place the 12 px role mark at the trailing edge of the sidebar title line. Long titles truncate before the mark. Use the standard green on the mark during a confirmed running turn. Waiting, unconfirmed, disconnected and completed turns keep a gray mark. The title keeps its normal color and remains static in every state.

## D-328 — Fit dropdown options on one line

Use each value menu's existing minimum width and expand to fit its longest option when open. Keep the menu inside the available window and the labels on one line. Show a tooltip with the full label if it exceeds the available window width.

## D-329 — Show sent attachments in the task window (T-389)

Show saved attachments above their outgoing text with the same tile geometry as the composer. Image tiles open the existing image viewer. Files show their name, type and bounded text preview when available. Keep image bytes behind the authenticated picture route and attachment metadata in the task's own window transcript.

The local desktop preview can read attachment metadata and pictures from the active, read-only project route while an older installed client is still running.

## D-330 — Restore queued notes immediately (T-344)

Move a recalled note to the open composer provisionally. Preserve the owner's draft and allow editing. Sending becomes available after the cancellation is confirmed. On a refusal or an unknown result, show the original note and roll back the provisional copy without overwriting draft edits.

## D-331 — Keep archive loading in the transcript (T-413)

Request one newest page on open and defer earlier pages until the reader scrolls up, even when the newest page fits. Apply D-321 for the top loading mark and anchored prepend. A finished shared chat sits idle after a successful read and still revalidates on reconnect or when work resumes.

Select a clicked task or archive conversation immediately. Keep one centered Kotel activity mark fixed to the selected pane through embedded startup, the first transcript read and initial scroll positioning. Once there are messages, show the mark at the top when the reader requests an earlier page. Live message updates retain the reading position. Reserve the scrollbar gutter before displaying the first messages so that the text and composer maintain their alignment. A shared archive selection takes over the conversation area and clears when a local task takes over. A failed first transcript can be retried in place.

## D-332 — Use shared control sizes and Settings card labels (T-412)

Use the existing send and microphone shapes in an 18 px box shared with Attach. Keep their buttons and the stop square at their established sizes. Value dropdowns account for visible scrollbars in the open menu. Settings screens have one prominent title. Use standard setting type for card labels, keep the recognition model rows inside an outlined roster, and place any secondary action for a selector in the same row under the selector.

Archive opening shows the in-chat mark immediately. A short page stays in place until an upward gesture. Offer an explicit refresh when a saved tail lacks a usable shared boundary.

Match the painted top and bottom of the composer glyphs within their 18 px boxes. In General, group the version and network update controls and keep the separator before Sleep. The voice sample uses the existing speaker beside the voice selector. Notification selectors share one resting width and retain content-sized open menus.

Use a tinted caption-height header with one bottom divider inside both the agent and recognition-model rosters.

Use the Notifications resting width of 224 px for Settings value selectors. Open menus retain content sizing. Give the recognition roster its own card and place speech language in the microphone card.

Restore the composer artwork and stroke from before the painted-height adjustment. Keep the shared 18 px SVG box for the microphone, send arrow and Attach.

Shorten the send glyph at its lower endpoint in all three composers for optical balance with the microphone.

Give the local version and network update rows their own card in General, with a divider between the rows and an accessible region label. Draw dividers only between computers in the network update dialog. In Notifications, give the test its own row label and a Run button.

Use the same roster header for downloadable voices. The local agent roster includes all supported CLIs and shows the reported installed version. Installation starts in the terminal. Keep the login requirement beside its action, with account and removal actions also available in agent settings.

## D-333 — Keep ordinary transport receipts out of the chat (T-397)

Keep acceptance events in the feed data for task timing and synchronization. The transcript omits routine acknowledgments, remote acceptance waits and positive delivery receipts. Keep the queue actions, failed or unknown delivery when it requires attention, worker questions and live reasoning.

An already loaded live transcript stays complete across the transition to a finished run. Reuse recently loaded local pages and their last reading position while refreshing the transcript. On wheel input at the top, start loading older pages as soon as a known boundary can be requested.

## D-334 — Open local archives at the latest message (T-413, T-414)

Reuse already loaded pages when reopening a local archive. Position the transcript at the latest message once the pane is visible. An upward gesture requests an earlier page and preserves the reading location. This refines D-333 for archived pages.

If a local archive page adds no space above the reading position, continue the same request sequence while the reader stays near the top. Keep the existing activity mark and stop when the reader can scroll into earlier content, the beginning is reached, or a read fails.

Label the managed agent profile row Separate profile and give it a Create action. Explain its effect on future tasks and the sign-in requirement under the title.

## D-335 — Put CLI installation and removal on the roster (T-387)

Show compact install and remove icon buttons with accessible labels and existing terminal confirmations. Keep sign-in beside the roster status when required. The gear menu offers Settings and the applicable account action. The agent dialog keeps executable and profile controls, model selection and project trust. This refines D-332 for the agent roster.

## D-336 — Show sign-in and sign-out icons on the roster (T-387)

Use the shared neutral 16 px action icon style with one door outline and opposite arrows. Keep the installed version as the roster caption. The gear opens the agent settings directly.

## D-337 — Include the saved Codex report in the delayed-exit notice (T-419)

Extend D-173 after a Windows worker completed its turn and saved an explicit report while its process stayed alive. Include the report text in the single delayed-exit notice when the run has a bound identity, the Codex turn still passes its completion checks, and there is no pending follow-up for the worker. Route the notice through the existing durable event path. Update the receiving coordinator to read the full report length. Older receivers retain their advisory text limit.

The notice leaves the task running and its locks held. Ordinary run verification still produces the final outcome and the durable verified report with its attachments and file changes. The coordinator can inform the owner of the saved text immediately and report the final outcome without repeating it. D-021 and D-147 continue to govern process exit and release.

## D-338 — Use stable public versions and retain the signed build sequence (T-421)

Kotel 1.0.20 uses tag `v1.0.20` and independent build 249. The sequence remains the signed update floor and Sparkle bundle version. The public name and version also apply to the local review app, which keeps its existing separate bundle identifier. Installed build 227 needs one compatibility update to build 248 with a legacy tag and manifest. That bridge can install the stable release through the same signed channel. Stage both legs as private drafts before authorized publication.

## D-339 — Grok Build name and project-scoped Antigravity MCP (T-420)

Grok Build uses the existing `cursor` provider ID, stored sessions and compatible CLI invocation. Keep the existing project MCP location and worker guard. The native `grok` command has a separate version banner and documented headless interface. Fresh installation, version and sign-in probes, streamed output, resume and worker permissions need separate acceptance on the unified CLI before changing discovery or launch.

Google Antigravity is an external coordinator. The Project page adds the local `kotel` stdio entry to `.agents/mcp_config.json` only on request. It reads back the saved file and leaves global settings and other servers alone. The saved entry is visible separately from active coordinator MCP clients. The worker roster stays unchanged.

An installed MCP registration keeps its installed caption and Remove action when the agent still needs folder trust. Show the trust status and action in the agent's settings. Keep project MCP setup in the roster and remove the expandable manual commands.

The Project page uses the agent roster styling for MCP and keeps manual instructions collapsed. The Grok Build setup command is identified by `cursor-agent`. Removal cleans up the installer-owned companion command without selecting an unrelated `agent` from PATH. Codex standalone removal uses its installed launcher and package directory while preserving the rest of the profile.

The MCP section uses the same bordered roster, caption and row layout as Available agents. Installed and uninstalled entries use the shared muted caption color. The Install action adds the MCP entry to the project configuration. Use the Antigravity provider mark in the roster and in task messages from its coordinator. The agent setup project-trust warning uses the standard error notice icon centered beside both lines of text.

The MCP roster offers Remove for the current project’s installed or outdated registration. Confirm the agent and project before removal, verify the entry is gone, and preserve unrelated settings and ambiguous or foreign entries. On macOS, when a separate copy recorded its executable for the standard data directory, use the regular Applications bundle for the MCP executable when available. This keeps the installed and legacy alias paths recognized without rewriting provider settings.

## D-340 — Select a project inside Project settings (T-422)

Name the settings section Projects. Place the shared settings dropdown in the first row of the card, with the label Current project. Show the current project on open and use the project's display title in the menu. Changing the dropdown updates the folder, worker instructions, and MCP roster in the open settings window. Writes, installation and removal use the settings selection's project key. Keep project settings selection independent of the task filter and the open conversation.

Group the Settings navigation by purpose. Place Projects, Agents and Network first, then add an inset divider before General, Dictation, Speech and Notifications. Keep the same groups at narrow widths and show audio settings where supported.

Combine the current project's title and the project picker in the first setting row. Edit the title in the field or use its trailing button to choose a project. Save the display title on Enter or focus loss and keep the project key for network routing. Show the key once in the note below the field.

Open Projects as the first active section whenever the owner opens program settings from the gear menu.

## D-341 — Antigravity worker model defaults (T-423)

Start with Hydrogen Medium, Carbon Medium, Neon Medium, and Neon High in that order. Prefer Neon Medium when opening a new task for the agent if the model is enabled. An existing selection or a saved default takes precedence. The starter list does not measure model access for a particular account.

## D-342 — Show queued owner messages in the reply composer

Place the queue in a separate panel above the reply composer, with the same spacing as between adjacent sidebar task rows. The header uses one muted line for the title, plain count and delivery timing at the sidebar task metadata size. Use the same vertical spacing below the header, between previews and below the final preview. The message rows have no separators. Align the disclosure with the delete action and use the same spacing as the sidebar footer icon buttons. Keep the existing send arrow. During the wait, show the owner's own queued notes in the panel. On handoff to the worker, display the note in the existing transcript order. Preserve explicit outcomes when send-now or recall is unconfirmed. Keep the existing executor and peer delivery protocol. A paired note may be shown in the transcript until the executor confirms that it is queued. Legacy peers may supply no such confirmation.

Offer the existing recall action and a separate delete action while the note is eligible. Send-now keeps the capability checks in D-313. Honor D-330 when moving a message back to the input.

Use the collapsed sidebar project glyph for the project label under the reply field in every sidebar state.

## D-343 — Show CLI installation and registration separately (T-387)

Tell the owner to finish in the terminal and give the path to Find in the agent settings. Show a recorded interruption separately. A validated executable from a setup receipt remains visible when background registration is unconfirmed. Show the account, removal and enable controls for that executable. Refresh discovery on window focus. Registration still requires either a single receipt-based attempt or an explicit owner action after an uncertain result.

For Antigravity, launch the CLI's dedicated terminal sign-in and recheck the account on return using its model listing. Recognize successful listing or the CLI's explicit sign-in requirement; leave other failures unknown. Never request a model turn or expose the listing or account details in the check result. Sign-out opens the interactive CLI and tells the owner how to run its own logout command. When an older background client refuses to register this provider, direct the owner to open the new build.

## D-344 — Search the model catalog without adding search text (T-423)

Show a compact empty search result. Keep existing saved IDs available in settings so the owner can remove them by turning them off and saving. The adapters still accept explicit model selections through their existing interfaces. Order known Antigravity families from lighter to stronger and order effort levels within each family.

## D-345 — Show a new chat as soon as the owner sends its first message (T-372)

Show the first outgoing message immediately on submission and keep the composer visible. After task creation is confirmed, use the acknowledged task ID and the message to keep the new chat visible through the initial read. Replace the pending bubble with the authoritative message. Return the message and its attachments to the draft if the start fails or remains unconfirmed.

Open in tab puts the chosen task in the focused pane and keeps the previous task in the tab bar. Keep surrounding splits in place. See D-347 for separate windows and the open commands.

## D-346 — Deliver one queued message per automatic continuation (T-085, T-417)

After a verified report and run exit, the next automatic note run takes the oldest pending message. The following messages stay in the queue and get their own turns in the same session. Paired task origins receive delivery updates for the message selected for that run. Explicit send-now and the existing context handoff on question answers and explicit continuations retain their rules.

After a reply is acknowledged, read the selected conversation so the queue can reflect its recorded state independently of task list changes and the ongoing watch.

## D-347 — Open a single task in a separate window (T-372)

Open in tab uses the focused pane. Open alongside adds a column beside that pane. Open in a window shows one conversation in a separate window and keeps the original layout. Use available screen space next to the main window when possible. Put the three actions below the task operations and a divider. Hide all three while the task is open in a tab or separate window. A sidebar click focuses an existing separate window. Closing it restores the opening actions.

## D-348 — Separate Antigravity catalog entries from the enabled-model limit (T-423)

Show the choices reported by the installed Antigravity CLI in the settings picker, including optional reasoning levels. The four starter choices remain the default enabled set. Label the maximum enabled count as a limit. Account access depends on the local CLI account.

## D-349 — Admit team work on the receiving department host (issue #323)

For the two-department pilot, each department enrolls its server separately. One server also hosts the gateway. The destination may offer its own host to one source network for one project and local checkout. A new grant is private. Approving one assignment or changing the standing grant takes effect on the destination. Recheck the grant immediately before dispatch and reserve the checkout through local task admission.

The gateway accepts a versioned set of assignment messages with separate team credentials. The receiver selects the restricted Claude task profile and issues a worker receipt. Keep the project path and ordinary device permissions local. Keep the original assignment and delivery IDs across a disconnect, including while a cancellation awaits confirmation.

## D-350 — Transfer the team gateway when its host leaves (issue #323)

Leave ends one network's membership. When the gateway host leaves a populated team, it chooses a recently seen member with a reachable pinned server. It freezes the mailbox, and each other remaining member saves the successor's identity and address before acknowledging the move. The successor imports the active membership and the sequenced mailbox in one local transaction. The departing host checks the installation receipt before clearing its team. A lone member can leave immediately.

The local queue route, peer identities, project grants and assignment IDs survive the transfer. New invitations use a fresh secret. The owner removed the Disband action. Each network can leave on its own, and the last network closes the empty gateway. Each participating host keeps its own project history. This protocol covers an explicit departure. Sudden gateway loss before a handoff still requires recovery of that gateway.

## D-351 — Add archive pages without replacing the visible rows (T-395)

Keep the archive rows and reading position during a page read. Center the conversation activity mark in the paging footer with the same balanced spacing as Show More. Project history cursors page independently of completion order. Keep the initial archive ordered by completion time, then append each returned batch in completion order below the previously loaded rows. Reveal the first new row if the reader stayed at the footer.

## D-352 — Use the network server's address for team invitations (issue #323)

Creating a team requires its name and a running local network server. The server's first advertised address supplies the invitation address, with the configured external address first when the server offers internet access. Invitation links use HTTPS, and creation checks the server identity and certificate at the chosen address. Gateway shows the reusable invitation after creation.

## D-353 — Add Russian Vosk models to offline dictation (T-424)

Keep the three Whisper downloads and their existing selections. Offer Vosk Small and Vosk Large in the same recognition roster on macOS, with their download sizes and a note about accuracy and memory use. Vosk recognizes Russian and uses its model language. Keep the saved speech-language preference for Whisper when switching engines. Ship a pinned Vosk runtime with the Mac app. Download model weights on explicit request, verify each pinned archive before unzipping, and publish the extracted directory only after installation succeeds. Use the recording's selected recognizer for the existing local PCM-to-text flow.

## D-354 — Set up team membership from a paired computer (issue #323)

The owner may create or join a team from any computer paired to their network. The network server uses its own advertised address and persists one membership for the whole network. Its authenticated device API accepts enrollment and membership reads. A paired computer can copy the gateway invitation. Team identity keys, admission policy, task execution and gateway handoff stay on the department host. An older server requires an update for remote setup. After an uncertain response, the window reads the current membership.

**2026-12-03, T-429.** Any authenticated computer paired to the receiving network can edit its team task permission. The host owns the checkout and applies deny, ask or allow to assignments from the window and from a coordinator. A new shared permission applies to all current team networks and every active project with a checkout on the host, including later additions. The host resolves the requested project at receipt and verifies the checkout again at admission and dispatch. Existing limited permissions keep their scope until the owner applies the policy to all projects. Paired updates carry the observed revision. Individual approval prompts still appear on the receiving host.

## D-355 — Use distinct Antigravity MCP server names per project (T-425)

Antigravity reused the `kotel` connection across two open projects on the owner's Mac. Install a stable, project-specific server name in each new Antigravity workspace configuration. Derive it from the exact routing key so case, display titles and characters in project names cannot merge the names through normalization. The command still receives the routing key in `--project`.

Keep existing verified entries and their permissions, including `kotel`, `messenger` and the project-named format used for the local workaround. Explicit removal deletes only the single verified entry for that project. A conflicting registration requires owner resolution. The global Antigravity config and other coordinator providers keep their existing behavior.

## D-356 — Wake the owning coordinator on a project event (T-426)

Extend D-124 with a one-shot event watch tied to the chat that owns the project. Grok Build and Antigravity use their conversation's native notifications where available. Codex checks the shell thread on its local App Server before arming and delivering a cursor-only wake through the queue. A quiet project generates no model turns. Delivery does not claim ownership, acknowledge events or retry an uncertain result.

## D-357 — Move the update arrow into the tray (T-427)

Revise the active glyph from D-219. Use the existing download artwork for update activity in the computer indicators and notification, with the shared action-icon stroke weight. The arrow moves vertically down toward the stationary tray and fades between cycles. Reduced motion displays the complete static glyph.

## D-358 — Keep chat activity on one line (T-428)

Use the available width to shorten chat activity captions with an ellipsis. Reserve space for the icon, disclosure chevron and live command timer. The existing window tooltip shows the full caption when clipped. Expanded action details keep the recorded text.

## D-359 — Identify Grok Build to coordinators and follow its installer command (T-430)

Expose the product name in coordinator responses and accept `grok-build` for task and version requests. Resolve the alias before idempotency checks and network routing. Keep `cursor` in stored provider identities and the peer protocol (D-339).

For a saved Unix installer release under `~/.local/share/cursor-agent/versions/<release>/cursor-agent`, use `~/.local/bin/cursor-agent` when it resolves to an executable in that same release tree. Apply this at registration and when preparing a task or launching a saved run. This handles updates that already removed the previous release. Recovery of a failed task still requires an explicit request.

## D-360 — Require confirmed sign-in in the limits popover (T-431)

Show a provider after a positive status check for its enabled CLI and profile. On the local computer, reuse the window's qualified diagnostics and recheck older results when opening the popover. Paired computers send a positive confirmation from their recent status probe. Older brokers still receive compatible presence and limit data. The popover omits agents with unconfirmed sign-in and stops displaying expired percentages while awaiting an updated measurement.

The installed Grok Build launcher's status and account information contain no quota fields. A running task can use the account while leaving its current quota unknown to Kotel. A structured account-usage source is still required for live percentages. Show the missing-data label without a track for unknown limits.

## D-361 — Put network updates beside the computer roster (T-431)

The gear menu contains the local update check. General omits the duplicate control. In My Network, show the name, installed build and connection status of each computer. Keep the last reported build visible for an offline computer. Refresh the roster through the existing presence polling and use the confirmed version from the update stream when it is newer. Use the per-peer update arrow with confirmation in the roster. Keep the computer context menu in the sidebar. Keep individual peer updates in My Network. A Check button below the My Network roster compares the published Kotel version with local and reachable computers. After a successful network check, offer Install updates for one or more eligible computers. Confirm the computer names once, recheck eligibility before dispatch, send to a remote network host after its peers, and start the local update last. The network check is visible only for a reachable membership or a running network host with an advertised address. The combined installation dialog from D-332 is retired. Computer names, team network labels and status cells align with the shared card inset. Give team computers the same table and retain their network names. Team offers can include the host build for display. A gateway that explicitly rejects the extended format receives the earlier offer, and versions missing from either computer roster are marked Unknown. Team entries have no update controls.

## D-362 — Show the paired Team connection with the shared status label (T-432)

Use the green Connected label and keep the connection date when the paired computer's network host confirms team membership. A failed status read or gateway departure does not show a green connection on the paired computer. The network host continues to show its own gateway reachability.

## D-364 — Put the missing file explanation on hover (T-434)

Render an unavailable file as muted text in the same path column as the links. Short paths appear in full. When a path overflows, place an explicit ellipsis at the leading edge and fit the trailing graphemes into the remaining width. Keep the original path for Copy Path. Put the unavailable-file explanation in the shared row tooltip.

## D-365 — Show the host's network name on paired computers (T-435)

Show the Network name field on the Team tab for every computer on the network. The authenticated host returns the saved network label, or its computer name when no label is set, independently of team enrollment. A paired computer displays the name read-only and gets changes through the existing Team status refresh. Rename the network in Team settings on its host. An older or unreachable host leaves the name unavailable.

## D-366 — Show overlapping commands in their own groups (T-436)

Pair start and end events by run and command ID. Count open commands within each group. When a later group starts, keep the command name visible in each single-command running group. Only the newest group with an open command shows the animated status and timer. Its elapsed time uses the earliest open command in that group. A completed group of tracked commands shows the recorded outcome even while the task continues.

## D-367 — Disconnect the whole network from a paired computer (T-437)

Any computer paired to the network can request departure from its current team. The shared confirmation dialog identifies the whole network as the scope. The network host validates the observed membership and runs the same departure, grant reset and gateway handoff as a local request. Device pairing survives. Older hosts advertise no departure capability and the window explains the required host update. Team-wide task permission can be set immediately after enrollment. Admission still verifies the source against the current roster.

## D-368 — Edit the network name from any paired computer (T-438)

The Team settings field edits the network label before and after team enrollment. The network server compares the name displayed at the start of the edit and saves the new label without changing the team, computer name or task policy. An empty label restores the server computer name. Paired computers on an older server retain a read-only field with an update hint. This extends D-365.

## D-369 — Let the network server decide whether it can join a team (T-439)

In the Team tab, a failed or pending status read on a paired desktop does not block invitation submission. The explicit submission uses the selected network's authenticated server and reports the result of that request. Only a confirmed enrollment clears the invitation. A status read may reconcile an uncertain result without repeating the enrollment.

## D-370 — Retire proven stale task reservations at startup (T-440)

After revoking inherited receipts and before starting the queue, the supervisor may retire an ordinary task reservation in its own data directory. The registry ID, task run ID and full process observation must agree with an interrupted, blocked or terminal run. Linux compares boot UUIDs, Windows requires an advancing OS boot counter, and macOS requires the same host with a different versioned boot session UUID. On the same boot, Unix checks the PID's recorded start token and confirms absence of the process group with the kernel. Windows retains same-boot reservations because a historic job may have lost its name or the name may refer to a newer job. Unknown or mismatched evidence retains the reservation. Write the updated registry through the existing locked, atomic path. Task state, history, follow-up rules and persistent CLI recovery keep their existing behavior.

## D-371 — Refresh the status of retained shared task cards (T-441)

The authenticated retained chat access check carries the source task state, finish time and task revision. The reader merges newer status into its saved card summary and invalidates the project view when the displayed state changes. A retained running card without live worker evidence shows an unconfirmed status. Evidence for workers on the source travels with the access reply and expires 90 seconds after receipt. The reader can hide an unconfirmed or finished retained card through the context menu. A local hide records a visibility flag and preserves the saved conversation. Existing grant checks still govern access to shared history.

The coordinator can list its project's shared cards and hide them locally by source and task ID. Finished coordinator tasks can be hidden from the regular list. Cancellation and archiving use the existing task controls, including in opted-in coordinator chats. Viewing a shared card grants no control over its remote execution.

## D-372 — Explain disabled task launching and network cancellation delivery (T-442)

An explicitly restricted desktop launcher can preserve pending tasks, but the local window and current peers show why it cannot launch them. Older servers can receive the existing readiness payload without the added flag. The receiving supervisor services the inbox before outbound progress and leaves per-recipient message order intact. Broker acceptance and executor confirmation of cancellation remain distinct. Local removal is offered only inside the archive. Task cancellation and archiving continue through the authoritative task record. The computer's network roster entry uses the broker reachability signal when paired. Use the approved icon master with reduced transparent padding on Windows and Linux. The Windows application description and product name are Kotel, with existing installed and runtime paths retained for upgrade, shortcut, and firewall continuity (D-118).


## D-373 — Recovery rollout and coordinator readiness (T-443)

Apply D-372's archive menu rule to the retained card UI introduced by D-371. Read-only active cards still display an unconfirmed state when worker evidence expires. The coordinator can query a fresh peer's launcher-disabled signal, and idle computer recommendations omit that peer. Keep a signed in-place pilot gate for the combined changes and track diagnostic access, maintenance authorization, and the executable migration separately.

## D-374 — Split Antigravity effort-suffixed catalog IDs and report startup exit errors accurately (T-447)

When invoking `agy`, known Antigravity catalog model IDs that embed an effort suffix (such as `gemini-4-hydrogen-low`) and have an empty explicit effort are split into `--model <base> --effort <level>` so the CLI accepts them. `parseAntigravityEvent` preserves `result.error`, and model-rejection errors map to `invalid_model` (`ReasonModel`). Startup failures with non-zero exit code, no observed identity, and empty disposition report the exit error instead of falsely claiming an untrusted/different conversation.

## D-375 — Avoid opening a second Terminal window on macOS CLI setup and sign-in (T-448)

On macOS, `startTerminal` checks whether `Terminal.app` was already running before issuing `do script`. When Terminal was launched fresh and already opened its default empty window, the command runs in `front window` instead of spawning a second window.

## D-376 — My Network management, invitations, and safe server transfer (T-449, T-450, T-451, T-452)

Any authenticated member of My Network (the server or a paired computer) can rename a network computer (preserving its computer ID and tasks), obtain a one-time My Network computer invitation (strictly separate from Team gateway invitations), remove a paired computer, or initiate a My Network server transfer. Consequential actions (removing a computer and transferring the server) require a modal warning and explicit confirmation in the window, and an explicit `confirm: true` gate in the coordinator MCP tools.

Server transfer preserves `broker_id`, all peer IDs (including offline devices), tasks, pending mailbox messages, and pending renames. The current host snapshots state to the chosen online successor, verifies successor reachability before switching to `redirecting`, and notifies peers to reconnect to the new server. Failures or uncertain results stop safely without automatic retries or destructive cleanup.

## D-377 — Coordinator capability inventory and remote agent CLI installation (T-453)

[COORDINATOR_ACCESS.md](COORDINATOR_ACCESS.md) inventories Kotel application functions into directly allowed coordinator tools, confirmation-gated consequential tools (`remove_computer`, `transfer_network_server`), and owner-UI-only controls (interactive login/OAuth, security/access toggles, network bootstrap, Team administration, destructive local management).

`install_agent_cli` allows the coordinator to initiate and poll non-interactive installation of a supported agent CLI (`claude`, `codex`, `grok-build`, `antigravity`) on this computer or another online computer in My Network using the fixed official installer, claim-once semantics (no automatic retry on restart), and automatic Kotel registration. It always returns explicit local `sign_in_steps` for the human owner and never automates OAuth or login.

## D-378 — Update older managed Antigravity `kotel_task` entries and allow `kotel_task` MCP tools in headless runs (T-454)

`EnsureAntigravityTaskServer` recognizes any existing `kotel_task` entry in `~/.gemini/config/mcp_config.json` that has an absolute `command`, `args: ["task-mcp", "--from-env"]`, and only the managed keys (`command`, `args`, optional `tools` boolean map) as Kotel-managed, so runtime path upgrades and eager-tool list additions update the entry in place instead of failing with `MCP server kotel_task is already configured`. Foreign or customized entries (different args, extra keys such as `disabled` or `env`, relative command) continue to be rejected without modifying the file.

Because `agy` headless (`-p`) mode enforces MCP tool permissions (including eager tools) and soft-denies unapproved MCP calls while exiting `0`, `antigravityTaskArgs` now passes `--settings '{"permissions":{"allow":["mcp(kotel_task/*)"]}}'` alongside `--sandbox` for standard worker runs, and `--dangerously-skip-permissions` when `FullAccess` is enabled. This matches the pre-approval behavior of Claude (`--allowedTools`), Codex (`default_tools_approval_mode="approve"`), and Grok Build (`--approve-mcps`) without modifying `~/.gemini/antigravity-cli/settings.json`.

## D-379 — Built-in Go local agent harness, named local agents, and pluggable OpenAI-compatible engines (T-455)

Kotel provides a built-in Go agent harness (`internal/localagent`) invoked via the `kotel local-worker` subcommand so local model tasks inherit Kotel's process-group lifecycle, cancellation, and D-021/reservation invariants. Inference engines (`llama.cpp`, `qwen4_fast`/`NInfer`, `Strata`, `Ollama`, or any OpenAI-compatible server) remain external and pluggable rather than embedded in the Kotel binary.

Multiple named local agents share `provider = "local"` with a permanent `agent_id`, display name, endpoint binding, optional `read_only` mode, `effort` (`low`, `medium`, `high`), and custom instructions. Storage uses dedicated `local_endpoints`, `local_agents`, and immutable `task_local_snapshots` tables so existing `(computer, provider)` registrations stay backward-compatible and running tasks remain reproducible if an agent is renamed or retargeted. Network presence advertises named local agents via optional `Presence.LocalAgents` with unique IDs per computer.

Safety and performance invariants:
- `ProbeEndpoint` verifies both `/v1/models` and a live tool-call round-trip (`kotel_probe_ping`).
- Strict `read-only` mode blocks all mutating tools, including `run_command`.
- Text-tag `<tool_call>` parsing is opt-in and ignores tags inside `<think>...</think>` blocks and fenced code blocks.
- Every tool execution records an fsynced `intent` before running and `tool_result` after; resuming a session with an unresolved intent refuses automatic retry and stops with an explanation.
- System prompt and tool definitions stay deterministic and append-only (no dynamic timestamps in the prefix) to maximize server-side KV-cache reuse.
- Stage 4 adds remote model load/unload (`Загрузить модель` / `Выгрузить модель и освободить VRAM`) from any paired computer or authorized coordinator, draining active requests by default, reporting affected tasks with an explicit cancel option, confirming VRAM release, and blocking auto-reload while the GPU is reserved for another workload (such as Unity).

## D-380 — Deliver local model telemetry with ordered task context (T-460)

A local worker commits its per-call telemetry, context and pending progress message in the same project transaction. Reuse the existing context snapshot's run ordinal and sequence for the entire reading, including speed or cache changes at constant occupancy. The origin ignores stale deliveries and stores accepted measurements under its own task ID. Keep the entire step history on the worker and send up to 64 recent steps to the origin, with cumulative totals. Other authorized readers get numeric overview data on the latest shared chat page only. Historical pages, general network presence and shared task lists do not carry step details. This requires no broker schema change.

## D-381 — Separate owner quit, profile choices and benchmark evidence (T-464)

An explicit primary window close or application quit owns the current desktop client and its verified worker groups. Minimize, task-window closure, preview EOF, a second launch and updater handoff do not request this shutdown. Retain the separate explicit option to leave work running during client replacement. Exit signals are never proof of a finished run. Existing identity, group, receipt and recovery rules continue to apply.

Persist allowlisted UI choices in the active data root, independently of loopback origin and installed bundle. Load them before applying defaults. Import explicit native and browser preferences when a key has no previous value. Exclude credentials, drafts and pending commands.

Rank a benchmark only when every selected participant has an actual score for every selected exercise. A scored failure counts as a score. An execution error, missing slot or interruption does not. Derive historical coverage from trial evidence without rewriting completed records.

## D-382 — Run ownership, scoring and status feedback (T-464)

The supervisor owns each benchmark from creation to a terminal record. Window visibility and notification dismissal do not change execution. An explicit user stop or desktop quit requests cancellation. Use a read-only in-memory progress snapshot while the benchmark dialog is closed and fetch final evidence by run ID. Use the same activity mark as the chat, including reduced motion. Leave download arrows for actual transfers.

Persist a grading version independently of the application version. Retain old scores and label them as archived. Limit comparisons to completed runs with matching grading version and exercises. Inspect bounded artifacts and a restricted source subset. Never execute submitted programs as part of grading. Report unsupported constructs as unscored.

An explicit desktop shutdown acknowledges the control request before cancelling the listener. Worker receipts, group checks and recovery still follow D-021 and subsequent ownership decisions.

## D-383 — Profile import and pane readiness (T-464)

The main document loads the profile before creating task frames. Embedded frames share that profile and become visible after their own initialization promise settles. Detached windows fetch the profile independently. Keep native and browser source entries intact when import skips a damaged value. Accept the three legacy layout names alongside split trees. Validate ordinary writes as a complete batch.

New windows wait for CLI update status changes only when the supervisor advertises support. Older clients retain a paced status check. Coalesce overlapping download progress reads without resubmitting any operation.

## D-384 — Pending settings on owner quit and pane refresh scope (T-464)

Keep the private server and the main window alive until pending settings writes settle. Finish inline project edits as on leaving the page. Apply explicit sleep choices in order. A renderer callback can complete a pending native quit only once. After five seconds allow a stalled window to exit without treating the deadline as evidence of persistence or permission to release any reservation. Preserve the separate ownership rules in D-381.

During periodic recovery, share a single snapshot request only for an identical query in the same tick. Give each pane an independent copy. Fall back to individual reads without clone support. Keep change streams, task feeds, manual refreshes and detached windows independent.

## D-385 — Profile continuity during upgrade (T-464 / T-443)

Keep a pending settings write alive through the final update choice. Reuse the bounded renderer handshake from D-384 and preserve D-381 ownership. A relaunch must not send the owner shutdown command. Import explicit native choices only. Preserve unrecognized fields on disk without exposing them to the page. Reject a malformed document and reject an invalid change as a whole.

## D-386 — Executable evidence and network readiness (T-463 / T-443)

An explicit install probes an existing registered file once. Ignore its reported version if its identity changes or it disappears during the probe. Only confirmed absence permits searching for another installation on that request. Require comparable versions in increasing order before accepting an upgrade, including replies from older peers. A different hash for the same date has no defined order.

Publish committed readiness changes through the existing coalescing presence channel. Retain the periodic heartbeat for recovery. Broker acceptance of a stop changes delivery state only. Only the executor can confirm that the remote task stopped.

## D-387 — Benchmark completion and comparable configurations (T-464)

Require terminal evidence and a usable answer or tool call before accepting a model response. Never score a draft, a truncated turn or a fallback summary as the final answer. Count input inclusive of cached tokens. Require a complete set of observations for a speed ranking. Offer effort variants only when the runner consumes those settings. Resolve historical aliases without rewriting history or running duplicate configurations.

## D-388 — Model settings and transfer progress (T-464 / T-443)

An edit preserves omitted settings for the same configuration. An explicit zero or false is an edit. Keep a saved key only for the same server. A ready signal may publish runtime fields only for the matching launch. Use the existing local control channel for in-memory transfer progress. A changed set of transfers requires a roster refresh. Keep cancellation bound to its transfer ID.

## D-389 — Removal and launcher identity (T-463 / T-464)

Use the path from the card only to compare with the CLI discovered by the terminal. Require confirmation, verify the package location and confirm absence before reporting removal. Isolate setup and removal receipts by attempt. A deadline stops polling without inferring an outcome. Preserve registration settings for reinstall. Exclude a missing program from local offers and new task admission. Only reuse version and authentication evidence for the same executable and profile.

## D-390 — Committed CLI queue notifications (T-463 / T-443)

An independent writer can signal a committed CLI operation through local control. A receiving computer wakes the appropriate worker after committing the request. Wake delivery only after recording the reply. Coalesce signals and drain pending work in order. The durable queue owns execution and deduplication. A missing signal falls back to the periodic check.

## D-391 — Database recovery and compatible storage (T-464 / T-443)

Read the selector together with its format before changing the journal mode or selecting a generation. Verify project ownership and format before upgrades and on first open by a worker or event reader. Apply queue migrations together and computer migrations together. Retain the project-first publication order in D-188. Discard a writer connection on failed commit or rollback. Never replay an operation with an uncertain result. Keep the D-185 exception limited to failure before the transaction started.

## D-392 — Task settings and model activity (T-464)

Resolve the original model and address from the task's saved settings through its verified catalog. Take the unload policy from the current profile. Only the supervisor publishes a new port for a managed engine before launch. Group active local tasks once per report. Unreadable settings on an active task prevent an idle claim and must surface before unload.

## D-393 — Preference edits after a read failure (T-464)

Report an unavailable profile and skip startup import. Permit subsequent edits through the normal per-key merge. Reject null edits and refuse to overwrite a damaged profile. Publish private preference files and the installed harness version through a synced temporary file, replacement and directory sync where supported.

## D-394 — Chat drafts and submission lifetime (T-464)

The owning window holds unsent replies by task in memory and submits messages for embedded chats. Closing a tab can release its document while a reply is in flight. Deliver late results to the current composer for that task. Retain manual retries on uncertain outcomes and clear only the acknowledged reply. Keep draft content outside the preference profile.

## D-395 — Workspace persistence and reads (T-464 / T-443)

Persist tab identities and split geometry after registering the new tab. Exclude displaced chats and transient file panes. Dispose of unused embedded documents on a sidebar replacement and keep reading positions and pending work. Let the owner schedule fallback polling, sharing identical window reads only within one tick. Preserve individual change watches and independent detached windows.

## D-396 — Playback feedback (T-464)

Route a failed message playback to its visible task using the last active message identity. Keep voice samples and notification tests in their own settings controls. Use the same semantic icons as other inline messages.

## D-397 — Discover older shared archive titles on demand (T-464 / T-443)

Extend the discovery rule of D-316 for visible, completed archive entries. Keep the normal publication limit of 50 tasks in seven days. An explicit archive gesture or the existing more button requests up to ten additional titles per project and source advertising support. Send the title and card identity, ordering, state and routing fields only. Use an independent cursor for each source, project and filter. Exclude hidden or removed tasks, executor mirrors, tasks routed through another network and open conversations. Keep the existing member checks and require an attached project at the source.

A listed title grants its requesting member read access to that task. It conveys no right to edit or send a note. Keep unopened entries out of normal window snapshots and the recurring validation queue. Opening the conversation promotes it to the retained catalog. If the broker rejects the capability, continue ordinary publication without it.

## D-398 — Open from the saved page and validate at the source (T-464)

Update D-316 for active and archived shared conversations. Display the last saved page for this membership immediately, then check its version without a long poll. Wait for confirmation before enabling input. Reuse an earlier page only at the requested boundary. A confirmed withdrawal clears the visible transcript and stored copy. A temporary outage leaves the saved text readable and schedules reconnection.

Reserve foreground capacity when a live chat is waiting for changes. Retry a transient foreground chat read once, keeping the loading indicator and position. Allow another upward gesture after failure. When the source reports a changed boundary, refresh the tail once and reissue the requested read only if its boundary advanced. Never apply this read retry to sends.

## D-399 — Compact shared cards and project usage on demand (T-464 / T-443)

Refine D-397. Keep the seven-day publication window and the protocol ceiling of 50 cards per computer. Give ongoing and kept-open work priority. Publish at most 20 other finished cards without report text. Older archive pages and transcript reads still use D-397 and D-398.

Keep D-090's daily totals for compatible unfiltered readers. A window showing selected projects asks capable executors for aggregate counts on demand. Count each executor's matching projects once. Use the reader's day boundaries and show missing sources. The detailed task table and export remain local. Do not copy the project archive for statistics.

## D-400 — Read benchmark results and select configurations independently (T-464)

A member of the current network can select a reachable computer advertising shared reports. Return read-only summaries for finished runs. Exclude profiles, notes, raw failures, trial output and launch configuration. Preserve score coverage and the grader version. Closing the window drops the remote view. Selecting a report source grants no right to run or cancel work there.

Start each new comparison on this computer with all suites checked. List all computers first in the menu, followed by this computer and network members. Only the displayed configurations can be submitted. Keep a separate selector for all suites and each populated category. Individual checkboxes can override that selection.

Group effort levels by computer, provider and model. Keep speed variants and external runners distinct. For enabled cloud models offer known additional levels from the same provider's catalog for explicit selection only. The account may reject them. Each selected level retains its own participant ID, result and profile entry. A unique local chat alias can label the corresponding endpoint. A benchmark never imports that agent's private instructions.

## D-401 — Separate model reasoning from agent work (T-464)

The owner wants a single chat selection and independent control over tool use. A server may have no explicit reasoning parameter. Advertise only declared model levels or values reported by the loaded engine. Keep the native wire ID, including levels outside the old three. Never derive levels from a filename, family, preset or thinking toggle. Local engines that do not publish compatible metadata can be configured manually. An empty list leaves the request parameter out.

The named agent owns the preferred level, step limit, command timeout and post-edit reminders. Switching model level preserves the work limits. A tool may request less command time. The built-in runner can use tool-free calls for history compression and a final chat summary. Count their actual usage separately from tool steps. A budget stop cannot become a successful benchmark. External runners manage their own loop. Disabled agents stay saved and out of new launches.

Compare each compatible local agent with its effective work limits. Keep distinct settings under separate identities and offer extra levels for manual selection. Use one labeled option without native levels or for an external runner. Keep historical trial IDs and scores, read old task snapshots with their original semantics and resolve previous benchmark aliases only for explicit replay. A new benchmark never takes a named agent's private instructions. The endpoint itself remains available if no enabled matching agent exists.

## D-402 — Public 1.0.39 rollout and mixed-version support (T-443 / T-464)

Wait for the owner to review the local macOS build and approve publication. The signed public update can then precede the T-443 physical network pilot for this version. Keep all native signed upgrade checks and verify the public channel. Publication does not complete device acceptance. Keep the network host and clients compatible during the transition, and update all participants for the new history and reporting features.

After an explicit status report refusal, omit unsupported metadata in order. Keep the supported selections, project information and CLI status whenever possible. A host that cannot represent a model's sharing scope must not receive that model with a weaker scope. Remember accepted omissions for the existing readiness retry interval. This applies only to status publication and never authorizes replay of a task, message or update request.

## D-403 — Archive reading and cloud turn measurements (T-464 / T-443)

Open local and shared archives at the latest reply, including when the newest page is short. Preserve D-321's single opening read and early gesture-driven loading. Allow the activity mark to appear in the space above the first visible message before reaching the top. Keep the reading position while the page changes.

Use the sidebar computer glyph in limits and benchmark headings. Align trailing roster icon buttons with the heading buttons. Keep the normal card inset for switches.

Measure cloud output over a completed turn from launch to the completion event. Include tool time and waiting within that interval. Send the measured turn through the same ordered channel as the executor's window reading. Preserve the current window or its reset. The originating computer receives recent turns, and a separate shared chat reader gets an overview without individual steps. An aggregate token count alone cannot identify the input, output or cache amounts.

## D-404 — Measurement cards, notices and paired team state (T-464 / T-443)

Group agents under a computer heading with one card per provider. Label usage once and keep every reset with its measured window. Use the shared segmented control for available task measurements. Preserve the distinction between local generation and whole cloud turns. Do not synthesize missing sample history. A standalone model choice retains its exact identity even if an older catalog includes a level in the name.

Use automatic dismissal for temporary results by default. Respect explicit manual and off settings and retain live progress and required actions.

When the team view opens during a plain status read, immediately obtain the omitted team details. While checking, show recent names only for the same reachable membership. Never reuse an invitation, grant, revision or authority to leave. Clear display fields on network change.

## D-405 — One computer at a time for agent limits (T-464 / T-443)

Following owner review, replace D-404's group headings with the standard text and chevron selector. Open on this computer, keep the selection during refresh, and reset it on reopen. Show each agent in its own card. Keep status and measurements within the selected computer. The separate benchmark selector retains its multi-computer option.

Use a shared sliding selection for segmented controls. Reporting periods remain filters. Draggable document tabs and vertical settings navigation keep their existing roles.

## D-406 — Match values to the series and verify older reports (T-464 / T-443)

A benchmark number and bar identify the same participant. Keep the participant label visible. Ties have no single leader. With an older background client, the list can contain execution errors scored as zero. Read only the selected local report or the newly finished run, rebuild the summary from individual trials and keep unverified results out of rankings. Do not modify the database. Continue to use verified summaries directly for paired reports and current clients.

Keep D-360's profile and program checks for local limits. Start enabled agents before discovery candidates and use one activity mark for an initially empty list. Show the observation time on hover for a reported exhaustion without a measured percentage.

## D-407 — Plain benchmark failures and regular labels (T-464 / T-443)

Show the failed action and attempt count when known. Use a neutral failure message when the report omits the cause. Translate only known diagnostics in the window. Leave original trials, scores, uncertain replies and D-400 sharing limits unchanged.

Use the regular interface weight for names, headings and labels in statistics and limits. Emphasize key measurements and percentages with semibold text.

## D-408 — Remember the limits computer and separate network management (T-464 / T-443)

Following owner review, supersede the reset on reopen in D-405. Default to this computer only without a saved choice. Persist its identifier in the window profile. Keep missing computers selected until the roster returns or the user selects another computer.

Show rename, server transfer and removal only in My Network, subject to existing availability and confirmation rules. Keep update controls in both computer menus. The Team roster is read-only.

In agent limits, place the usage label beside the value for each period. The provider heading can carry a standalone status such as an exhausted limit without a reading.

Use the tallest available task statistics panel to size the popover. The available window height is an upper bound. Reserve space for each segmented label and keep temporary messages aligned at the trailing edge. A repeated installation result refreshes the existing card. Only a check that confirmed tool use gets the success icon.

## D-409 — Use the settings switch for benchmark choices (T-464)

Following owner review, use one switch per selectable configuration. Include the supplied level in the model name and retain the exact participant ID for launch and replay. Place the profile label beside its switch at the right. Keep the computer icon in the heading and omit provider icons in the list. Use a single line with full hover text in the picker and both chart views. Format recorded results at display time so old runs and saved profiles stay intact.

## D-410 — Editable benchmark names and comparison layout (T-464)

Suggest a name from selected variants and tasks until the user edits the field. Clearing it restores suggestions on the next selection. Store the suggestion as the run or profile name without duplicating it in the note. Leave existing saved runs unchanged.

Keep the legend as an interactive filter with coverage and error counts. Show the full title on hover. Put changes before the scale in percentage points for scores and relative percentages for performance. Changing the comparison must preserve the scale and current reading. Remove the blanket built-in task description and keep the incomplete result warning.

## D-411 — Prompt rates in archived benchmark reports (T-464)

The version 1 runner divided the total input across all steps by the time to the first token of one step. No prompt processing duration was recorded. Treat this rate as unavailable in detailed reports, summaries and comparisons, including summaries from older peers. Keep the database, scores, input counts, time to first token and generation rate intact. Accept reported rates from version 2 onward without a magnitude cutoff.

## D-412 — Benchmark launch form (T-464)

Show all computers on opening and retain the initial limit of two selected configurations. Give the name field and both filters the same responsive width. Following owner review, the profile card now spans the right column with the label aligned to the task names and the switch aligned to the task switches. This updates the label position in D-409.

Describe how many models will run each benchmark in a sentence. Distinguish variants when the picker supplies a common model group. Keep each selected configuration in the launch request.

## D-413 — Local worker readiness and harness installation (T-466 / T-468)

A local task worker reports its session, then waits for the supervisor to confirm that the store bound it to the run. The supervisor writes a single acknowledgement on the worker's input pipe. A closed pipe, cancellation, an unexpected byte or a timeout stops startup before the worker calls task tools. The normal receipt and permission checks remain in force.

On an explicit harness install, use an existing private runtime or a working system Node.js and npm pair. When missing, stage a pinned distribution inside the harness directory. Check the digest before extracting the runtime and npm files, verify both paths and publish the directory atomically. Installation, version checks and execution share the same runtime lookup. A remote request names a supported harness. The target chooses the package and install location.

## D-414 — Classifying a benchmark deadline (T-469)

Grader v3 gives each execution four minutes. Only expiry of that execution context counts as a failed attempt with a score of zero and a visible time limit. Model preparation failures, generic transport deadlines and cancellation remain distinct. Historical errors retain their original grading. Comparison requires the same grading rules and benchmark set. Count fully solved tasks separately from the mean, which still includes partial credit.

## D-415 — Model access, inventory and remote control (T-465 / T-470)

Model discovery, a running engine and permission to use it through My Network are separate facts. Keep inaccessible entries visible in the benchmark picker and give the reason. Show known unloaded managed choices as unavailable in new drafts. A switch controls engine residency. Manual unload continues to block automatic reload.

The standalone coordinator may request a scope change for one exact endpoint on one named computer. Only sharing fields change. For this command and harness installation, reject ambiguous targets, stale requests and mismatched replies. Never retry an uncertain operation automatically. A matching engine reply updates the remote switch before the success message. The window ignores conflicting cached inventory for up to 20 seconds, ending that protection on confirmation, removal, an error or loss of connectivity.

## D-416 — Per-model loading and idle time (T-471)

Set the policy on the computer hosting the managed model. It applies to every harness using that endpoint. External servers control their own processes. Existing and new managed endpoints default to on-demand loading without eviction. Manual mode requires an already loaded model. The optional idle policy allows loading on request and releases memory after 1, 5, 15 or 30 idle minutes, with 5 minutes preselected.

Count users of each engine process across supervised task runs, local trials, probes and individual network requests through the end of streaming. Start the idle interval after the last user finishes. Check every five seconds and defer eviction while queued or running work still needs the model or the store cannot establish that it is idle. An automatic stop permits a later request to load again. Explicit unload pauses automatic startup across edits and restarts until an explicit successful load.

This refines D-415. Show unloaded models that can start on demand as selectable and label them accordingly. Keep manually stopped and manual-only unloaded models unavailable. In a new chat, a saved proxy agent with known disabled sharing or an offline host remains visible with a distinct reason and cannot be selected. A task running directly on the model host uses local access.

## D-417 — Local task progress, corrections and picker refresh (T-472)

Limit each built-in search or directory walk to the shorter of its step budget and 30 seconds. Check cancellation during traversal. A stalled OS read may outlive its caller, so only the caller publishes progress and the detached walk can only read. Skip generated trees and binary files in broad searches. Keep a stopped search distinct from an empty result. Require a narrower query after a timeout. Apply a resettable inactivity deadline to the built-in model connection.

Keep command identity stable through progress and completion, including over the network. Publish counts and fixed activity labels. External runners may expose a step number, a known tool category and a normalized failure including an HTTP status. Keep arbitrary tool arguments, outputs, private reasoning and server diagnostics out of those events. Preserve the journal's uncertain-outcome protection.

A bound built-in worker can advertise immediate delivery for text notes. The requesting computer waits for queue acknowledgement before offering that action. Preserve ordinary notes. Interrupt model generation or a read-only scan at an explicit request, finish side-effecting operations, pair skipped tool calls, and insert the correction at the next model boundary. Confirm delivery after journaling the model's response. External runners have no corresponding input channel.

A background refresh must not close the new-task model picker. Avoid redundant disabled-state mutations. Rebuild genuinely changed choices against current indexes, retaining the filter, scroll position and keyboard focus by model identity.

## D-418 — Remote archive feedback (T-473)

D-264 still governs task ownership. Show the archive move while the exact completed revision is pending. Keep that overlay separate from the stored task and drop it if the request fails, the result is uncertain, or a different revision appears. Retain failure notices. A confirmed archive row replaces the success notice. Exchange catalogs once per committed edit batch and retain periodic synchronization as a fallback.

## D-419 — Signed updates over the paired network (T-474)

Offer packages only on an explicit request for a paired computer. The receiver selects a compatible newer build for its own OS and CPU. Use the existing broker, delivery tracking, work checks and update replies. A request for a local package must never silently trigger a public download. The sender may cache verified packages for other platforms without changing its own active version.

The receiver trusts its compiled signing key. Verify the manifest, size, digest and archive signature locally. Bind installation to the request and package and confirm the expected build, version and revision on return. Keep preview keys and packages separate from the release channel. macOS hands the verified package to the open app. Keep interrupted or uncertain operations explicit and do not retry on a timeout.

## D-420 — One chat action per operation (T-475)

Use the shared action names and icons for equivalent work. Keep paths, progress counts and runner metadata in the disclosure when available. Use a single disclosure when the only completed action would repeat its group title. Prefer a search expression over its directory. Pair duplicate end details with the corresponding command while preserving repeated invocations. A completed text response needs no synthetic terminal row.

Keep D-417's disclosure boundary. For external runners, derive tool categories from confirmed events. Show waiting status during an outstanding request and retain diagnostics on failure. Never copy external arguments, outputs or private reasoning into progress. The built-in worker can provide its own scoped targets and counts.

Send the current request separately from prior turns. In safe mode, expose a project skill index with workspace-relative paths for ordinary project work. Exclude inherited skills from benchmarks where the runner supports this. The existing full-access gate remains mandatory for headless edits. Shell approval is unchanged.

## D-421 — Reproducible offline benchmark protocol (T-476)

Replace synthetic checks with pinned evaluation data. Keep the small public snapshots and license texts available offline. Personal-access datasets stay in the importing profile and use content-specific identities. List exact subsets and transformations in [the audit guide](BENCHMARKS.md). Treat results as measurements of the selected agent configuration under the recorded Kotel protocol.

Use a stable prefix per suite and the same case IDs for all participants and repeats. Give each suite equal weight in the overall pass rate. Distinguish strict success, partial points, any success across repeats, consistent success, a trial deadline and an unscored execution error. Keep trials in the independent benchmark store. Limit detailed results to pages and send display summaries to other computers.

Allow authenticated model host polls and inference streams to outlive the broker's shorter generic HTTP deadlines. Bound stream lifetime, release abandoned waiters and retain cancellation. A test broker covers this path. Deployment and a paired run are separate acceptance steps.

## D-422 — Optional benchmark datasets and a saved judge (T-476)

Keep the 12 small public snapshots bundled. Put personal datasets behind a settings gear with local import or authenticated download, pinned source checks and per-profile removal. Keep the benchmark entry point available offline. Group sample size, attempts and profile saving in the left card. Show the right card only for relevant Kotel Harness step limits, HLE modes, judge selection or image and grading notices.

Offer one HLE selection per run. Choose its judge by computer and model in dataset settings and show the selection before starting. Pin the judge and revisions in profiles and results. Use a separate workspace for grading. Keep unsupported image delivery and missing grades distinct from incorrect answers. Never substitute another judge silently. Record the scope and caveats in the [audit guide](BENCHMARKS.md).

## D-423 — File submission and idle model polling (T-476)

Dataset trials using the built-in harness must submit the requested JSON file. Give the harness a matching system instruction. The grader checks the submitted file, so writing only that file needs no project test or diff reminder. Keep verification for other edits and preserve the separate endpoint probe. Never synthesize a submission from reply text.

On an older broker an idle host poll can outlive the ten-second HTTP write deadline and lose a newly dequeued request. Use the pinned client's eight-second header timeout for the idle poll. A current HTTP broker returns an empty poll after six seconds. Keep the longer budget for transferring a job and the dedicated deadlines for inference streams. Renew only the idle poll. Do not replay a lost inference or turn a transport timeout into an incorrect answer.

## D-424 — Limit dataset tools and reduce startup context (T-476)

For a new built-in dataset attempt, expose only reading the supplied grids or the submission and writing the submission. A completed text-only turn can receive one reminder to use the file tool within the same step budget and deadline. Keep evaluating the actual file. Never resubmit an interrupted request. Resolve the live model for a direct grading call using the same selection rule as the solver and reject judge tool calls. Distinguish a missing submission, a malformed answer and a missing verdict.

A large skill inventory used most of the input on a two-step file read. Above 8 KiB, list names and shared roots with explicit paths for aliases. Keep the full instructions available through file reads. Keep short catalogs unchanged. Wake network delivery when the owner commits an archive change, just as for an owner note.

## D-425 — Separate idle model polls from connection failures (T-476)

Renew the host poll without a delay only when the request was written, the caller is still active and the transport timed out waiting for a response. Go 1.22 exposes this condition through the network timeout interface. Keep the normal error path for failures before the write, caller deadlines, cancellation and incomplete job bodies. Never repeat a model generation on an uncertain result.

## D-426 — Sum active task time across runs (T-477)

2026-12-13, the owner reported that resuming a task hours later inflated its work time. Sum the recorded intervals of completed worker runs. Count a running interval from the observed launch of the current attempt. Exclude time awaiting an answer, waiting to launch, or sitting idle between attempts. The archive, task status, statistics, and export use the same total. The work disclosure may show its individual verified run time.

The executor sends cumulative active time and the completed report's individual run time to the origin. A remote live clock starts when the origin observes the launch. The completion replaces that reading with the measured total. Existing local records can be recalculated from their run history. Legacy remote wall-clock totals and estimates based on received progress cannot supply active time. An interrupted run with an unknown end does not supply a measurable interval. This revises the duration rules in D-166 and D-171.

## D-427 — Measure external harness requests at the worker boundary (T-479 through T-481)

2026-12-13. External CLI events can arrive after inference, aggregate multiple calls or omit the context and first-token measurements. Route each external run through an authenticated ephemeral loopback listener for chat completions. Give the CLI a random run key and apply the configured credential upstream. Stream the response through, observe completion and usage, and reuse the worker journal and paired task telemetry. Never replay a request on an ambiguous failure.

Use the latest measured request for occupancy and the configured capacity when known. Keep per-call statistics separate from session sums. A tool request is provisional until the CLI supplies an outcome. Limit public details to normalized actions, bounded workspace-relative paths, command names and selected subcommands. Preserve private command arguments, tool results, stderr and reasoning outside the shared transcript. Use fixed failure categories. Keep read-only shared history distinct from the paired task feed.

Keep each OpenCode home isolated. Use only the project skill catalog in owner chats and prevent repeated optional npm downloads in the disposable OpenCode configuration directory. Do not set a process-wide npm offline flag or share one writable plugin directory across projects.

## D-428 — Measure elapsed benchmark time on the coordinator (T-487)

2026-12-13. Keep high-precision UTC boundaries in the existing run and trial columns. Derive elapsed time from those boundaries so reopened reports and paged history agree. Keep worker time for throughput. Use the union of recorded intervals per suite, since computers execute concurrently and repeats can be separated by other suites. Reserve the full start-to-finish interval for the entire run. Mark legacy approximations without rewriting history.

Show each active computer's current trial in one progress card. Wait for a terminal result before warning about missing scores. Keep the plain-language description beside the suite name and the task count at the right edge.

## D-429 — Show configured model placement and the selected harness (T-488)

2026-12-14. Keep the model name editable and suggest the filename stem or API model ID. In Settings, place the memory mode in parentheses immediately after the engine, followed by sharing and activity. Show the complete line and context size in tokens on hover. Use the launch default for managed engines that receive a context argument and preserve the blank automatic setting in the editor. List the model and harness under each agent.

Use the selected computer's inventory to resolve local agent IDs. Show the worker and, for a network binding, the model server separately. Display configured llama.cpp placement. A server API or an older peer may have no placement data. Never infer placement from the device or the model name. Keep missing harnesses unknown on older peers. Current workers explicitly advertise the built-in harness.

The optional presence fields carry a harness ID, memory mode, context size and an existing network binding ID. If an older broker refuses these fields, drop them first and preserve supported inventory and reasoning levels. These details have no effect on task eligibility or execution.

## D-430 — Let Settings navigation identify the active section (T-489)

2026-12-14. In the Settings dialog the selected navigation item already identifies the active section. Keep the section heading available to assistive technology and preserve the references from the project and network cards. Use the existing visually hidden class so the first control follows the same inset as the benchmark settings. Keep the dialog title, card headings, and standalone screens unchanged. D-432 supersedes the dialog title rule at narrow widths.

## D-431 — Keep owner permissions together (T-490)

2026-12-14. Put Permissions between Network and Benchmarks. Keep the local full-access control in its own card and group incoming task acceptance, full access for network tasks and log sharing under My network. The controls keep their existing scopes and saved values. Opening the page makes no permission changes. Put a divider between adjacent settings rows only. A group heading and its first row share the card without a divider.

## D-432 — Show Settings sections on demand in narrow windows (T-490)

2026-12-14. At 620 px and below, use the dialog header for the current section name and a menu button. Show the same navigation over the page so opening the menu preserves the content position and the available sections match the desktop. Dismiss it on selection, a second tap, a tap on the shade or Escape. Keep the normal sidebar above 620 px.

## D-433 — Use the installed trust key for private paired checks (T-491)

2026-12-14. Prepare a signed build from a committed tree on the developer Mac and send it through the existing paired updater. Keep the distribution key in the Keychain. Never switch a regular receiver to a pilot launcher as a prerequisite. The version guard distinguishes the pilot sequence from distribution previews beginning at 1.0.42-preview.272. The receiver still verifies both signatures, target, version and build, and waits for active tasks. A transfer is complete only after the recipient reports the requested version. Verify task execution separately. A public release check must leave queued private packages alone. The sender keeps the signed version for each digest and rejects a completion for a different or unconfirmed version.

## D-434 — Keep runtime identities stable and expose incomplete results (T-491)

2026-12-14. Show NInfer as the engine name. Retain the existing protocol and storage key so model configurations, prior runs and older peers remain readable. Partial benchmark rows show solved and scored attempts plus execution errors. Keep the existing complete-matrix requirement for a final ranking. Distinguish a missing result from an unreadable, oversized, non-regular or incorrectly encoded file. Keep the grading rules and the path-free diagnostics.

## D-435 — Distinguish a restored membership from a failed check (T-491)

2026-12-14. A paired client can restore its saved connection before the broker responds. While there is no response, check timestamp or error, show a neutral checking state in the local row and the connection section. Keep confirmed errors and the offline indicator. Other computers still use their own presence and contact ages. This does not change routing, eligibility or authorization.

## D-436 — Keep dataset submission and observed steps consistent across harnesses (T-491)

2026-12-14. Give each external CLI its own file tool name for dataset submissions. Keep the same exercise and file verifier. Exclude regular work, read-only requests and endpoint probes from the instruction. Use the observed model calls for step totals even if the CLI has no final event. Fall back to the CLI count only when there are no observed calls. Preserve an advertised remote context capacity and leave a missing capacity unknown. Report proxy failures without copying the broker address or device identifiers into new history.

## D-437 — Preserve shared tasks when the broker predates active timing (T-491)

2026-12-14. The 1.0.41 broker strictly decodes shared task lists. New clients post the complete snapshot first. Only after an explicit HTTP 400 on a locally valid list with active timing, send a copy without the two optional active-time fields before applying older compatibility steps. Keep the original snapshot, chat permissions, edits, model and launch information. Never resubmit an assignment or assume a lost response means rejection.

## D-438 — Finish the response at the stream terminator and record completion before display (T-492, T-493)

2026-12-14. Return a successfully decoded SSE response at its end marker, even if the upstream keeps the connection open. Forward undecodable streams without reissuing a request. Keep the durable intent before a tool or external process runs. Write adjacent result and history entries with one sync before reporting success. Close a started CLI command with a failed event on launch or journal failure. The command status alone never resolves an uncertain intent. See the [timing checks](reports/2026-12-14-t492-harnesses.md#stream-and-journal).

## D-439 — Deliver the Qwen Code request on stdin and classify file submissions separately (T-494)

2026-12-14. A piped task already starts Qwen Code 0.30.0 headlessly. Drop the additional prompt and describe its file arguments for dataset work. Keep the isolated workspace, approval mode, step limits and independent file verifier. Explain a reply without a result file in history and retain its zero score. Model inactivity remains distinct from the trial budget and owner cancellation. No automatic retry.

## D-440 — Identify the BFCL instruction revision in the suite version (T-494)

2026-12-14. The restriction against running the supplied functions applies to the simulation. It must still be clear that the participant needs to write the result file. Append `+prompt2` to the BFCL suite revision so the repeat and comparison checks distinguish the new wording. Preserve the source revision, data, answer contract, verifier and v4 scores. Other suites retain their existing versions. See [paired controls](reports/2026-12-14-t492-harnesses.md#bfcl-instruction-check).

## D-441 — Preserve an external benchmark's model transport error (T-493, T-494)

2026-12-14. Some external CLIs can keep issuing requests after a gateway error until the trial deadline. End only the benchmark child process when opening the upstream model request fails or returns HTTP 5xx. Preserve the first cancellation cause without disclosing the upstream body. The parent can record an unscored execution error and proceed to the next trial. Ordinary chats and their approval rules remain unchanged. See the [interrupted controls](reports/2026-12-14-t492-harnesses.md#runner-checks-interrupted-by-sleep).

## D-442 — Finish a built-in dataset trial on file submission (T-493, T-494)

2026-12-14. A paired Qwen 3 task left an answer file but consumed all 15 steps. The isolated built-in dataset tool can only write `answer.json`. Its first successful write now ends execution after the journal and command events. No extra acknowledgment turn, correction after submission or chat fallback. Rejected writes can still be corrected. The independent verifier grades the unmodified file, even when malformed. This is a change to the built-in harness behavior. Ordinary agents, external harnesses and text-only probes retain their own completion rules.

## D-443 — Limit the external file exercise tool set (T-492, T-494)

2026-12-14. For full-access file exercises in isolated workspaces use the resolved CLI version to select a smaller tool configuration. OpenCode 1.19.6 and later use a file submission prompt with read and edit permissions and a default deny rule. Qwen Code 0.30.0 and later exclude unrelated tools and deferred discovery while retaining the native system prompt, safe mode and approvals. Both tested versions exposed read, write and edit. This is a harness configuration change. Keep the same independent verifier and record the build when comparing results. Older or unknown versions keep their CLI options. See the [controls](reports/2026-12-14-t492-external.md).

## D-444 — Measure startup on the executor and preserve uncertainty (T-493)

2026-12-14. The first external request carries elapsed milliseconds from the start of loopback setup. Receipt times on the other machine can coincide, so older records with no measurement stay blank. A late tool confirmation updates its own step while the highest step number controls current activity. When execution stops or moves on without a confirmation, retain the request with an unconfirmed label. A pending write alone cannot establish that a file changed.

## D-445 — Separate the first owner request from task metadata (T-492, T-493)

2026-12-14. Present the initial direct request last with its original line breaks. Omit a title that merely repeats the first line or its abbreviated prefix. Keep distinct titles, project rules, holds and other metadata in the context. Use the same receipt and single read for all three harnesses. Preserve structured briefs for continuations, notes, held drafts and coordinator work. Keep the tool response, benchmark input and response grading unchanged. See the [owner controls](reports/2026-12-14-t492-windows.md#direct-owner-request-experiment).

## D-446 — Keep response timings visible without tool activity (T-493)

2026-12-14. Successful text-only answers have no tool disclosure. Use the existing external command events to show startup and the latest measured request in the Steps panel alongside the first-token metrics. An invocation without timings clears the line. Never estimate worker time using network receipt times or create a tool action for a text reply.

## D-447 — Distinguish BFCL call counts from malformed files (T-494)

2026-12-14. A well-formed list with extra or missing proposed calls still scores zero. Store only the submitted and expected counts in the verifier note. Keep older ambiguous notes generic in the window. Do not infer a cause from a potentially truncated response preview or change historical scores. Preserve matching for equivalent options and unordered calls. See the [replay of saved values](reports/2026-12-14-t492-answer-checks.md#file-grading-and-history).

## D-448 — Measure both CLI paths on the actual worker (T-492)

2026-12-14. Only an explicit acceptance build with the `kotel_harness_check` tag registers `/harness-check qwen3 read` and `/harness-check qwen3 absolute`. The latter puts the exact fixture filename into the request. A fresh full-access owner task on the selected external harness runs four alternating pairs of synthetic file reads with fresh sessions. Only a local managed Qwen3-4B-Q4_K_M llama.cpp endpoint without a secret qualifies. The direct path launches the installed CLI against that loopback endpoint. The integrated path uses the same CLI and prompt via Run, the monitor and an isolated journal. Timing excludes delivery of the outer task. No user-supplied fixture, executable, arguments or paths. Never enable this tag for distribution. Keep the installed model and project files unchanged.

## D-449 — Preserve evidence at the trial deadline (T-494)

2026-12-14. Record whether the isolated file exercise has a regular answer.json after the executor stops at its own time limit. Never follow links, read a partial answer, imply a timely write, grade it or change cancellation and provider error handling. Historical timeouts without this observation stay unknown.

## D-450 — Give local Qwen Code the Windows directory prefix (T-492)

2026-12-14. In full-access owner chat with a managed local endpoint, supply the Windows drive directory as a JSON-quoted prefix with forward slashes. Qwen Code requires absolute paths. Do not add the prefix for network endpoints, UNC paths, other platforms, benchmark submissions or other harnesses. On Windows 281 all eight Qwen 3 launches returned the current value with a relative filename in the user request. The previous eight launches on 280 reported read errors on both routes. No CLI upgrade or grading change.

## D-451 — Send committed task messages during periodic broker reads (T-492)

2026-12-14. Let the network loop send one bounded batch on an outbox wake while the HTTP inbox or periodic task-list fetch waits. The same loop still owns both durable cursors, applies the response only after joining the fetch, and keeps normal per-recipient order, operation IDs and acknowledgement rules. No extra polls, speculative launches or new retries. Keep the fairness read between send batches synchronous. Task edits still refresh the catalog before sending their receipt. Applies to every task provider.

## D-452 — Resolve the paired NInfer model during CLI startup (T-492)

2026-12-14. For external OpenCode and Qwen Code runs over the paired NInfer proxy, give the isolated CLI its ordinary stdin immediately after the journal intent. Qwen Code 0.30.0 stops waiting for initial pipe data after 500 ms. Resolve the runtime ID once per launch in parallel and hold inference at the authenticated loopback handler until selection succeeds. Only replace the top-level private model alias. Preserve the rest of the payload and the paired 8 MiB bound. Reject missing, unexpected or duplicate selectors and stop on ambiguous discovery. Never cache the ID across runs or replay a failed inference. Count the first step when the proxy forwards the request. Other engines, local endpoints, built-in execution and cloud agents retain their existing paths.

## D-453 — Compare NInfer on the Windows worker (T-492)

2026-12-14. Extend the private D-448 acceptance tag with two explicit Qwen 4 NInfer read commands for the managed local Qwen4-35B-A3B IQ4_XS NInfer v3 artifact. Require the matching runtime ID and the existing loopback and access restrictions. Resolve the model for each direct launch as the integrated runner does. Preserve the Qwen 3 scope. Remove the diagnostic command from the installed client after measurement by sending a newer untagged private build. No public release.

## D-454 — Grade native multi-step repairs on the executor (T-493)

The owner wants to compare the three harnesses on PC-1 with Qwen 4 via NInfer. Keep the D-453 private build gate and require a fresh owner task, the managed loopback model and a fixed case. Use a fresh directory and session per trial. No paths or commands come from the request. Test two public examples and six withheld cases against the submitted JavaScript in a separate permission-restricted Node process. Check the original tests and contract separately. Record the runner time before grading, request count and cumulative usage. Include delivery time separately. Rotate order and keep failures. These are task-level measurements, not a benchmark ranking or proof of UI step fidelity. Remove the tag with a signed paired update.

## D-455 — Probe the longer NInfer window without migrating profiles (T-500)

The owner requested a 128 Ki-token trial on the existing GPU. With both private check tags, a manual load of the stopped, exact managed artifact can request 131,072 tokens for both NInfer limits. A fresh Kotel owner check sends a synthetic long prompt with random markers and records only usage, match flags and elapsed time. Check actual prompt usage before claiming capacity. Do not infer memory headroom or autonomous performance from launch or recall alone. Do not change the saved window, endpoint, default build or model placement.

## D-456 — Separate presence from packet delivery (T-497, T-498)

Update the roster from current broker status on a separate clock even while delivery waits. Serialize roster writes and recheck the network identity. Keep the existing 45-second freshness threshold. The single sender may deliver task frames ahead of queued package data, with update control and unknown frames acting as barriers. Send one chunk at a time and yield. Preserve operation IDs, delivery receipts and the sole durable inbox cursor.

## D-457 — Keep recent evidence and measure correction cost (T-493, T-500, T-501)

Retain the beginning and latest evidence in long compaction inputs. Always read the requested range from disk before replacing an identical second large result still visible to the model with a short reference. Compare a new scheduling repair using the same harnesses. Only a known, completed private built-in run with failing public examples can enter one additional repair turn, with three tool steps and space for one summary. Never disclose hidden grades to the model. No automatic correction mode in the shipping build.

## D-458 — Remove managed external harness packages locally (T-496)

Use the existing confirmation dialog. Only allow installed external packages, excluding bundled Kotel, shared runtimes, agent settings and global installations. Check active work, benchmarks and installation before detaching a package. A rename failure leaves the original installation intact.

## D-459 — Keep installation identity during visible naming changes (T-502)

Use Kotel for the Mac executable and bundle metadata, new feedback exports, diagnostic labels and new broker certificate display names. Keep existing signer, bundle identifier, network identity and established profile locations. Use NInfer in local and paired benchmark captions. Retain the legacy key when communicating with deployed peers and reading their profiles. A Windows path cutover requires D-118 and D-248 continuity checks.

## D-460 — Keep the final harness outcome tied to the newest request (T-493)

A streaming client can see the end marker and submit its next request before the proxy records usage. Keep the delivery path streaming. Record counters from every completed response while letting only the most recently started request set the final tool, reply and connection state. Verify request starts and usage observations independently, including a deliberately late older response after a success or an interruption.

## D-461 — Keep upstream harnesses separate from cloud identities (T-504)

Use the original Pi and Codex CLI packages with a temporary home per invocation. Select the local provider explicitly. The external runner retains its full-access eligibility check. Only its per-run loopback credential reaches the child. Forward the native Responses stream for Codex CLI and Chat Completions for Pi, with the same paired model lookup and single source of usage as the other local runners. Never fall back to a cloud model. Continue to develop one built-in Kotel Harness.

## D-462 — Group local launches by model in the chat picker (T-505)

Use the model endpoint as the visible group and keep the exact worker selector for delivery. Selecting a model uses Kotel Harness when available. Offer a third menu inside the specific built-in runner when it advertises multiple reasoning selectors. The compact layout opens one level at a time with a back button. Show settings for engines, models and harnesses in Models. Put Computers immediately after Projects, followed by Agents and Models. Keep external harness defaults independent. Bind a missing local pair on first send through the existing settings API. Retain saved limits, instructions, access flags and old task snapshots. A remote worker continues to own its available routes.

In chat, select the workspace computer before the project. Filter models by source beside search. Selecting a shared endpoint changes only where the model runs. Show Kotel models first. Put the all-computers option first and select it for a general new task. Starting from a computer selects its own models and agents by default. Keep the filter available even with one source. Prefix the selected application and model with the source computer and a comma only for a separate model host. Omit the built-in harness in this compact label and show an external runner by name in parentheses. Retain the explicit runner in the picker and hint. Keep the agent limits default local and offer an opt-in overview grouped by computer. Do not add together account limits reported on different computers. Use the saved task binding to identify a separate model host in sidebar history. Do not infer it from the current agent profile.

## D-463 — Separate model order, agent location and project execution (T-505, T-506)

The source picker groups providers under the network name of each computer. Use the endpoint inventory order, independent of saved agent aliases, selected harness, load state and recent activity. The owner's default order uses insertion order. Save manual permutations by endpoint ID. Publish the owner's list in that order. A viewer can override a peer's order locally without changing the peer. New rows follow the saved rows. Changes to the list do not edit bindings or start models.

The project computer retains its workspace, tools and access policy. The optional agent computer supplies a supported agent under its own sign-in. The first experimental adapter is Codex in a personal network. Sharing starts off. Require an explicit grant, compatible clients and fresh authenticated availability. Keep project tools on the worker and keep credentials on the agent host. Unsupported choices stay unavailable. Do not fall back to a different account.

## D-464 — Choose a cloud account host independently of a project (T-506)

The project computer owns the worker, receipt, files, commands and task history. The selected agent computer supplies a decision using its registered CLI and sign-in. Every provider has a separate, initially disabled My Network permission. Changing networks clears these grants. The host checks the exact CLI contract, authentication, model, limits and permission before a step and verifies availability again before returning the result. The coordinator resolves each computer independently and rejects ambiguous names. No automatic account substitution or retry of uncertain actions.

Use native presence flags when available. With a broker that rejected those flags, query compatible peers through the authenticated model channel. Hints expire after 45 seconds and belong to one membership, machine and build. A hint cannot authorize execution. Keep the earlier client rejection path. Record each agent invocation and request round trip independently of the whole worker run. See [paired checks](reports/2026-12-15-t506-network-agents.md).

## D-465 — One cloud sharing switch in My Network (T-506)

Use one right-aligned switch in Permissions → My Network for the cloud agents of this computer. This replaces the individual switches in D-464. Save all supported provider grants in one transaction. Keep local model visibility independent so sharing an account cannot publish a private model or change team access.

Preserve partial grants from existing clients until the owner changes them. Show the partial state and explain that the first click clears access and the next grants it to all supported providers. A new sign-in to a supported provider is covered when sharing is on. Keep readiness, version, quota and permission checks per provider. Changing networks still clears grants.

## D-466 — Match harness work to model requests and keep recent activity (T-493)

Keep CLI tool IDs in memory only. Match a result to its request and the occurrence of that tool within the request. Retain support for runners that omit IDs. Charge the request once in the disclosure even when tools finish out of order. Limit outstanding matches to 128. Keep up to 320 harness progress items per local run or remote task and prune 80 at a time. Retain separate limits for command boundaries and visible messages. Advance delivery sequence numbers across pruning and invalidate old window cursors.

A coordinator that asked for a report must see an explicit failure if the built-in runner reaches its step budget or stops a loop. Preserve its partial summary. Keep ordinary direct-chat summaries, saved budgets and benchmark scoring unchanged.

## D-467 — Explicit report attachments and headless shell scope (T-493)

Use the existing preview reader and verified report delivery for up to four explicitly selected project images. Ordinary file references do not upload content. Coordinator-facing external runners can supply a final KOTEL_IMAGES line with a JSON list. Never interpret this line in owner chat or benchmark answers.

For Qwen Code in a supervised project task with full access, request the shell explicitly. Its headless auto-edit mode otherwise excludes the tool. Keep safe mode and auto-edit. Standalone probes, read-only agents, restricted work, messenger-only tasks and benchmarks receive no shell grant. This updates the earlier shell decision for full-access project tasks only.

## D-468 — Team inference for projects in a member network (T-507)

Keep project ownership, tools, locks and reports on the requesting computer. A Team source supplies model responses or cloud decisions under its own sign-in and limits. The window requires explicit selection of another member's source. Existing Team task assignment rules continue to govern execution in someone else's project.

Use membership-scoped device identities, authenticated gateways and a separate short-lived inventory and queue. A source cannot be a project target. Cloud sharing requires an independent local grant for the current membership. Local model sharing follows the owner's Team or combined scope. Do not export network proxies, account credentials, private model URLs or personal task history. Prompts and tool outputs cross the gateways and must be treated as shared with the provider. Recheck current access at the host and reject stale or mismatched routes.

## D-469 — Available harnesses for a paired model (T-508)

2026-12-15. A peer can offer installed runners for an enabled writable local Kotel profile on a model shared with My Network. The picker and coordinator use a stable opaque selector for each missing pair. Resolve the selector on the project computer when freezing a new task. Keep saved profiles, including disabled pairs, authoritative. Do not write convenience profiles, re-export another peer's endpoint or change an existing task.

A 1.0.42 broker rejects the two newer runner names. Omit just those fields and recover them through the paired capability response for IDs already in the roster. Apply the same network, device, version and freshness checks as for workspace hints. This adds display information only. Never infer permissions or invent an agent from a hint.

## D-470 — Keep version requests independent of package chunks (T-498)

2026-12-15. Allow a read-only agent version request and its response to pass a package part in the same bounded turn as project traffic. Preserve the original order among non-package frames, keep one chunk moving, and stop at unknown frames and update barriers. Measure local queue departure separately from the complete round trip. See [paired acceptance](reports/2026-12-15-t508-paired-harnesses.md).

## D-471 — Preserve supervision in private project trials (T-493)

2026-12-15. A standalone task and an owner task have different tool profiles. Use a fixture-only task reader in the opt-in project check for an already supervised, full-access external runner. It exposes only the current exercise. Only the outer task can contact the owner. Do not expand access for ordinary tasks, benchmarks, read-only runs or unsupervised trials. Keep narrower tool lists experimental. See the [scheduler controls](reports/2026-12-15-t508-paired-harnesses.md#scheduler-repair-with-pc-1-inference).

## D-472 — Share the package send budget across nested sends (T-498)

2026-12-15. One network loop owns the sender. Once an upload yields, nested outbox flushes in that turn defer to the next wake. Give an already buffered inbox response priority on the next turn. Keep existing durable delivery, acknowledgements and full-mailbox behavior. Record receipt-to-reply processing for version requests on the answering peer's own clock, using optional duration metadata. Ignore negative or implausible durations. A clock difference between computers cannot measure transport latency.

## D-473 — Report explicit command refusals separately (T-509)

2026-12-15. Only a structured declined command status gives the declined label. Keep failed commands and nonzero exits as errors. Preserve slot correlation for multiple tool calls. Never publish raw command diagnostics from the CLI in response to a failure. An isolated, opt-in Windows check can report fixed diagnostic categories for one workspace echo. It cannot run setup, change user preferences or relax permissions.

## D-474 — Keep verification failures visible within an edit (T-501)

2026-12-15. When tests are required, retain the hash of each failed test or build command since the latest observed edit. A passing unrelated check cannot discharge it. An identical successful check clears that failure. Reset evidence when files change. Keep the existing reminder and step limits. Do not automatically replay commands or infer failure from unrecognized exit details.

## D-475 — Check all project stores when disconnecting an agent (T-507)

2026-12-15. Use the existing machine write transaction and validated project catalog to check unfinished work in each project database. Reject removal on a read failure or active or waiting task for the local agent. Retain the single-database path.

## D-476 — Explain Windows shell failures without changing the machine (T-510)

2026-12-15. If a Windows Codex CLI run records a failed shell command and no successful one, ask the installed CLI for Windows sandbox readiness once after the run. Use a clean home outside the project, remove the model key, allow three seconds and send only initialization and a status query. Attach a recognized setup or update state to the last failed step. Keep the CLI's answer, task result and tool counts unchanged. No probe on benchmark runs, explicit declines alone or successful commands. No automatic setup, elevated access or use of the owner's account. The probe describes the isolated environment. It cannot establish the reason for each exit.

## D-477 — Separate task list synchronization, message delivery and server contact (T-498, T-510)

2026-12-15. Keep the last catalog failure scoped to the network until another catalog exchange clears it. A successful mailbox poll cannot clear it. A failed catalog poll cannot suppress fast messaging. Preserve failures from actual sends during the poll. Validate private task summaries before publication and report only fixed error categories. Retain compatibility downgrades after explicit refusal of a valid list.

If a presence connection ends with EOF, allow one authenticated read-only contact check within the remaining report deadline, capped at three seconds. On success show a stale roster warning and retain the previous snapshot and timestamp. Never resend the presence update to settle an ambiguous outcome. A failed contact check or revoked device still shows a connection failure.

## D-478 — Measure path hints and independent checks separately (T-501, T-510)

2026-12-15. Give Pi the project directory only for a managed Windows endpoint in ordinary owner tasks. Keep path hints out of benchmark prompts. The additional boundary-case instruction in diagnostic build 316 did not fix the missed case and increased work on the dependency problem. Retire it from the standard build. Keep the existing verification gates and step budget.

## D-479 — Preserve the reason for a loop stop (T-510)

2026-12-15. A Windows run tried different commands and stopped after three identical tool errors. The adapter had preserved the reason but the summary grouped every loop stop under duplicate calls. Give the existing verified error detail its own summary. The window recognizes both that summary and the previous summary with its original detail. Keep the generic fallback for older reports without detailed evidence. Do not infer the reason from command text or raise the limit.

## D-480 — Keep evidence separate from guidance in project trials (T-510, T-501)

2026-12-15. Report unexpected entry counts, changed fixed file counts, missing or invalid required file counts and one-based exception positions only after the isolated exercise. Retain the existing binary score and independent integrity requirement. Do not send grader feedback or private file names into a review. In four paired trials a three-step review of the public contract and submitted source took 79.419 seconds and changed no scores. Keep it experimental. See the [controlled checks](reports/2026-12-15-t510-followup.md).

## D-481 — Give file submissions the appropriate tools (T-494)

2026-12-15. Pi advertises just read and write for standalone dataset submissions. Retain the usual tools for project work. Give Pi and Codex CLI explicit file tool guidance for dataset submissions. Keep the existing suite instructions, input data, version and scoring. The change belongs to the runner under test. Distinguish BFCL JSON syntax, missing outer object shape and invalid call lists in the history view. Never infer an answer from a chat message or silently wrap malformed data.

## D-482 — Select the isolated Windows backend explicitly (T-510)

2026-12-15. Use the same MXC selection for Windows Codex CLI execution, the private compatibility check and the readiness query. Pass the system drive with the host system root and disposable profile. Keep the workspace write boundary, managed restrictions, isolated model credentials and absence of user configuration. Do not auto-provision a machine or silently fall back to a weaker backend. A readiness response identifies the configured backend. Require a command result to verify execution. See [Windows controls](reports/2026-12-15-t510-windows-queues.md).

## D-483 — Let independent messages pass one in-flight package part (T-498)

2026-12-15. Extend D-472. Only the HTTP transfer of one package part may run separately. The network loop keeps ownership of selection, inbox application and durable delivery receipts. Existing ordering barriers apply during transfer, including after a cancellation. Hold off on a full recipient until the regular tick. Join the outstanding send on shutdown and retain any unconfirmed operation for normal deduplication. Record broker residence and local inbox waiting separately on version messages when matching clock samples exist. No protocol extension or broker update is required.

## D-484 — Keep native quality and command latency separate (T-510, T-501)

2026-12-15. Compare fresh sessions on one build and one explicit task, with an independently checked solution. Preserve missing results and separate repeat attempts. Scope Windows command syntax guidance to the built-in Windows shell. Distinguish a command deadline from cancellation and block immediate identical replays after a timeout. Preserve the configured task budget. A follow-up to a running command is a separate action that cannot consume the next shell result. Only count unexpected fixture entries by category. Never use a passing functional score to waive the workspace integrity check. See the [native comparison](reports/2026-12-15-t510-five.md).

## D-485 — Show uncertainty in interrupted trial metrics (T-494)

2026-12-15. A model request can start and generate for minutes without returning final usage. Keep the measured steps, tokens and durations on failure, including an empty CLI response when the monitor has observations. Show incomplete accounting in the history view after a timeout or cancellation. Do not synthesize tokens from elapsed time or regrade a late answer. Report which part of a BFCL comparison failed without exposing expected values or changing points.

## D-486 — Allow one initial presence interval before reporting loss (T-498)

2026-12-15. At supervisor startup only, allow one presence interval plus one ordinary network tick for the first roster with a known peer age. Until then a cached computer without an age is ambiguous. A known stale age ends the wait just like a fresh age. Later empty snapshots receive no additional wait. This applies only to the coordinator's contact notices. Keep existing readiness, outbox, broker errors and planned-restart deadlines unchanged. See the [timing and recovery checks](reports/2026-12-15-t510-night.md).

## D-487 — Optional tool step budget for ordinary Kotel chats (T-510)

Do not stop ordinary Kotel work at the former default of 50 model turns. A blank step field means no fixed turn limit. Persist whether the user explicitly configured the field so a new choice of 50 remains enforceable. Older stores cannot distinguish a typed 50 from the previous automatic value. Treat both as the former default. Preserve other positive limits, including 1,000, and other non-default preset limits. Keep the existing messenger and benchmark budgets, cancellation, command deadlines and repeated-call checks. External harnesses govern their own turn loops.

Report the effective budget and current invocation's model turns separately from cumulative session calls. A compaction or tool-free closing summary consumes tokens without adding an ordinary turn. Old telemetry without a turn count gives no evidence about the limit. An explicit limit can be restored by saving the value in launch settings.

## D-488 — Separate command input from the shell and compare complete results (T-510)

An authorized command can receive literal standard input without interpolating a script into shell syntax. It remains subject to the same execution policy and timeout as other commands. Mark this in the command label without copying input into that label. Keep the input in check identity. Matching command prefixes do not establish a loop. Three different turns with the same complete nonempty command result can trigger a single reminder to verify what remains. The reminder cannot decide the score or terminate the task. Exclude benchmark runs.

## D-489 — Count reported usage on interrupted responses (T-494)

A parsed usage record can survive an invalid or missing finish marker. Record only the reported usage as an interrupted request. Discard the unfinished message and pending tool calls. Do not infer context occupancy from the incomplete response, add a success event or infer token totals from elapsed time. A stream interrupted before it reports usage can still leave a partial total.

## D-490 — Classify malformed BFCL files without storing their contents (T-494)

Only inspect the syntax reason after strict validation has already rejected the file. Keep the grade and failure status. Persist a bounded category or a one-based byte offset. Exclude submitted text and parser messages. A short file cannot establish the cause of truncation. Retain the old generic history label. On a provider error, surface potentially partial usage and preserve the counts that did arrive.

## D-491 — Suspend remote cloud sign-in reuse (T-506, T-507)

The owner chose a reversible, closed-by-default policy. Keep the protocols for future provider-specific review. Hide permissions, ignore previous grants, omit coordinator offers, reject new routes and check again at launch and at the host. Also disable the cloud-only Team assignment path, including on matching projects. A personal computer can still execute an entire task in its own folder with its own CLI. Local inference remains independent.

## D-492 — Page finished tasks per sidebar group (T-511)

Show ten finished tasks at a time. Keep active, waiting and selected tasks visible. Offer a confirmed group archive for at least three editable finished tasks. Stop the batch on uncertain delivery.

## D-493 — Separate project worker from inference source (T-512)

Offer task-only selectors from the worker's own fresh model inventory and installed harnesses. Resolve them again at task creation. Do not save a profile just to browse or run a network choice. Never silently reroute a stale choice. An additional source must have a usable model, including a permitted automatic load. Keep the project worker's own CLIs and local models together.

## D-494 — Count all outstanding model requests (T-498)

Account for requests from enqueue through dispatch and response delivery under the same per-host, per-endpoint bound. Keep control calls independent. A short-lived shared HTTP connection reduced simulated setup times, but a disconnect between turns could lose the following request. Keep the current fresh connections and never replay a possibly delivered generation. [Evidence](reports/2026-12-15-t510-verification.md).

## D-495 — Fit shared task previews into the existing wire limit (T-498)

The 50-row page and character limits do not bound JSON bytes. Measure the encoded snapshot before submission. When it would exceed 256 KiB, shrink long report previews on a copy until the whole page fits. Reject a page whose required fields alone exceed the limit. Never remove tasks or change stored reports. The oversized fixture reproduced HTTP 400. The historical remote failure has no saved triggering body.

## D-496 — Identify an unfinished model stream at the benchmark deadline (T-494)

When the last external request delivered output deltas and its stream was cut short at the trial deadline, record that fact in the missing-file diagnostic. Keep no partial text, reasoning or tool arguments. Headers alone, an earlier lost connection, a finished answer followed by a stalled tool, manual cancellation and a file already on disk do not qualify. Preserve reported usage, the trial deadline, the score and the existing history format. This observation does not measure token counts or establish why the stream failed to finish.

## D-497 — Verify contact after transport loss during a presence report (T-498)

A reset or a truncated success body can lose a presence reply while other traffic continues. Use the same bounded authenticated contact check as a lost connection before headers. Never repeat the report, publish partial data or advance a roster timestamp. Invalid JSON, input limits, rejected credentials and a failed trust check do not establish contact. An inbox read error is a separate event.

## D-498 — Reopen the upgraded profile from both verified packages (T-502)

Run the previous signed program on the disposable upgraded profile and then return to the candidate. Check identity, event history, queue and the edited window preferences without restoring a database snapshot. Apply the check to the modern profile format and same-source signed CI fixtures. Preserve the historical forward bridge for older versions. This is a compatibility test only. It installs no recovery service and grants no remote downgrade permission.

## D-499 — Distinguish an unclosed CLI pipe from an unreadable event stream (T-510)

A completed model call or even a final CLI event does not establish a clean exit. If the program exits while a child retains an output stream past the wait deadline, report the stream timeout separately. Keep known protocol errors and numeric exit codes. Emit fixed descriptions for other read and wait failures, with no raw process errors or tool output. Keep the failure, usage, isolation and retry policy intact.

## D-500 — Show the command in a direct owner's task (T-493)

Use the bounded progress text for an external shell command in direct owner chats, including the originating computer in My Network. Keep D-427 normalized descriptions for compatibility. Suppress previews for recognized credential patterns, opaque commands and oversized input. Exclude raw tool objects, separate stdin, edits, stderr and output. Do not send detailed previews to Team, coordinator tasks or shared chat. The owner should treat task history as private, as with built-in commands. Pattern checks cannot identify every secret in arbitrary code.

Use the same command labels and highlighting as cloud tools. Keep per-action measurements on hover and show the runner version in Steps. Preserve the live timer once. Older workers provide only the stored command summary.

## D-501 — Bound the lifetime of the Mac window bridge (T-513)

2026-12-16. The native Mac shell starts a small guard that holds one lock per user and app channel. Only its own unreaped child runs the private desktop server. The guard watches the app pipe and parent independently of the bridge runtime. EOF and parent loss close the bridge pipe. Only an explicit Quit byte reaches the client shutdown path. Allow 2 seconds to detach or 35 seconds for Quit, then a second after TERM before killing a stuck bridge. Never signal a process group, a recorded PID from another launch, a task or the independent background client. A competing guard waits up to five seconds and otherwise refuses to start a second bridge. Existing unguarded processes require separate diagnosis.

## D-502 — Index agent counters and peer routes in single-file queues (T-513)

2026-12-16. Add four indexes after older queues gain the routing columns. Scope agent counts and latest completion by computer, provider and state. Use a separate creation-time range for daily totals, leaving frequently updated usage fields out of both indexes. Include broker and peer when looking up each computer so an unchanged binding can be checked without reading task bodies. Keep the same presence cadence, inbox transactions and split-store routing. [Fixed-load measurements](reports/2026-12-16-t513-window.md) include the additional cost of writing task states.

## D-503 — Give each external CLI a private adapter and per-run decoder (T-515)

2026-12-16. Keep one external process lifecycle in the worker. The registered adapter owns the CLI invocation, submission syntax, private event schema, tool conventions and completion evidence. Installation reads its package requirements from the same registration. Share access checks, conversation history, bounded stream reading, child supervision, telemetry and reporting. Keep broker capability checks independent. The CLI owns its own model loop. Do not treat provider text as process completion. See [adapter checks](reports/2026-12-16-t515-adapters.md).

## D-504 — Resolve file model engines before offering tasks (T-516)

2026-12-16. A saved engine name alone does not establish availability. The model host resolves the same executable used for loading and advertises only configured choices. Keep incomplete file models editable in Settings. API endpoints use their own server. A first local task can establish a binding at send time without a previously configured provider. Preserve explicit pauses and sharing restrictions.

## D-505 — Distinguish task delivery from progress (T-510)

2026-12-16. Ask for the complete result in the terminal reply. Preserve an explicit current assistant answer. If that turn has no text, an accepted report supplies the answer. Never fill it from a prior progress note, rejected report or raw tool output. Keep optional report fields and attachments intact. An external adapter respects explicit message phases and still requires its own completion evidence. See [delivery checks](reports/2026-12-16-t510-delivery.md).

## D-506 — Verify repeated text at the adapter boundary (T-510, T-515)

2026-12-16. Keep model bytes and tool calls intact. Only the affected CLI and engine combination opts in to a per-request observer of streamed public text. The observer may verify a bounded prefix duplication from the CLI's own confirmed answer against a digest of the complete model reply. Discard the correction on every new request. Skip attachments, failed or incomplete runs, tool turns and benchmarks. Keep ordinary result-only replies concise without substituting command output. [Evidence](reports/2026-12-16-t510-delivery.md#repeated-prefix-in-qwen-code-0300).

## D-507 — Keep execution and delivery evidence separate (T-493, T-494, T-510)

2026-12-16. A command may succeed before the runner fails to confirm its final answer. Keep the command outcome intact and mark finalization separately. When inherited output exceeds the existing wait limit, preserve failure and identify only observed stream interruptions and confirmed group activity. Never infer handle ownership. For paired HTTP 502 errors distinguish transport from upstream only using recognized loopback markers and preserve the lookup stage. Do not copy server text, retry a request or change a task reservation based on these diagnostics.

## D-508 — Bound remote wall time by local observations (T-493)

2026-12-16. Retain the original executor timestamp. For a first launch outside the interval from creation to receipt, use the receipt for display when it is within the task lifetime. Leave an impossible start unknown. Keep worker-reported active time independent of these clocks.

## D-509 — Bound output drain by adapter and require EOF (T-510, T-515)

2026-12-16. After two Windows runs with a complete reply and open output after exit, allow a bounded eight-second drain in the affected execution adapter only. Keep launch checks and other adapters on the common limit. Cancellation can close the client's readers without signalling an unverified child. Never promote a forced close to success. Only adapter-approved process labels may accompany the group observation.

## D-510 — Recover one model connection before HTTP delivery (T-494, T-498)

2026-12-16. A paired inference attempt ended at TLS EOF before the transport acquired a connection. For personal model discovery and chat completions only, allow one more pinned connection after 200 ms if the handshake and request both report EOF, no connection was acquired, no response exists, the caller is still waiting and membership is unchanged. Keep D-494, the original deadline and the existing admission limits. Never repeat a generation with uncertain delivery. Leave team traffic, host polls and control requests unchanged. [Evidence](reports/2026-12-16-t510-streams.md#connection-closure-before-http).

## D-511 — Refresh workspace observations after a command (T-510)

2026-12-16. A shell command can create or modify files even when it fails. After execution or a command timeout, reset only the repeat counts for file reads, directory listings and text searches. Retain the separate command counts, timeout blocks and verification requirements. Avoid claims about unchanged files based solely on the absence of a harness edit.

## D-512 — Reuse the supplied task brief in the built-in loop (T-510)

2026-12-16. When the initial message already includes the result of reading the task, tell the model it can proceed. Keep the tool available for missing information and later owner notes. Whitespace alone is an absent brief and takes the existing initial read path. Preserve the normal owner chat extraction and external CLI inputs. [Verification](reports/2026-12-16-t510-streams.md#supplied-task-instructions).

## D-513 — Recover a reset before a model receives a request (T-498, T-510)

2026-12-16. Two paired trials lost a connection during the initial TLS handshake. D-510 missed a reset on the chat endpoint and an early close on the responses endpoint. Extend the existing single reconnect to connection resets and the exact responses route. Require matching evidence of closure during TLS and a transport failure, without acquiring an HTTP connection or receiving a response. Preserve the original deadline, membership check, certificate pin and body requirement. After uncertain delivery, do not replay. [Checks](reports/2026-12-16-t510-streams.md#connection-reset-before-delivery).

## D-514 — Changing the command timeout does not make a new operation (T-510)

2026-12-16. A command can change the workspace before a timeout. Within the current loop, compare the decoded command and literal standard input against timed-out commands even when the model changes the requested wait. Preserve ordinary duplicate counters, scan identities and the existing reset after an explicit edit. Allow a different script over the same shell. Keep the actual timeout and partial output in the result. This cannot detect an expensive rewrite of the same algorithm. [Regression and limits](reports/2026-12-16-t510-streams.md#repeated-command-after-timeout).

## D-515 — Give a recovery suggestion after adjacent failed command turns (T-510)

2026-12-16. The built-in loop suggests checking the smallest failing case against the task after two adjacent model turns with positive command exit codes. Count multiple calls in one turn once. Clear the failure state on success, interruption, unknown exit or a successful file edit. Leave raw events, command outcomes, D-474 review, the benchmark path and the step budget intact. No automatic retries. [Paired checks](reports/2026-12-16-t510-checks.md#recovery-after-two-failed-command-turns).

## D-516 — Check optional report fields before reaching the sink (T-510)

2026-12-16. A correct repair missed strict delivery when a tests summary exceeded the existing 500-character limit. Use the same metadata limits and validation in the local report tool and the core composer. Expose the limits in both tool schemas. Reject invalid drafts with a field error so the model can revise them. Preserve complete text, path handling, attachment checks and the single delivery boundary. Never resend after an uncertain outcome.

## D-517 — Warn before a repeated command error stops the run (T-510)

2026-12-16. A correct implementation lost its report after three matching failures of an auxiliary check. Share the existing count of identical tool errors across turns with the built-in runner's feedback. After at least two matching turns, warn one turn before the cutoff if a command returned a known positive exit code and no higher-priority reminder applies. Preserve the actual tool evidence, review, stop threshold, step budget and benchmark behavior. [Paired checks and limitations](reports/2026-12-16-t510-diagnostics.md).

## D-518 — Require an unambiguous successful shell check for review evidence (T-510)

2026-12-16. A later successful shell operation can hide a failed project check. For the built-in advisory review, recognize simple commands and unquoted success chains conservatively. Quoted examples do not count as separate commands. Uncertain compound results leave the existing bounded reminder available. Preserve recorded exits, raw output, failure identities, command permissions and execution limits. No automatic replay. [Checks and trade-offs](reports/2026-12-16-t510-mixed-checks.md).

## D-519 — Keep command timeouts and bound navigation waits in window tests (T-510, T-505)

2026-12-16. [Fresh trials](reports/2026-12-16-t510-command-budgets.md) showed that requiring a timeout field did not consistently bound short checks. Stronger recovery hints lost exact deliveries. Keep the command defaults and retain the rule against automatic retries after uncertain outcomes. In window tests, pause timers before draining API calls for a reload or origin change. Share that guard across the composer and task metadata fixtures. Fail on a stalled request and preserve page errors.

## D-520 — Reassess after a command recovers and preserve uncertainty in review (T-510)

2026-12-16. [Paired trials](reports/2026-12-16-t510-recovery-delivery.md) support a conditional reminder after a timeout once a later worker turn returns usable output with a known zero exit. Ask the worker to check remaining requirements and respect answer-only requests. Never infer the requested format from keywords, remove report fields or mark the task complete. Preserve raw command evidence. Treat timed-out verification after an edit as unresolved within the existing bounded review, separately from known failures. A different successful command cannot confirm the earlier result. Keep the duplicate guard, review limits and access controls intact.

## D-521 — Keep duplicate warnings separate from tool results (T-510)

2026-12-16. A second identical call appended advice to the output used for comparison and journaling. This changed the identity of repeated failures. Keep the reminder in model feedback only. Leave the existing call and failure cutoffs, per-turn counting, review and authorization intact. [Reproduction and checks](reports/2026-12-16-t510-worker-input.md#two-fixes).

## D-522 — Preserve operators in the local task brief (T-510)

2026-12-16. Model-facing task briefs are JSON text, including the results of explicit refreshes. Encode them without HTML escapes so comparisons, masks and conjunctions remain legible. Keep normal JSON string escaping, single-line framing, task receipt checks and web encoding unchanged. [Controlled probes and project trials](reports/2026-12-16-t510-worker-input.md#isolating-the-task-representation).

## D-523 — Skip plugin synchronization in the disposable local CLI profile (T-510)

2026-12-16. The isolated Responses CLI starts with an empty home on every invocation. Its default plugin synchronization can launch repository downloads that outlive the CLI and race cleanup. Disable plugins in that adapter's ephemeral invocation only. Leave installed CLI settings, cloud launches, workspace restrictions, shell access and other adapters unchanged. Do not signal leftover processes or extend task completion waits. [Isolation checks](reports/2026-12-16-t510-disposition.md#disposable-cli-profile).

## D-524 — Remind a worker once when its direct answer cannot reach the coordinator (T-510)

2026-12-16. After ordinary review, a nonempty plain reply from a built-in coordinator worker has no delivery disposition. Allow one reminder inside the current step budget before any attempted report or question. The model still chooses a tool and supplies all fields. Never turn an earlier message into a report, prompt for resubmission after an attempted delivery or weaken receipt and exit verification. Owner chats, benchmarks, messenger-only runs and external harnesses keep their current behavior. [Reproduction and verification](reports/2026-12-16-t510-disposition.md#direct-answers-and-coordinator-delivery).

## D-525 — Allow an explicit text-only report after verification (T-510)

2026-12-16. Offer built-in coordinator workers a separate `report_answer` tool with a single required text field. Retain that choice in model history during review. Reject extra fields before submission and use the same validation, receipt and terminal handling as `report`. Leave ordinary reports available for requested details, evidence and attachments. The model must choose what to submit after verification. Never strip fields, replay a submission or send a draft automatically. [Trials](reports/2026-12-16-t510-exact-replies.md) show gains in format compliance and unresolved latency.

## D-526 — Prompt a worker to isolate contradictory checks (T-510)

2026-12-16. When a POSIX worker runs inline Python followed by a test and receives a standard-input traceback with a zero shell exit, offer one reminder between edits. Ask for independent verification of the first failing example and preserve the requested report format. Do not infer a command failure from text, alter the raw journal or grant test credit. Other progress reminders take priority. [Acceptance](reports/2026-12-16-t510-conflicting-checks.md) supports the narrow recovery case. The end-to-end runs still show unresolved speed and correctness issues.

## D-527 — Keep verification advice unchanged after controlled counterexamples (T-510)

2026-12-16. [Counterexample study](reports/2026-12-16-t510-counterexamples.md). Neither an extra request for a reference implementation nor a replacement recovery reminder consistently improved speed and quality. Record test intervention separately from final file correctness. Compare speed on shared unaided passes and retain costs for all attempts.

## D-528 — Track request duration and the reported reasoning subset (T-510)

2026-12-17. [Request cost study](reports/2026-12-17-t510-request-cost.md). Record elapsed request milliseconds and the reported reasoning token subset on metered built-in and external requests. Keep output totals, context occupancy and accounting unchanged. Omit unavailable counts. Add no new display text or private reasoning content. Paired tests use current snapshots with the user's effort selection. Older synthetic snapshots can silently select a different default.

## D-529 — Check surviving members after a short-lived shell exits (T-510)

2026-12-17. [Timeout reproduction](reports/2026-12-17-t510-child-timeout.md). A cancelled Unix shell can leave a child running after a group termination signal. Record witnesses alongside the verified leader before termination. Only force the remaining group after the existing grace period if the leader is gone and all visible members still match known identities on the same boot. Skip this fallback for ambiguous evidence. Keep task reservations, supervisor stop proofs, Windows jobs and ordinary successful commands unchanged.

## D-530 — Separate built-in reply instructions from CLI defaults (T-510)

2026-12-17. [Worker format trials](reports/2026-12-17-t510-worker-format.md). A built-in worker with a coordinator sink uses its own reporting instructions and the shared project rules. Use the text-only tool for verified exact answers, preserve ordinary reports with files and checks, and disclose unresolved failures. Keep the generic CLI protocol, owner chat, exercises, permissions, review and uncertainty handling unchanged. The independent calculation prompt remains experimental.

## D-531 — Bound TLS reuse for paired model inference (T-510)

2026-12-17. [Replay and mixed traffic](reports/2026-12-17-t510-model-connections.md). Reuse only an explicitly requested paired inference channel after successful authorization and a successful host response status. Limit retained connections to one per source and four per server. Retire the member transport on change or close. Preserve certificate pinning, per-request checks, listener limits, single-use team and control traffic, and D-510/D-513 recovery boundaries. No automatic replay of uncertain deliveries. Keep the interruption reminder experimental.

## D-532 — Block literal shell replays after unknown exits (T-510)

2026-12-17. [Interrupted checks](reports/2026-12-17-t510-interrupted-checks.md). The built-in worker remembers an unknown exit separately from a deadline. Changing only the requested wait cannot justify repeating partial side effects. Retain existing review criteria and step budgets. Leave synthetic workload advice and ordinary message reuse experimental.

## D-533 — Keep coordinator delivery consistent after verification (T-510)

2026-12-17. [Recovery checks](reports/2026-12-17-t510-recovery-delivery.md). Gate reminders on the actual availability of the text-only tool. Keep exact answers and detailed reports distinct after a draft, a verification request or recovery from a timeout. Preserve failure disclosure, step budgets and the existing ban on retrying uncertain delivery.

## D-534 — Warn at the first unknown shell exit (T-510)

2026-12-17. [Interrupted verification](reports/2026-12-17-t510-interrupted-verification.md). Give the worker immediate guidance to inspect partial effects, avoid repackaging the same workload and limit any different check. Use structured command evidence only. Preserve the raw result, current budget warning and literal replay guard. Retain the general computation and consecutive failure instructions.

## D-535 — Keep standalone exit prints inside the replay guard (T-510)

2026-12-17. [Checks and measurements](reports/2026-12-17-t510-buffered-delivery.md). For blocked POSIX commands, match one exact trailing status print. Preserve standard input and treat the command result as the only evidence of exit.

## D-536 — Commit already buffered plain worker text in small groups (T-510)

2026-12-17. [Checks and measurements](reports/2026-12-17-t510-buffered-delivery.md). Store at most 16 consecutive plain messages before another read could block. Preserve individual feed rows, visibility limits and delivery records. Keep process verification independent.

## D-537 — Reuse the paired inference transport for accepted mailbox sends (T-510)

2026-12-17. [Checks and measurements](reports/2026-12-17-t510-buffered-delivery.md). Require bilateral opt-in and complete acceptance. Recheck the caller on each request and share the existing retention limits. Keep receipt deadlines off streaming inference.

## D-538 — Explain suppressed command previews without exposing their contents (T-493, T-510)

2026-12-17. [Windows checks](reports/2026-12-17-t510-command-previews.md). Use a fixed marker when owner preview filtering withholds a command. Preserve neutral summaries for missing data. A normalized Python inline target may identify the mode but carries no code.

## D-539 — Measure reply model text with the reply font (T-505)

2026-12-17. The reply footer uses the chat font. Apply its measured cap-height correction to the model label alone. The enhanced select must not inherit a second correction from the system control font. Keep the button, arrow and action icons centered. Exercise both the usual layout and a different inherited text offset with the same half-pixel tolerance.

## D-540 — Keep the transport reason on the loopback model route (T-498, T-510)

2026-12-17. A paired request failed before the gateway received a response. The stored failure identified the stage but lost the reason. On a transport 502 the loopback proxy can now mark interruption, timeout, cancellation, network change or a failed server identity check. Ignore origin headers and response bodies when choosing the diagnostic. Use the existing generic message for unknown or absent codes. Do not infer a reason for earlier failures or repeat an uncertain request.

## D-541 — Constrain diagnostics and use the corrected Windows path conversion (T-518)

2026-12-17. Use only fixed marker prefixes between error stream writes. Check the executable token before extracting its basename so that a hidden command cannot reappear through a URL or assignment. Keep the model row, hint and preview check on the same resolved option without selecting another computer on hover.

The corrected system library requires Go 1.25.0 to compile. Raise the pinned compatibility jobs with it, retaining both minimum and stable checks. Installed users do not need a toolchain. See the [release audit](reports/2026-12-17-t518-release-audit.md).

## D-542 — Route Dust Research v1 to a single Sand3D request (T-519)

2026-12-17. A general agent request returned a stop token with no visible answer. The same loaded model produced a program with its documented generation format. Match the technical model ID, including common weight suffixes, independently of editable labels. Keep the existing task computer, model host and transport. No additional harness installation is needed.

For text tasks the built-in worker binds the session, checks journal recovery and reads the current authorized description. It sends only the fixed system message and one Sand3D generation request. Continuations describe a new object in full. Project instructions, previous code, tool schemas and reasoning settings stay out of the request. Explicit external routes cannot silently switch harness. The settings probe uses a cube description and makes no tool-support claim.

Return code to the owner or report it to the coordinator as text. Never interpret it as a tool call or execute it. Image inputs and rendering are separate work. The specialized mode does not change the agent benchmark protocol.

## D-543 — Treat Dust photo references as one independent generation (T-519)

2026-12-17. Follow the [Dust input format](https://huggingface.co/Sandflow/dust-research-v1-9b#inputs). Each request has either a full description or one to four ordered photos of the same object. The limit applies to views per request. The composer prepares white-backed JPEG copies within the existing task transport budget. It keeps originals on the sending device and blocks captions. The worker validates current attachments, excludes earlier turns and puts image data only in the inference payload. Existing task attachment storage rules still apply.

At managed llama.cpp startup, look beside matching Dust weights for a nonempty projector of the same release and parameter count. Prefer BF16 then Q8_0. Explicit projector options take precedence. Never download files, restart an active server or retry a rejected image as text automatically. Photo support requires a compatible projector loaded on the model host.

## D-544 — Keep cloud usage, context and account windows independent (T-480)

2026-12-17. Count the terminal usage for the bound conversation once. Cache reads are part of input and reasoning is part of output. A total over the whole turn does not establish the occupancy of the last context window. Compute completed-turn speed only from reported output and elapsed time.

Read account windows through a verified launcher with a known quota command. Store only recognized group and period identifiers, usage percentages and reset times. Discard a delayed reading if the registered CLI, environment, profile or enabled state changed. One exhausted model family cannot establish an account-wide block. Missing and expired readings must remain distinguishable from a measured zero.

## D-545 — Count duplicate commands by effective arguments and feedback turns (T-510)

2026-12-17. Compare the command and its literal standard input. Changing a timeout or supplying unused fields does not change the work. Keep the stronger interrupted-command rule separate. Block every redundant execution, pair each result with its call, and count at most one strike until the model can see the feedback. The existing terminal, review and verification requirements remain in force.

## D-546 — Require a native tool for managed file submissions (T-494)

2026-12-17. In the built-in runner, a writable dataset exercise requires a file. Request a tool call on the managed llama.cpp path with native tools. Keep both reading and writing available so the model can read supplied input first. A valid submission still requires a successful write and independent grading. Keep the existing reminder if an endpoint returns prose. Leave ordinary chat, read-only work, external harnesses, text tools, endpoint checks, proxies and other engines unchanged.

## D-547 — Preserve verification and loop evidence on unchanged writes (T-510)

2026-12-18. Compare proposed bytes with the current regular file during ordinary writes. A match succeeds without changing the file or resetting evidence of a timed-out command, failed check or repeated operation. Use the normalized path and literal contents as the write identity. Retain normal writes for new or changed files and the separate dataset submission contract. A cached previous write cannot establish the current file contents.

## D-548 — Scope launch settings to a saved model (T-505)

2026-12-18. Open launch settings from the model gear and keep the model fixed while editing its harness options. A shared network model has a gear for its local binding, including a saved binding when offline. Sort harness names in settings independently of the model order and select the built-in harness explicitly on open.

## D-549 — Offer a transfer only for a newer cached package (T-497)

2026-12-18. Look at verified local packages when the computer menu opens and recheck against current peer state before queuing a request. The running sender and the published release may differ from the cached packages. Peer reports do not include the target platform. The receiver selects its platform and verifies the signed build before fetching any bytes. Keep release discovery independent. Use the muted download glyph for availability and progress, retaining progress text and cancellation.

## D-550 — Keep parallel tool results attached to their requests (T-510)

2026-12-18. The local activity reader owns progress decoding for a single command. Match a numbered result by model step, tool kind and ordinal even when the request has yet to appear. Keep unmatched confirmations visible in truncated history. Ignore a second confirmation of the same numbered slot. For unnumbered results retain the first unconfirmed position for compatibility. The shared transcript renders normalized rows and the worker protocol stays unchanged.

## D-551 — Resolve draft models against their source inventory (T-505)

2026-12-18. Once the local settings inventory is available, a new draft can use a saved selector only if both its binding and endpoint still exist. A stale worker list must not add an option for a removed model. A disabled saved pair still reserves its place, preventing an implicit binding for the same endpoint and harness. Keep legacy selectors on peers that do not advertise details. The window owns temporary IDs and persistence. Catalog ordering, availability and default selection live in `model-catalog.js`.

## D-552 — Budget the full hosted window check (T-264)

2026-12-18. Allow 35 minutes for the existing window job. On draft #409 the first browser took 8 min 24 s and the second had run for 10 min 18 s when the runner started the last three checks. The job stopped at its 20-minute deadline. System packages alone have taken 9.5 minutes. Keep the same job name, native frame check, both browser engines, individual timeouts and failure handling.

## D-553 — Require executor support for remote Sand3D starts (T-519, T-520)

2026-12-18. A legacy executor could handle photo generation as an ordinary tool task and lose the references. A new owner request checks the selected local model and the project computer's advertised generation capability. Use a distinct start kind so an executor downgrade cannot reinterpret a queued request. The model server can be on a different computer. When an older broker rejects the new capability, omit it while retaining unrelated readiness fields. Missing confirmation never authorizes automatic resubmission.

## D-554 — Select a worker model for a coordinator follow-up (T-521)

The coordinator can pass `model` to `continue_task` for the next turn of a saved conversation. The executor validates it against the original provider. The agent, computer, session and requested access stay fixed. Local tasks retain their model and harness. Omit the selection for a separate cloud agent host or a pinned OpenAI key host. A repeated operation must match the original text and selection. Finish a running turn before changing models.

## D-555 — Share the update progress icon across surfaces (T-522)

Retain D-565's moving arrow and stationary tray in lists and notifications. Use the same icon in the installation dialog until completion or failure. Keep it still under reduced motion. Preserve cancellation by hover or focus where supported.

## D-556 — Select the OpenAI API payer per task (T-524)

2026-12-18. Keep a personal API credential in the key owner's OS credential store. The local API switch controls use of the key. A separate switch in the key settings opts new outgoing tasks into sender billing on the owner's personal network. It defaults to off, including for earlier previews with per-device grants. The selected harness defaults to the built-in harness. The executor must support it. Team grants and subscription sharing remain closed.

With both switches on, route supported assignments through the sender, which must stay online. Send only the route reference and harness with the task. Check the network, executor, running task, model and current authorization on every request. With remote billing off, use the executor's enabled local key or its usual subscription. A manual start on that computer always uses its own settings. Pin the payer for an existing task. Reject incompatible executors and stale or revoked routes without silently switching accounts.

Discover text model IDs when the owner saves a new key. Check the stored credential before committing its reference. Use the API catalog only to check availability. Reuse configured Codex selectors, ordering, effort and labels. Mark the group once as Codex API. Keep unavailable choices disabled with an explanation. Advertise only usable configured selectors to coordinators. The owner's current settings authorize each request, including requests from peers with a cached catalog. A failed replacement must leave the previous credential and route in place.

## D-557 — Share model catalogs and select the source explicitly (T-524)

2026-12-18. Supersedes automatic billing selection in D-556 for the planned split. The owner wants to choose an agent or an API for each new task. Both use the same model editor and provider catalog with independent selections. Catalog entries describe known model and effort choices. Each API requires its own capability check. Enabling a key must leave agent starts alone. Keep existing sessions bound to their original source and reject unavailable routes without changing the payer.

Group project and computer settings together. Keep agents, models, harnesses and permissions together. Local files and engines belong in Local. The API keys tab has one list with an add action for custom URLs. Backspace clears the saved key mask in one step. Cancel preserves the credential. Save applies an explicit removal unless a replacement was entered. A service may accept requests without a key. Sender use is opt-in for selected outgoing tasks on the personal network. The executor does not receive a reusable key. Team sharing and remote subscription access remain closed. The window-only implementation precedes persistence and dispatch.

## D-558 — Confirm a personal OpenAI key copy on the sending desktop (T-524)

Ordinary remote API use still leaves the key on the sender. The separate coordinator operation takes only a paired destination and requires confirmation in the sender's desktop window. Only this explicit operation may store a reusable copy. Bind the sealed transfer to both peers, the personal network and a single-use challenge. Refuse an existing destination key and changes during approval. The personal broker remains trusted for peer identity. Team cannot request or receive a copy. A copied key is independent and must be revoked separately.

## D-559 — Keep personal project tools separate from hosted model requests (T-524)

A personal agent host runs a single native CLI session and gives it a task-scoped MCP channel to the project computer. The project side checks file and command access. Both ends require compatible capabilities. The old per-step decision proxy remains closed. A signed-in agent may be used by its owner's paired computers by default. Team has no subscription executor or agent host. Never turn an unsupported choice into a different provider, payer or machine.

## D-560 — Run network models from a project computer without a local model (T-524)

Derive built-in harness choices from the current shared inventory even on a clean project computer. Rebuild the selector at admission. Reject stale, private, manually unloaded and paused routes. Do not persist a local registration by browsing. Earlier clients without an advertised route may show available personal inventory as disabled.

## D-561 — Separate personal defaults from team permissions (T-524)

Paired computers use managed models without a per-model visibility choice. Logs are redacted and checked against personal membership. Task acceptance and network full access default on, subject to agent policy, explicit restrictions and the per-task standard setting. A restricted task can still write in the project. Only advertise a known default access mode. Preserve old protocol overrides for compatibility.

Team grants start off and are bound to the current membership. Separate local models from compatible URL connections already marked for team use. The team API permission never enables the built-in OpenAI payer, subscription sharing, another peer's endpoint or credential export. Recheck scope at execution. A team assignment requiring the recipient to authorize a local run is a possible future design, not an available subscription route.

## D-562 — Team project access is independent of model access (T-524)

A project computer announces matching names by device-scoped hash and applies its own team policy. Ask on each run by default. Deny removes the offer. Allow admits requests from current team members. Changing the policy clears outstanding grants. Authenticate the requesting network and device on each operation, check the project folder and sequence number, and expire idle grants. The sender runs its own supported native agent. Only project file listing, reading, writing and exact edits cross the gateway. No team shell, attachments, full access, legacy executor grants or access to the receiver’s signed-in agents. Local model and eligible API model sharing retain separate switches.

The source selector groups choices by the computer providing inference or the API connection. Display the project computer separately when it differs. An enabled API connection with remote use disabled remains visible but unavailable for a personal remote project. Never enable billing merely by browsing the picker.

## D-563 — Choose the personal key host for each OpenAI API task (T-524)

The old remote billing switch predates a separate API entry. Remove it from both settings editors. Enabling a key lists it on the personal network. Codex keeps the signed-in CLI and its own model choices. Only an explicit OpenAI API task can charge the chosen host. A missing key, stale route or unsupported project worker cannot cause a change of account. An ordinary start never acquires a key implicitly. The sender, workspace and key host may be three different personal devices.

Keep the existing stored provider and request snapshots for running tasks. Pin the key host on each new paid task and compare it on operation retries. The key stays in the host's credential store. Check the sender's active assignment or request confirmation of the executing project's bound task on every remote turn. Reject Team projects and Team sources on this route. The explicit credential copy flow remains separate and requires confirmation. Older background clients cannot safely interpret the new choice.

## D-564 — Choose a default harness and override it per task (T-524) · command defaults superseded by D-618

Local models and OpenAI API connections use Kotel Harness until the owner chooses a different default. The composer can override the selection for one task. Coordinators use the named local agent or the optional OpenAI `harness` argument to `start_task`. The project computer must support the selected harness. The task records its choice independently of later settings changes. A retry with a conflicting explicit choice is rejected.

Keep the settings focused on the default and use project instructions. Preserve legacy agent settings and existing task snapshots. Standard interactive Kotel commands get 120 seconds unless a longer timeout is requested up front, up to 600 seconds. Explicit caps, parent deadlines, split runs and benchmark limits still apply. A timeout never triggers a replay.

## D-565 — Scope native agent permissions and restore download motion (T-525) · Antigravity version gate superseded by D-617

Noninteractive Codex can approve tools on the private task server only. Keep host tools disabled and enforce actual permission checks on the project worker. Antigravity 1.6.1 uses its embedded server to isolate per-task MCP settings. Keep earlier tested versions on their existing launch paths. Other versions still require explicit validation. Require a final reply even after progress messages.

A muted moving arrow distinguishes active transfers from available updates. Respect reduced motion and keep the cancel action accessible. The API roster labels the default harness in the same text column as the connection hint.

## D-566 — Recover paired agent exchanges before delivery (T-527)

Use the existing single reconnect for native turns and buffered agent replies only when TLS closed before the client acquired a connection. Keep the request deadline and recheck membership. Never replay an uncertain delivery, a live stream or a project action. Keep private proxy addresses out of task errors.

Publish changes to confirmed agent availability as soon as the authentication probes finish. Renewing an unchanged, valid entry needs no extra announcement.

Serialize each agent turn until its next expected tool result ID is recorded. Release the poll lock before sending the reply. A valid result can arrive before the broker acknowledges the previous delivery. Reject stale IDs and overlapping polls during the state transition.

## D-567 — Preserve evidence of an interrupted verification (T-529)

A shell that stopped without a confirmed exit code leaves a recognized check unresolved. Keep its advisory review pending across unrelated successes and unchanged writes. Reset on an actual edit. Match a literal final POSIX status print for replay protection and interrupted check recognition. Never infer a successful child exit from a wrapper or parse the printed text as proof. Preserve the raw command, input and evidence. Keep the review budget unchanged.

## D-568 — Keep installed and model identities consistent (T-531)

Keep the primary Mac profile with the installed production application. When that installation exists, an ordinary copy outside both Applications folders can activate it or offer to open it. Never silently fall back to the duplicate after a failed handoff. Keep dedicated previews separate and preserve the legacy name alias.

For OpenAI API discovery, filter the configured Codex selectors by the model IDs available at the key host. Preserve effort variants, explicit billing and the API harness selection. Keep executable local IDs scoped to their computer and supplement them with metadata from that computer only.

## D-569 — Respect the task's verification limits during self-review (T-534)

Ask for tests and diff review only where available and permitted. When the task rules preclude commands, use existing evidence to review the edit and boundary cases. Honor the requested final format on success. An observed failed check, a timeout or an unknown exit still calls for disclosure if unresolved. A reminder cannot certify a file, grant permissions or enforce a command ban. Keep the existing reminder budget and independent grading.

## D-570 — Check state transitions before finishing an edit (T-535)

When allowed and necessary, read the relevant existing code first. In the existing bounded review, derive the expected outcome separately from tracing the saved code. Check progress and partial work across branches. Respect the task's restrictions and keep the dedicated instructions for observed failures. An exact final reply does not certify the saved files.

Distinguish a finished reasoning-only response from an explicit token limit, empty response and interrupted stream. Keep the reported usage, discard partial output and never infer permission to retry. The private output-limit experiment does not set a product default.

## D-571 — Show the key host and request speed for OpenAI API tasks (T-537)

Use the saved API assignment to name the computer and the selected API model on the task row. Keep the project computer as the task's executor. For OpenAI API, divide the reported output count by the full request duration. Hidden reasoning and terminal tool arguments can arrive as part of the final usage report. Recalculate saved steps from their counts and recorded durations. Leave the rate unavailable when no request duration was recorded.

## D-572 — Report lost requested declarations as evidence (T-538)

When review is enabled, remember simple function declarations observed in a file whose names the user mentioned as calls. After a successful edit or overwrite, tell the worker if a matching declaration disappeared. The message is advisory because moving or renaming a function may be intentional. Keep the existing turn budget, tool restrictions and independent grading.

## D-573 — Reserve listener capacity for active requests (T-538)

Limit empty long polls across inbox, update and model handlers to half the existing listener budgets. Serve ready results immediately. Return a retryable capacity response for additional idle waits so existing clients back off. Preserve authentication, per-device checks and the hard connection limits.

## D-574 — Derive answer previews from validated submissions (T-538)

Use the verifier's parsed answer for benchmark history. Suppress ambiguous previews in older invalid records and omit private submissions. Preserve the observed timeout budget in peer summaries even when another attempt makes the final score unavailable.

## D-575 — Distinguish model discovery failures (T-538)

Use the discovery deadline's own cause to identify an expired NInfer model list request. Preserve parent cancellation and distinguish empty and ambiguous lists. Forward only known safe diagnostics through the paired worker. Do not retry or select an arbitrary model.

## D-576 — Preserve recent findings and counters through compaction (T-538)

Keep a UTF-8-safe beginning and end of an oversized generated summary, including when it becomes input to a later summary. Preserve the count of recorded compactions and issued reviews when a later turn fails. An interrupted delivery remains a failure even if offline grading finds correct files.

## D-577 — Leave model requests queued for a live host poll (T-538)

Check the polling context before dequeue under the hub lock, including the immediate path under load. Cancellation of a host poll does not cancel the caller's request. Do not retry an uncertain dispatch. See the [isolated queue test](reports/2026-12-20-t538-queues.md#cancelled-model-polls).

## D-578 — Separate check discovery from verification (T-538)

Keep the existing evidence for failed and interrupted commands. On success, listing tests, showing help or previewing a run cannot by itself satisfy the worker's request for a project check. A real check in the same successful chain still counts. Keep the existing review budget and task restrictions. See the [discovery regression](reports/2026-12-20-t538-review.md#check-discovery).

## D-579 — Preserve interruptions during model forwarding (T-538)

An upstream read error after response headers must terminate the stream as incomplete. Use the same behavior on the broker, team relay and loopback route. Stop reading an idle HTTP upload after its only caller disconnects and release the stream slot. A closed connection gives no permission to replay the request. See [stream interruption tests](reports/2026-12-20-t538-queues.md#stream-interruption-after-dispatch).

## D-580 — Keep open owner conversations available across paired computers (T-539)

Revise D-397 so the seven-day cutoff excludes open owner conversations from its scope. Keep the 50-card publication limit and give live work first priority. Continue to require the originating computer's published edit revision, matching completion time and confirmed result. A saved transcript alone grants no edit permission.

An authenticated retained status includes the archive and open flags at the task revision. Older senders can omit them. For those senders, an archived history entry can clear a stale open flag only for the same project, task, creation time, terminal state and finish time. A revisioned archive status takes precedence over history pages and transcript replays.

## D-581 — Keep Go test discovery out of review credit (T-538)

Extend D-578 to quoted flags, double dashes and the generated test binary's list flag. A forwarded argument after `-args` can still list tests. A literal `--` ends option parsing. An empty list filter and a disabled print-only flag allow execution. Keep this a bounded hint and preserve failure tracking. [Control module and comparison](reports/2026-12-20-t538-review.md#forwarded-test-flags).

## D-582 — Preserve requested acknowledgements during review (T-538)

On 2026-12-21, limit format reminders to explicit short owner requests matching the model's proposed reply. After corrective edits, preserve the owner's format when the work is complete. Competing replies require evidence for the actual outcome. Keep verification failures, limits and the model's final answer intact. The [matched drafts](reports/2026-12-21-t538-replies.md#matched-review-controls) expose false success when the reminder stresses a single answer without its prerequisites.

## D-583 — Check collection membership within the existing review (T-538)

On 2026-12-21, keep the general instructions after broader wording lost exact replies on correct files. For a single Python file up to 64 KiB, examine at most 64 candidate operations. When an append precedes removal or a filter of the same list, ask the model to trace the item across iterations. Pass only line numbers. Clear the hint on a command or replacement edit. Keep the check advisory because names can repeat across scopes. Preserve verification failures, reply conditions and the step limit. The [paired controls](reports/2026-12-21-t538-logic.md#retained-items-and-repeated-admission) justify further testing. They do not establish an overall speed gain.

## D-584 — Focus the existing review on one state transition (T-538)

Use the existing single-file reminder for simple Python sequence prefixes and queue operations. Ask whether a position is relative or absolute. With an explicit acknowledgement, ask for a minimal correction only on evidence, in place of another generic trace. Preserve test and diff obligations, failed-check precedence, conditional replies and the model's authority over its edits. A pattern match never proves a defect. The [matched comparison](reports/2026-12-22-t538-transitions.md#matched-drafts) showed intermittent misses, and requiring evidence per expression lost an exact reply on a correct file.

## D-585 — Report possible invalid state operations during existing review (T-538)

Prefer a nearby indexed write to a simple Python tuple over a possible cache miss on a stored None. Supply line numbers and a bounded question inside the existing reminder. Keep failed checks, reply constraints and the single-file limit intact. The worker decides whether the path is reachable. These patterns cannot establish correctness or justify executing the file. Drop the pilot queue wording after a [working scheduler regressed](reports/2026-12-22-t538-sequence.md#matched-reviews). Track full task delivery and expanded tie cases separately.

## D-586 — Prefer a demonstrated failure before changing a saved draft (T-538)

Use existing single-file review to check independent alternatives, downstream tuple reads and guarded queue progress. Prefer a small edit when a concrete failing case is known. Reuse visible evidence and repeat explicit delivery constraints after a successful read. Keep permissions, budgets and interrupted-check handling unchanged. The [matched trials](reports/2026-12-22-t538-focus.md#previous-vs-final) preserved working behavior but took longer. These advisory checks do not guarantee repair. Track initial reasoning separately from verification.

## D-587 — Reuse a visible write only after a complete matching read (T-538)

Ask for necessary and permitted file evidence before planning. During review, do the actual local read. A recent visible successful single write with the same path and exact bytes can stand in for repeated content above 512 bytes through 64 KiB. Preserve normal handling for other reads. Ask about dependent alternatives and stalled clocks within the existing verification budget. Require a concrete reason for a correction. The [matched reviews](reports/2026-12-22-t538-readback.md#matched-reviews) cannot establish a general speed gain or guarantee detection. Continue checking both successful code and exact replies.

## D-588 — Trace the first transition and matching score branches (T-538)

Ask a bounded question in the existing Python review when a forward loop reads its current row after skipping the initial row, a returned prefix may include the starting position or several branches can commit on the same score. Keep higher-priority checks, the review budget and the model's authority to leave the file alone. The [matched reviews](reports/2026-12-22-t538-boundary.md#same-saved-drafts) include a required prefix control. Pattern matches supply locations only and cannot establish correctness.

## D-589 — Ask about ties before committing a flag (T-538)

Limit the experimental question to competing score checks with opposite assignments to the same flag and a nearby break in a candidate loop. Reuse the review turn, preserve failed-check evidence and require a concrete counterexample before editing. The [matched reviews](reports/2026-12-22-t538-ties.md#matched-reviews) show that the broader question can exhaust the deadline and the narrower one still misses a real error. Do not treat either pattern as proof or automatically rewrite a working file.

## D-590 — Review terminal validity before positions (T-538)

A correct position can belong to an invalid path. Check required and optional actions before discussing suffix positions. Cover both equal and different tails when checking order. Preserve existing permission checks and the bounded review. Compare [fixed and newly failing inputs](reports/2026-12-22-t538-terminal.md#changes-on-the-extended-cases) separately. A net score alone can hide a regression.

## D-591 — Separate the opening from the review (T-538)

Use the same review with both opening instructions to measure first reads. In a separate build, check the return shape before tracing a focused issue and preserve the ability to defer an action. Keep failed-check handling first and the existing verification budget. Compare [intermediate and final edits](reports/2026-12-22-t538-opening.md#matched-reviews) with independent grading. A shorter first read does not by itself establish faster correct delivery.

## D-592 — Check consumers of optional results (T-538)

Prioritize an immediate index into a potentially missing recursive result. When alternative calls differ in the last flag, check whether acting immediately is mandatory before narrowing a guard. Keep these questions advisory and omit source expressions. After a blind rewrite broke a working clock, require a complete reread before a whole-file replacement of a single reviewed draft with an exact owner acknowledgement. Keep targeted edits available. Keep failed-check handling first and the existing verification budget. Compare [intermediate and final edits](reports/2026-12-22-t538-guards.md#matched-reviews) with independent grading. A correct final file alone cannot prove that the edits were safe.

## D-593 — Separate the first tool request from the first token (T-538)

Time the first tool request independently of response start. Compare the first action and reported reasoning counts on the same tasks. Front-load permitted reads of existing files without forcing a tool or changing reasoning settings. For simple Python drafts use the position of a possibly missing recursive result before unpacking or one apparently unused argument as a review question. Check return fields on a tiny input. Reinforce targeted corrections after a matching reread. Check whether both prerequisites are needed before changing a working clock. Keep the existing review budget and protections on replacement. Record [both regressions and recoveries](reports/2026-12-22-t538-read.md) including intermediate versions.

## D-594 — Preserve the question after a matching reread (T-538)

An identical read verifies the saved bytes. Retain the single-file check before a fixed acknowledgement. Distinguish a possible stack restoration from queue removal. Check both orders of delayed prerequisites before changing a clock. Keep all questions advisory and the normal review budget intact. Distinguish a timeout before response headers from an idle response stream without retrying the operation. Physical attribution for the earlier stall remains open. Grade [new repairs and working controls](reports/2026-12-22-t538-dual.md) separately from acknowledgement, timing and intermediate changes.

## D-595 — Check the binding and both ordering directions (T-538)

Ask about the effect of deleting an orphaned Python nonlocal name on the enclosing return. When a newly constructed pair competes with the current best, ask which direction applies to each field on a tie. Do not prescribe an ordering or require another inference. Flush event stream headers before waiting for a body and keep the existing inactivity checks. Do not resend a failed request. The [paired experiments](reports/2026-12-22-t538-scope.md) separate delivery failures from file quality. Keep the shorter review experimental.

## D-596 — Trace the value seen by the caller (T-538)

An inner assignment can leave the enclosing result at its initializer even when the code compiles. Point to those lines in a simple nested function when there is no evidence of a declared binding or an intentional local read. Ask whether a zero-budget recursive solution can leave input unfinished. Keep these questions advisory. Measure [unchanged bytes and correct behavior](reports/2026-12-22-t538-bindings.md) separately. A passing result does not justify removing a working fallback. Keep both alternative prompts private.

## D-597 — Separate selection from complete coverage (T-538)

Ask about tie direction alongside early termination only when the compared result comes from a branch that keeps the budget unchanged. Retain the original verification and delivery rules. Keep the abbreviated variants private. [Intermediate grades](reports/2026-12-22-t538-skips.md) show that a model can undo a correct fix in a single review. Neither numerical parity on a subset nor an exact acknowledgement establishes preservation. Check every successful edit in the isolated grader. Never execute workspace code inside the production reminder.

## D-598 — Check a binding before suggesting a shape change (T-538)

An outer result can have the correct shape and the wrong value. When a nested write may be local, check the binding first. For a single requested acknowledgement ask for silent verification. After the first successful single-file correction, ask once for evidence before reversing it. Allow subsequent changes and preserve the model's actual reply and failure handling. [Repeated trials](reports/2026-12-22-t538-corrections.md) distinguish a byte-identical result from one that was never edited. Keep both exploratory prompts private until further tests show a repeatable gain.

## D-599 — Preserve the end of long corrections (T-538)

A final constraint can be lost before a model sees the history to summarize. Keep both ends of a long user or review message within the existing transcript and fallback budgets. Preserve the separate handling of command diagnostics and prior recaps. Keep the generic review question unchanged. For backtracking, check saved references and completion at the base case within the existing single reminder. Treat this as a candidate. The two rounds found one more repair but also missed one alias and took longer overall. See [backtracking and long corrections](reports/2026-12-22-t538-backtracking.md).

## D-600 — Preserve earlier constraints during fallback (T-538)

Shorten the preceding recap before a long series of new results can displace its ending in the local fallback. Keep the existing 24-line budget and preserve at least four closing lines of a long recap. This keeps more of the prior conclusions at the cost of details from the middle. Do not retain the transition prompt, first-write hint or short large-file review. The early hint required more calls and missed a repair. In the clean replay the short review damaged four records. Keep grading for regressions and explicit delivery separately. See [first writes and transition checks](reports/2026-12-22-t538-first-write.md).

## D-601 — Keep explicit owner updates separate from summaries (T-538)

Retain only the latest explicit in-run owner update outside the generated recap. Keep it ahead of the recent results and preserve tool pairs. Do not recover instructions from generated text, tool outputs or an old journal. The 2,048-byte limit bounds the extra context. Longer notes remain subject to normal compaction without copying a fragment that could drop a condition. A replacement supersedes the earlier note even when too long. A task reread clears the extra copy for future compactions.

After compression, include the complete short update in a multi-file review, without extracting or supplying an answer. Keep it out of the public review event. An unresolved check failure, timeout or unknown exit still takes priority. The change adds no model call or tool permission. The model still decides whether the evidence is sufficient. Keep the extra instruction about a disputed result out of the product. See [owner updates and review](reports/2026-12-22-t538-owner-update.md).

## D-602 — Recheck drafts and measure request stages (T-538)

In owner chat, track each file from a multi-file draft separately during self-review. Keep the existing single-file rule for an explicit acknowledgement. Before a whole-file replacement, require a full read of that draft and check the current bytes against the digest of that read. Compare the proposed content and the last read in one bounded pass. Identical writes remain no-ops. A read of another file does not unlock this one. Targeted edits remain available. This check is local to the current review. It does not prevent a write racing after the comparison or a logically wrong targeted edit.

Reuse a visible batch of successful writes only after a fresh full read matches the exact path and bytes. Check IDs, order and intact results within a bounded history and decoding budget. Preserve the file contents when evidence is missing, mismatched or no longer visible. Reuse changes the model's readback, never the underlying file read.

Record slow or interrupted inference stages with a short per-request tag shared by the broker and local model host. Omit payloads, endpoints, raw request identifiers, keys and error text. Missing boundaries use -1. Keep the same transport, retry policy and deadlines. See [draft protection and timing](reports/2026-12-22-t538-review-progress.md).

## D-603 — Keep confirmed file evidence and protect targeted edits (T-538)

Keep fingerprints of successful file writes for protected owner reviews. Compare targeted edits to the exact bytes used for replacement, even when the matched substring is unchanged. A range read refreshes the comparison for a targeted edit. It cannot grant whole-file replacement. Refresh the fingerprint after each successful correction. No automatic retry or rollback. The comparison does not make the final operating system write atomic against a simultaneous writer.

At a multi-file review, check up to 64 drafts of at most 16 KiB each under the workspace root. Skip the scan above the file-count limit. Only identify observed changes, never infer correctness or grant write access. Keep the bounded owner correction with that evidence and preserve failure instructions. A missing file, unavailable read or larger draft gives no positive evidence.

When a stretch of file operations fits in a 3,000-byte history summary, preserve ordered reads and confirmed targeted replacements directly. Require matched tool IDs and intact edit receipts. Preserve the current bounded owner update separately and leave the recent tail intact. Fall back to the existing summary path for other conversation, unconfirmed edits, commands, prior summaries or overflow. Keep file data out of the compaction event. No new model call, threshold change or retry. See [file evidence and corrections](reports/2026-12-22-t538-file-evidence.md).

## D-604 — Protect saved drafts before review and retain recent tool results (T-538)

Protect a complete draft immediately after a successful whole-file write in an interactive run with draft tracking. Unchanged writes remain no-ops. A second whole-file replacement needs a full read of the current bytes. Reading a different file or just a range is insufficient. A targeted edit still needs matching bytes and a unique target. This checks freshness, not semantic correctness. It provides no automatic rollback or guarantee against a concurrent write after the check.

Allow a bounded local history summary to include whole writes with matching path and byte-count receipts. Record an interrupted read explicitly as skipped. Never count it as evidence. If the recent conversation prevents a direct summary, consider one earlier split after the last complete mutation batch within 24 messages. Preserve the entire remaining tail verbatim, including review requests and delivery failures. Extend the tail by at most 1,024 estimated tokens and only if the estimated savings reach a quarter of the original history. Preserve bounded owner updates once. Keep the existing fallback for incomplete pairs, mismatched receipts, errors in the proposed summary or insufficient savings. No extra inference call or automatic retry. See [early write protection](reports/2026-12-22-t538-early-write-guard.md).

## D-605 — Trace initial conditions before ranking alternatives (T-538)

In a small Python edit, check two possible entry failures before offering softer hints about ties. An immediate positional call can pass None into arithmetic in a nearby function. Identify the call line and parameter position and ask the model to follow the initial flags to the reachable branch. A direct zero guard can return a singleton zero score even if the contract requires more. Ask whether the empty choice is feasible. A guard may already be correct. Never infer a fix from a match.

Inspect only bounded text and plain positional arguments. Do not execute code or reproduce identifiers in the reminder. For a single-file exact acknowledgement, keep verification focused on the observed entry condition, preserve task restrictions and require a concrete mismatch before editing. Leave conditional delivery, failure reporting, timeout handling and turn limits intact. No additional inference call. See [entry cases](reports/2026-12-22-t538-entry-cases.md).

## D-606 — Check how a multiplier changes between contributions (T-538)

When a small Python edit accumulates an indexed term with a multiplier and passes the negated multiplier in the next position, ask which sign the next term actually receives. Check the first three contributions including any prefilled total. Addition and subtraction can each be correct. Prefer this question over a general tuple-order check. Keep stronger evidence about bindings, missing inputs and invalid initial conditions. Inspect bounded text only and omit identifiers from the question. Use the existing review budget and preserve task restrictions, confirmation conditions and failure reporting. See [signed terms](reports/2026-12-22-t538-signed-terms.md).

## D-607 — Shorten single-file review without dropping focused checks (T-538)

When exactly one file changed, the reply is an unconditional exact acknowledgement and there is no more specific diagnostic, prompt for one bounded review of a boundary case. Keep the two transitions, return shape, nesting, decisive constraint, terminal state and tie question together. Require a concrete counterexample before editing. Preserve command restrictions, verification requests, failure and conditional replies, and the existing step budget. Retain the targeted checks for initial state, zero choices and sign changes. See [compact review](reports/2026-12-22-t538-compact-review.md).

## D-608 — Check whether a required occurrence can be missing (T-538)

Retain D-607 unchanged. A broad question about zero occurrences can repair a missing minimum at the expense of an independent requirement. Reject the new prompt. In future comparisons require the working controls to remain correct, including intermediate edits, and report reply compliance separately from code correctness. See [exact count](reports/2026-12-22-t538-exact-count.md).

## D-609 — Local speech input for the desktop window (T-461)

Keep macOS on its native bridge. On Windows and Linux use a single recorder in the main window for all chat panes. Ask for microphone access after an explicit action. Bound capture and send only mono samples to the authenticated loopback handler. Embed the pinned native recognizer in the existing single-file update, fetch verified multilingual weights on request, and keep inference offline. See [desktop dictation](reports/2026-12-22-t461-desktop-dictation.md) for acceptance limits.

## D-610 — Dust companion files (T-519)

Accept the full Dust family with the projector marker before or after it, independent of case. Prefer the original BF16 and Q8_0 names. Keep explicit launch options and exclude empty files and symlinks. Interpret the returned program only as data. See [Dust photo input](reports/2026-12-22-t519-dust-photos.md).

## D-611 — Admit Antigravity 1.6.3 for paired tasks (T-541) · superseded by D-617

Use the same embedded server flag as in 1.6.1 so the task-specific MCP configuration stays isolated. Retain the explicit version gate for this route and preserve earlier tested launch contracts.

## D-612 — Report server transfer to paired computers (T-542)

Report the current transfer through the authenticated roster. Offer the local paired device as a successor. Switch a loopback-only successor to LAN when the source connection is non-loopback. Keep the existing reachability confirmation before redirecting. Allow cancellation before copying and require intervention after an uncertain result.

## D-613 — Give transfer confirmation time to complete (T-542)

The source checks the new server before acknowledging installation. Bound that check at 15 seconds, allow 30 seconds for the authenticated source response and 35 seconds to receive its headers. The total client request budget is 60 seconds. Keep ordinary broker deadlines, certificate pinning and the no-redirect rule. Log the transfer ID, stage, elapsed time and outcome without request contents or credentials. If the failure report cannot be confirmed, retain the local diagnosis through stale progress reports and do not resubmit.

## D-614 — Route Astra 6.3 tool calls with reasoning through Responses (T-543)

The key host selects Responses before sending the request for Astra 6.3 or Luna with reasoning effort and tools. Keep the requested model on every translated event. Preserve native Responses requests and other Chat Completions routes. Never repeat a rejected call on another endpoint. Relay provider HTTP errors with the original status and a fixed safe message. Keep local assignment denials at 403.

## D-615 — Keep transfer progress separate from the operation (T-544)

Opening or dismissing the progress dialog never starts, cancels or retries a transfer. The roster retains a way to reopen it. Copy only recognized stage and cause descriptions, constrained timing fields and a valid attempt ID. Never copy a peer's raw error or attach an earlier attempt ID to a rejected command.

## D-616 — Distinguish code-mode requests from command results (T-544)

A Codex CLI script can run zero or more operations. Track its model step separately and show confirmed command and file results when received. Keep normal tool matching for other calls. A request by itself never establishes that an edit succeeded. Keep script contents and command output out of progress records.

## D-617 — Check paired CLI capabilities at launch (T-546)

Keep the tested legacy launch paths. Stable Antigravity 1.x releases from 1.6.1 must expose all required options, including embedded operation and sandboxing. Check launcher identity, account and permissions before launch. A running process can outlive a binary replacement at the same path. Continue checking its account, host settings, environment, peer and model grants. Never mix probe results across two installations.

## D-618 — Separate command execution, model silence and repeated calls (T-546)

Ordinary Kotel Harness commands inherit task cancellation and any parent deadline. Honor requested positive durations. Reject invalid or excessive durations before execution. Preserve explicit limits and bounded benchmark and split profiles. Standard OpenAI API requests allow the relay's ten-minute window for first data, then use the profile inactivity timer. Use a sliding window of eight calls. Stop on two consecutive fully blocked turns and keep interrupted commands subject to D-567. Validate the whole report before submission with a shared character budget.

## D-619 — Recover a native response without replaying work (T-546)

A worker and agent host can negotiate numbered turns. After losing a response, the worker may read only the matching most recent reply from the same authorized session. Retain the final reply until confirmation or expiry. Allow one hour per negotiated command and additional time for transport. Legacy peers use the earlier contract. Retry a closed TLS handshake only with evidence that HTTP never acquired a connection. Never resubmit unconfirmed work or provider requests.

## D-620 — Align external worker HTTP waits and clarify progress (T-546)

For the affected external API adapter, allow the relay to finish before the CLI header or body timeout. Disable automatic provider retries in the isolated worker settings. Preserve safe timeout and proxy diagnostics over a generic failure. D-500 still governs command visibility. With a name or status only, show a non-expandable row and explain the available detail on hover. Keep full commands, protection notices and diagnostics distinct. Keep the computer and time muted and the elapsed suffix next to the model.

## D-621 — Choose the reasoning route by family and require an explicit shell budget (T-547)

Use Responses for GPT-6 family requests with tools and reasoning effort on the personal API route. Preserve the existing grant, tool checks and request count. For ordinary Pi API work, pass a Kotel-owned hook from the isolated home while disabling extension discovery. Before a shell call, require the model to choose a positive timeout in seconds. Return an omitted budget as a correctable tool error before execution. The CLI enforces its own timer. Keep benchmark settings unchanged.

## D-622 — Handle stale presence before sending and signal pending approval (T-547)

A coordinator can briefly wait for the next roster update when an API start or a remote note is rejected for stale presence before anything was recorded. Validate again with the same operation ID. A capability denial, removed peer or ambiguous result ends the attempt. For a pending key copy on macOS, request Dock attention in the background once the desktop validates the prompt. No recipient, token or key leaves the dialog through this signal. The existing explicit decision and expiry still apply.

## D-623 — Keep worker text independent of tool traffic (T-548)

Amend D-055. A tool-heavy turn exhausted its combined allowance with 189 tool records and 11 messages. Count complete text and tools separately, up to 200 each forwarded per run and 400 each stored per local run or remote task. Preserve the existing preview, timing, clipping and sequence rules. Final reports and owner note confirmations remain separate events. A remote queue receipt names the accepting computer. Show pending owner notes on the executor as queued until handoff. Never infer delivery from later worker text or replay a note.

## D-624 — Let people address their project coordinators directly (T-549)

2026-12-25. The owner requested [team chat and a coordinator room per shared project](TEAM_CHAT.md). People can post in that room, address one coordinator or reach all coordinators of the selected project and track explicit acknowledgments. Bind a coordinator to a member and project so changing providers preserves the conversation. Keep human chat private from agents unless a participant explicitly shares a message. Discussing a commit or confirming a notice grants no execution authority. This is a roadmap decision. Existing Team and task permissions stay in force.

## D-625 — Resolve work-blocking failures first (T-550)

2026-12-25. The owner put the accumulated coordinator feedback first in the [roadmap](ROADMAP.md#1-fix-work-blocking-bugs). Reopen stage 1 for the 16 new reports and regression checks covering the 28 earlier reports. Preserve the 1.0.48 results and the numbering of stages 2–11. Investigate the observed command stalls first. Require evidence before attributing failures to a model, access change or transport. Resume Harness tuning after stage 1 closes.

## D-626 — Keep remote CLI sign-in under owner control (T-551)

An explicit combined install and sign-in on one online personal peer can open a private approval in the initiating desktop. The coordinator can initiate and poll. It receives no login link, code or credentials. Bind each exchange to a recent successful installation, peer, provider and request. The target runs its registered CLI and checks the same profile. An existing login is preserved. No automatic replay, account copying, Team login, sharing changes or folder trust.

## D-627 — Run local Mac checks in the background (T-550)

The owner observed concurrent race suites competing with interactive work. On macOS, run the standard script with one Go scheduler thread and background priority by default. Keep the race detector and tests intact. CI and an explicit GOMAXPROCS retain their normal settings.

## D-629 — Base worker startup errors on observed MCP activity (T-550)

A resource lookup or a message written by a model cannot establish the result of tools/list. For direct Antigravity workers distinguish a clean exit before the first task read from a missing report after reading. For a paired worker track responses to initialize and tools/list on its own endpoint. Neither response proves that the worker read its instructions. Keep existing access checks, cancellation, receipt validation and completion rules.

## D-630 — Isolate the urgent Antigravity fixes (T-552)

The owner requested an urgent update for interrupted sessions. Keep T-551 and T-549 out of the signed candidate. Include T-548 from main and the T-550 worker fixes. Distinguish a missing initial task read from a connection failure during execution. Preserve the refusal to repeat a command after an uncertain outcome. A published build does not authorize restarting working computers.

## D-628 (membership superseded by D-632) — Keep team messages and notification choices separate from tasks (T-549)

2026-12-25. Start D-624 with explicitly approved people. Only the gateway desktop can start chat administration. A network connection by itself grants no history. A linked device shares the member's author identity and read cursor. Freeze the audience when queued and reconcile by sender and operation before sending. Store human messages outside task queues. Show an unread total on the upper-right chat icon and use the existing notification cards for click-through. Let each desktop control its badge, alerts and previews independently. Coordinator chatter needs its own policy after project binding exists.

## D-631 (message styling superseded by D-632) — Separate the participant list from the conversation (T-549)

The owner asked for clear team and project names, a visible people count and timestamps on the right. Use the header to identify the team and open the current roster. Keep project context in the tabs and composer. Separate author and time by alignment. Omit middle dot separators. Viewing membership does not count as reading messages.

## D-632 — Use gateway membership and show message status (T-549)

The owner confirmed the team has no chat administrator. Anyone on the authenticated team can enter the general conversation under a new identity and invite peers to projects. The member approves their own linked devices. A display name does not authorize reading previous history. Keep project invitations separate from general membership. Use outlined incoming and outgoing bubbles with times at the bottom. Count distinct current readers other than the author. Show pending storage, confirmed storage and reading separately.

## D-634 — Select the project in chat and keep its name above history (T-549)

Team opens the shared conversation. Projects opens a searchable list. Selecting a project changes the conversation and its audience. Align unread counts on the right, vertically centered in each row, and omit trailing arrows. Keep the composer to text and Send. Warn if membership changes during editing. Only show coordinator destinations once bound to the selected project.

## D-635 — Use the personal network name in team chat (T-549)

Derive member labels at the personal network host. Fall back to the host computer name. A rename changes labels only. Keep device approvals, history, read positions and project access tied to stable identities. Use “Coordinator of network «name»” for a future project coordinator. Keep the team name in the shared header and a static project title with a separate back arrow in project rooms.

List local projects without a manual creation form. On first open send only a random local project key and title as project metadata. Scope the binding to the originator. Invite others explicitly through Participants. Removing and recreating a project must not silently restore its old binding.

## D-633 — Preserve the cause preceding a refused tool result (T-553)

An hour is the negotiated command ceiling. Three recorded commands reached it before the worker received HTTP 403. Limit known unattended operations with no explicit timeout, retain the budget for builds and record both errors if the upload fails. A missing reply proves neither logout nor rollback. Keep the existing transport, access checks and single submission.

## D-636 — Carry typed images through paired native project reads (T-554)

Keep the existing read_file call and workspace permissions. Identify and validate PNG, JPEG and static WebP at the project computer. Keep a bounded image result separate from text and tool history. Negotiate support before returning a single MCP image block on the agent host. Older endpoints receive a clear error for image paths. Keep report attachments independent from project image input.

## D-637 — Let coordinators negotiate work in their shared project (T-555)

The owner wants autonomous conversations across team networks without file reservations. Combine the coordinator room and human chat with T-553 and T-554 in the next update. D-641 supersedes the original manual session binding. Retire access after session replacement, removal or disconnection. Keep chat cursors independent of task events. Notify an active wait and retain the inbox for later use. A discussion never authorizes actions or launches another model turn. Keep the build unpublished for local review.

## D-638 — Share bounded pictures in the existing conversation (T-555)

Use the task attachment controls, size budget and viewer in all three chat surfaces. Preserve the room and audience of each draft. Store pictures with the post transaction, return counts in history and check room membership and the join cursor again when fetching bytes. Coordinators request pictures only from their bound room. Transfer picture history in bounded pages to a capable gateway. See [team chat](TEAM_CHAT.md).

## D-639 — Distinguish people and agents in Coordinators (T-555)

The owner chose “Administrator of network” for each human participant in this conversation. Use “Coordinator of network” for an agent. The labels convey no additional authority, identity proof or permissions. Keep the network name alone in Team and Discussion.

## D-640 — Public questions to one coordinator and linked replies (T-555)

Select a registered coordinator by stable room identity. Keep messages visible to all room members. Limit coordinator inboxes, active wait signals and linked answers to the recipient. Replying to an agent selects it by default. Allow human replies throughout chat. Store references with the post and resolve quotes only within the reader's membership interval. See [team chat](TEAM_CHAT.md).

## D-641 — Follow the current coordinator of each mapped project (T-555)

Use the local project key and current coordinator claim. Remove manual session controls. Offer one local project choice on invitation where the association is unknown. A team member can join without a project. Preserve the address, read cursor and mentions across replacement, rotate access and show the last change time. Flag earlier posts for context checks. Idle addresses accept questions without starting models. See [project conversations](TEAM_CHAT.md#project-coordinator-conversations).

## D-642 — Put coordinator changes in the room timeline (T-555)

Show a quiet, time-stamped entry in the shared coordinator room on replacement. Record the network label at the time of the change. Exclude these entries from replies, counters and coordinator tools. Use the existing history and membership rules. Keep roster rows equally high with the You label and offline status on the name line. See [team chat](TEAM_CHAT.md).

## D-643 — Bound desktop chat history and open at the first unread post (T-555)

Use indexed room cursors and a 40-entry page. Keep up to three pages on screen. Seek quotes directly, retain the reading position on adjacent loads and use the archive activity indicator. A scroll gesture or explicit control can request another page. Poll for counters while the reader is in older history. A read receipt should not download the newest page.

## D-644 — Open chat in the existing network context (T-556)

26 December 2026. The owner wants the first chat click to open the existing team conversation without another sign-in. Keep D-632 device approval for access to an existing identity. Put those controls in chat settings. A personal network without a team lists this computer's project coordinators. Keep local conversations in the machine database with a separate scope. Never forward a local payload to a team on a membership change.

## D-645 — Share personal projects within a network (T-556)

26 December 2026. Supersedes the single-computer restriction in D-644. The owner expects one private conversation history on all paired computers. Use the existing network host and one human identity, with separate read positions per project. Bind each project to its source computer and opaque key. Other paired computers can post as the owner but cannot take over a coordinator. Keep approval for team profiles and reject personal sends after a network or team change. Personal history lives in the host's machine store and stays out of team transfers.

## D-646 — Share Codex context per model in the personal network (T-557)

26 December 2026. A single setting per known model ID covers all efforts on every paired computer. The broker owns the overrides and checks the network and settings revision before saving changes. Standalone preferences become host preferences when starting a network. Keep this policy separate from team sharing and per-computer profiles. Resolve the choice where Codex runs, including paired native launches. Astra defaults to the catalog maximum and the other models default to Auto. Keep reported capacity independent of the requested limit.

## D-647 — Wake owner watches on the project coordinator inbox (T-558)

26 December 2026. Reuse the gateway's existing inbox delivery rules and authenticated coordinator status. Keep task and chat cursors independent. Only an explicit read advances the inbox. Address one coordinator with the existing singular mention field and identify the human owner from the binding. Keep a single bounded sibling tab in memory and refresh it against the current audience. Limit task image previews before base64 encoding and preserve stored originals.

## D-648 — Keep live task captions static (T-559)

A WebKit sample on a long running command spent 99 of 147 main-thread samples painting. In a separate synthetic window with one long label, the moving text gradient consumed 20–21% of a core in WebContent and 15% in the graphics process. Replacing it with a small rotating indicator brought both below 1% in that isolated example. This comparison does not measure total application CPU.

Use the existing transform-only activity mark inside a fixed-size glyph slot. Keep command text, ellipsis, timer, disclosure and completion icons stable. Honor reduced motion. A hidden main window watches the project for notifications without subscribing to transcript changes. Resume from the last cursor when shown, including when a task finished in the background. Embedded panes keep their parent-managed suspension.

## D-649 — Keep the live highlight and share repeated window work (T-559)

This supersedes the spinner-only caption in D-648. Keep one readable text label and clip its decorative highlight in a separate layer. Opposite transforms move the mask while the glyphs stay aligned. Hide the decoration for reduced motion and forced colors. In a short isolated 2× WebKit comparison on the same long command, the previous gradient used around 10% of one core in WebContent and 7% in the graphics process. Both rounded to zero in two runs with the new highlight. Whole-window load remains a separate measurement.

Use the versioned feed cursor when present, with the original content comparison for unversioned responses. A meter-only change updates the composer. Closed agent settings can rebuild their cards on entry. A hidden task window retains project notifications, and a hidden team chat polls membership and counters. Resume task history from its cursor and refresh the chat before marking new messages read.

Share only overlapping board reads with an identical query and revision. Give each pane its own data and its own task watch. Cache the model roster fingerprint for one watch interval per supervisor and invalidate on local notices. Project-only watches check independent writes once per second and continue to wake on local notices.

## D-650 — Responsive chat list and ephemeral team typing (T-559)

Use a single list for the general conversation and each project's Discussion and Coordinators rooms. Back opens this list in the compact drawer. A team drawer at least 560 pixels wide shows the list beside the conversation. Start team drawers at 584 pixels in windows at least 1440 pixels wide and at 360 pixels elsewhere. A manual resize takes priority. Show the project and topic when the list is hidden. In the split layout, group rooms by team and project and use the header for the participant count. A rounded reply card clips a straight contrast rule along its leading edge. Retain the bounded team page and at most one project's topics while the drawer stays open. Discard previews on identity, scope or audience change. Require a current response before marking posts read.

An active human composer may set the optional `typing-v1` operation marker on a normal history read with its current audience. No extra polling, draft payload or persistent record is needed. The team gateway limits hints to the authenticated device and room, checks the audience and expires hints in six seconds. Older gateways ignore the marker and omit online counts. Use recent human history activity (15 seconds, once per person) and existing coordinator presence (90 seconds) to count active room members. Only human typing is signaled. Coordinator presence and read receipts cannot establish that a reply is being written.

Drive the macOS status item from the primary window's existing unread total, including the badge preference. Pass only the count across the native bridge. Use the existing background notification tick to recover delayed timers without an additional poller.

Keep the floating panel in the main window. Reposition the existing drawer and exclude its rectangle from native task file drops. Do not start a second chat client. Use a short original notification sound with a separate switch and preview. The first unread snapshot stays silent, and a batch of new messages plays at most one cue.

Use the task field spacing and dictation controller for chat. Reuse the same button position for attachments when idle and cancellation during dictation. Bind a recording to the active chat scope, identity, room and audience. Recognition edits the draft and requires a separate send action. Keep coordinator selection on typed `@`.

## D-651 — Timed sidebar placement after success (T-560)

This supersedes D-274 for new successful completions. Record a deadline at completion for each local task or received remote report. Owner and coordinator preferences on the computer default to 60 seconds each. Allow immediate placement, 5, 10, 30 or 60 seconds, and manual archiving. Preference changes apply to future completions. Zero in storage preserves previous placement for old rows and explicit restores. A negative value represents manual mode. Continuing the task clears its previous deadline.

Expiry moves a task into history without issuing an archive command. An explicit archive has different continuation rules. Share the deadline with compatible clients. Older gateways receive the existing placement flag. Preserve the open conversation and update visible clocks on the existing timer. Running time counts seconds up to the first minute. A muted success label follows the model and counts seconds from completion while the task awaits automatic placement.

## D-652 — Time the open question in the sidebar (T-561)

Use the persisted creation time of the current open question. For remote assignments the originating computer records this when it receives the question. A task edit or window restart leaves this timestamp alone. Answering or cancelling ends the wait. Keep waiting separate from worker activity and archive placement.

Send only the optional timestamp alongside the existing state in shared summaries. Omit the timer when the timestamp is unavailable. Reuse the visible window's existing clock. Show elapsed whole seconds, then minutes and hours. Keep the owner and coordinator distinct with icons in a narrow sidebar and preserve the full text in the tooltip.

## D-653 — Match adjacent toolbar icons (T-562)

Keep chat immediately before archive. Use the shared icon button gap once and limit the unread badge overhang to that gap. Keep both hit areas and the theme switch color.

## D-654 — Preserve command and session evidence on interruption (T-563)

A successful shell exit with unclosed output leaves the tool result unconfirmed. Keep the existing Harness protection against repeating unknown work and retain evidence of the interrupted check. A cancelled paired lookup during login revalidation gives no new access decision. Check permissions again on the next exchange. Preserve recorded MCP discovery stages when a launched CLI exits before reading the task.

## D-655 — Track legacy reply loss and paired report checks separately (T-564)

Treat a legacy HTTP 502 without a gateway reason as an unresolved connection failure. The #443 reply lookup requires both ends to negotiate numbered replies. When that support is absent, leave the failure visible and avoid repeating a tool result. Record the observed failure category in a controlled run separately from the evidence about a historical incident.

Verify paired report input, stored originals and coordinator preview limits with an Antigravity protocol fixture. Track real model interpretation and separate-device receipt as live acceptance. See [T-564](reports/T-564-paired-antigravity.md).

## D-656 — Verify cancellation of an unattended paired comparison (T-565)

Use the installed CLI help to distinguish commands that may open a Diff window from unattended comparisons. Keep the existing per-command deadline and test cancellation through the task supervisor. The controlled check observes command progress, exit of the owned processes, the original receipt becoming unusable and the reservation retiring. A separate command and a new task must still complete. Track the historical process state and live GUI behavior separately. See [T-565](reports/T-565-paired-command-cancellation.md).

## D-657 — Verify paired task isolation under parallel load (T-566)

Reach five concurrent sessions on one registered Antigravity host before inducing a command stall or process exit. Require independent reports from the other tasks, one run per task and a new successful launch after the sessions and reservations clear. Verify faults in shared services separately. See [T-566](reports/T-566-parallel-antigravity.md).

## D-658 — Check gateway recovery at both ends of a tool exchange (T-567)

Verify recovery separately for a reply the agent host has prepared and for a command result the gateway has yet to accept. Preserve one launch and one command execution while recovering the original run. Keep both cases open until the project task recovers after connectivity returns. See [T-567](reports/T-567-gateway-reconnect.md).

## D-659 — Confirm the pending turn before delivering a result (T-567)

Keep a one-minute recovery window for interrupted native exchanges. A read-only lookup can return the cached reply or confirm the matching next sequence and expected result while holding the existing session lock. Deliver the original result only after that confirmation. If the original transmission arrives first, the sequence checker rejects the late delivery and the worker reads the accepted reply. Preserve read-only recovery for launch requests. See [the gateway retest](reports/T-567-gateway-reconnect.md#candidate-retest).

## D-660 — Refresh host status on gateway reconnection (T-567)

Ask the existing presence loop for a fresh snapshot once an authenticated inbox request succeeds after a failure on the same connection. Ask again after one network interval to pick up hosts that published after the first snapshot. Use the regular cadence after that. Keep task recovery tied to its existing run and sequence. See [the automatic presence retest](reports/T-567-gateway-reconnect.md#automatic-host-status-after-reconnect).

## D-661 — Verify a single paired failure while other tasks are active (T-567)

Keep the gateway available and exercise five tasks on one agent host. Revoke the model grant used by only one running task for the refusal case. Hold requests from one session at the gateway until the normal reply deadline and bounded recovery expire. Check the owner-visible reason in task history, the original reports for the other four tasks and one run for every task. Keep these controls separate from the historical shared failures. See [parallel failure isolation](reports/T-567-gateway-reconnect.md#parallel-failure-isolation).

## D-662 — Distinguish paired transport loss, upstream 502 and session conflict (T-567)

Keep the other four sessions active while observing the affected request at the gateway and the resulting task history. Record whether the host accepted the result and whether the project recovered the cached reply. Exercise an explicit remote HTTP 502 separately from a Kotel 502 caused by a broken connection. For HTTP 409, let the host enforce its normal sequence check. Keep historic failure attribution open without matching traces. See [parallel HTTP diagnostics](reports/T-567-gateway-reconnect.md#parallel-http-502-and-409).

## D-663 — Verify paired MCP discovery and all pages of the latest request (T-567)

Use the same isolated pair and its actual task bridge. Check startup without contact, with initialization alone and with a tool list but no successful read. Record the separate early nonzero exit in task history. For a long clarification, follow the server's UTF-8 byte offsets and compare the current run's reassembled text with the original input. See [paired MCP acceptance](reports/T-567-gateway-reconnect.md#paired-mcp-discovery-and-long-clarifications).

## D-664 — Preserve the last confirmed MCP stage on early CLI exit (T-567)

When a native CLI exits before reading the task, apply the same MCP discovery evidence to clean exits and process exit errors. Distinguish no confirmed connection, initialization without a tool list, and a sent tool list without a task read. Use the existing failure handling for a launch error, cancellation or an exit after the task read.

## D-667 — Check for coordinator notes during a task run (T-570)

Reuse the existing note operation, project queue and run receipt. A worker can check for pending text with `check_task_notes` after reading its brief. Return one note at a time in bounded pages. Mark it delivered only after the worker acknowledges its ID. An acknowledgment is scoped to the same run and is safe to repeat. Report remote acknowledgment through the existing note state message.

For paired CLIs and the built-in harness, add a pending-note hint to workspace tool results without an extra background poller. Direct CLI prompts request a check between major steps and before finishing. A long command can reach that checkpoint only when control returns to the worker. Notes left pending retain the same-conversation follow-up behavior when a report is withheld. Owner notes and attachment delivery keep their existing paths.
## D-665 — External administrator sessions in a project (T-568)

Register each external MCP or CLI session in an existing project room under the authenticated local network member. Use a separate thread for each session with independent read positions for the session, the human administrator and the current coordinator. An explicit stable session ID allows a reconnect to resume the same thread. Keep session names and client labels for display only. Chat messages from the session confer no owner authority. Managed task receipts and task questions remain scoped to their tasks.

## D-666 — Project worker conversation and statistics period feedback (T-569)

Use one Workers room per mapped project in the existing chat directory. Administrators, current coordinators and active managed workers can read and post there. Resolve a worker from its active run receipt and assignment. Match a paired assignment against the assigning peer's project route. Persist read positions separately for workers, coordinators and people. The worker room uses its own history and operation IDs with the existing task question and report workflow.

On a statistics period change, show loading feedback and wait for a snapshot scoped to that period before showing figures. Preserve the last model choices during the request. Superseded requests cannot render their results or errors. Surface failures in the selected tab.

## D-668 — Link directly to each user guide (T-571)

Use [kotel.dev](https://kotel.dev/) as the repository website. Link the Russian description to the [Russian guide](https://kotel.dev/docs/). Offer both that guide and the [English guide](https://kotel.dev/en/docs/) above the downloads in the README.

## D-669 — Use project documentation and live task state (T-572)

Use the project’s `AGENTS.md` and its `Docs/` (or `docs/`) for standing rules and project decisions. Use `tasks` followed by `wait` from its event cursor for live state. Look up specific prior tasks through archive search when needed. Retire `project_brief` and `save_project_context` and stop adding their fields to coordinator or worker results. Keep stored task rules, worker requests and clarifications, reports, and explicit computer dispatch holds. Existing project brief rows are kept for rollback. New profiles do not create the retired table.

## D-670 — Use one text layer for the activity highlight (T-573)

Replace the masked text copy from D-649 with the caption's own text-clipped gradient. The gradient takes 2.2 seconds to cross the caption in 60 steps and rests for 1.8 seconds between passes. Contain painting within the caption. Keep the system's regular text fill for reduced motion, forced colors and engines without text clipping.

In an isolated 2× WebKit sample with one long caption and eight-second measurement windows, the earlier continuous gradient used 10.7% of one core in WebContent and 6.7% in Graphics. The new cycle used 5.7% and 2.1%. Idle measured 0.1% and 0.0%. The full application remains a separate measurement.

## D-671 — Distinguish task outcomes by sound (T-574)

Use three local cues for reports and failures from coordinator-launched assignments and new questions addressed to the owner. Play a cue on the originating desktop for a new event, regardless of the visible project, task filters or sidebar placement. Use a silent initial cursor to skip existing history. Ordinary cancellation remains silent.

Notifications settings have one task sound switch, enabled by default on each computer. The three original cues sound like reactions from one robot. A question rises at the end, an error drops quickly, and a report ends with a three-part cheer. The quiet mono 24 kHz PCM files last at most 0.62 seconds.

## D-672 — Release the verified changes together (T-575)

Combine the completed paired recovery, chat, Harness, statistics, task activity, project guidance and sound changes in 1.0.58 (359). Publish the signed artifacts only after the combined GitHub checks and signed update checks on all five targets. Preserve the existing working installations. Provider trials remain separately deferred.

## D-673 — Make automated check performance the next priority (T-576)

After releasing 1.0.58, measure individual test cost and address the longest, least informative waits and repeated runs. Keep effective platform, recovery and signed update coverage. The current release uses the existing check matrix.

## D-674 — Expose explicit send-now delivery to coordinators (T-577)

Keep queued notes and checkpoint delivery as the default. Add explicit immediate delivery for the running task where the same active-turn mechanism used by the window is available. Preserve the coordinator's current task and network authorization, operation IDs and observable delivery status. Describe both modes in the MCP schema and coordinator skill.

## D-675 — Use text-only room rows in the left chat list (T-579)

In the next update, identify General chat, Discussion, Coordinators and Workers by their names in the left list. Retain the selected row treatment and trailing unread count.

## D-676 — Prioritize fast opening and the floating chat layout (T-580)

Start the next update with chat opening performance alongside automated check performance. Keep the conversation usable with authorized available history and bounded background refresh. Measure first open, reopening and room switching before choosing the fix. In the next update, open chat over the main Kotel window as a movable panel by default. Give the panel width and height controls and the chat list its own width control. Closing returns chat to the toolbar icon.

## D-677 — Keep a small window-local chat preview cache (T-580)

Retain at most four room pages across close and reopen, reusing the existing 120-post bound. Require a matching account, scope, room and audience. Recheck access during background polling. Keep position and sizes in the current window and share one notification loop across both layouts.

## D-678 — Use one floating chat layout and name rooms by role (T-579, T-580)

Keep General chat under Team. Label the project discussion Administrators alongside Coordinators and Workers. The existing room retains its membership, messages and unread state. The panel floats inside the main window. Move it by dragging the header or using arrow keys while the header has focus. Use the same theme background for the conversation and task threads.

## D-679 — Reuse recent conversations and validate the latest page on schedule (T-580)

Keep the gateway or personal network host authoritative. Use the existing indexed chat tables and the four-room window cache. Reuse a matching page on navigation, preserve the normal sync deadline and validate the latest page after checking membership. Include changes from linked devices and receipt changes in the version. An older gateway can still return a full page. Reopening checks access again. Keep previews in memory only.

## D-680 — Signal committed chat changes to desktops and active coordinators (T-580)

Keep the existing indexed chat tables on the gateway or personal network host. Issue a disposable change cursor with an authorized read. Watch it through the same authenticated transport, outside the database transaction. A committed post updates relevant desktop cursors and eligible project inbox cursors. No message content travels in the hint. Recheck access, unread state and recipient before displaying content or waking an agent. Renew an idle watch after 12 seconds to maintain presence and recover missed state. Retain periodic fallback for older peers. See [chat delivery](TEAM_CHAT.md#chat-opening-performance).

## D-681 — Wake the existing chat sender on restored connectivity (T-580)

A failed delivery enables a single wake from chat, team or paired network recovery. Keep the existing serial sender, audience checks, operation lookup and fallback timeout. A desktop briefly retries failed initial and active reads at staggered intervals, then backs off on prolonged outages. Successful reads restore event delivery. Closing the panel keeps unread counts current without reading messages.

## D-682 — Use the existing task events for right-side notices (T-581)

Render cards from the same project cursor as the three task sounds. Include task metadata and active run time without fetching transcripts or starting another poll. Keep cards on the initiating computer, skip old events and replace previous cards for the same task. Reuse the normal click target, dismissal limits and archive preferences. Cards default to on, subject to the global pop-up preference. The task sound switch and system notification settings remain independent.

## D-683 — Align right-side notices and chat navigation (T-581, T-579)

Size the notification stack once so mixed cards keep both edges stable as they arrive and disappear. Cap the width at 27em and respect the window insets. Use a single full-width line for the task title to keep the cards at the same height. Preserve the full name on hover and leave equal gaps on each side of the status icon. In the floating chat, keep a shared text inset from the title through every room. Extend row backgrounds into the side padding to preserve space for unread counts.

## D-684 — Default to active-turn coordinator corrections (T-577)

Supersedes D-674. The owner wants immediate corrections by default. Keep the queue available through `delivery: "queue"`. Store a single note and request steering atomically only on creation. Unsupported workers use checkpoint delivery. Keep coordinator attribution, allow status checks with the original operation and never replay an uncertain write. The sender distinguishes a request from confirmation.

## D-685 — Retry only a matching partial package (T-578)

A retry after source failure or timeout may name the former transfer ID on the same broker and sender. Keep the receiver busy gate for unrelated or queued installations and verify the replacement package normally. A window receipt acknowledges persistence only. On macOS let transient checks finish within the existing 90-second deadline and dismiss idle cached offers before checking the pinned feed.

## D-686 — Measure the existing tests and shorten fixture exit time (T-576)

The supervisor test parent retains its usual race shutdown. Child fixtures skip the default one-second post-exit delay unless explicitly configured. Keep race detection and process timeout assertions. Run both engines concurrently only on CI and collect both exit statuses. Use the existing native test stream for timings. Serialize the coordinator wait response and cursor update so the next request observes completed delivery.

## D-687 — Use the receiving Mac’s signed feed for explicit remote updates (T-582)

A remote request uses the existing queue and the receiver’s GitHub client. The download runs outside the network loop. Only the matching request can signal the app and the digest stays pinned through the handoff. Keep the timer-based update preference separate. Preserve the explicit paired transfer for offline receivers. Older Mac clients require one upgrade before honoring direct requests.

## D-688 — Address one worker in shared history and keep routine alerts quiet (T-583)

Use the existing project room and the participant ID derived from the assigned task. Check membership at send time. Limit agent inbox delivery to the intended recipient and return linked answers to the original asker. Keep human history and unread cursors intact. Resolve task links only on demand within the mapped project. Workers coordinate at safe steps and reserve blocking decisions for task questions. Desktop preferences apply per chat category, with badge-only defaults for Workers and an optional personal alert exception under the global switches.

## D-689 — Verify one combined 1.0.59 candidate (T-584)

The release candidate contains the full change chain for T-576 through T-583. Check the combined tree once before merging. Distinguish the external coordinator, owner-enabled chat, live worker and test prompts. In the compact work UI fixture, wait for the startup progress request before replaying a page reload so WebKit can finish the request. Retain all page error assertions.

## D-690 — Finish the full test speedup before publication (T-576, T-584)

Reuse only the closed, checkpointed empty queue image in routine tests. Use an exclusive file per test and the real store open path. Keep creation, upgrade and recovery coverage. On hosted jobs, run complementary top-level filters in independent processes for core and supervisor. Keep other packages together. Divide the browser scenarios across two jobs, build cross targets separately and skip only already completed packages in the informational Windows pass. Local default concurrency and all release requirements stay unchanged.

## D-691 — Keep one chat entry beside the main task action (T-586)

Use one control for the sidebar and the compact toolbar fallback. Keep its unread-room selection, label, badge preference and focus behavior. The full row uses the same dimensions as New task and stays highlighted while open. Separate both actions from Projects with the normal theme divider. Ship separately from 1.0.59, which had already started signing preparation.

## D-692 — Chat send times and stopped task continuation

Use sender Unix time for newly posted messages, preserving the first enqueue time across retries. Sequence numbers govern ordering. Older clients fall back to receipt time. Offer Play on cancelled or interrupted tasks when the existing session can continue. Use the same task and continuation settings as a typed follow-up.

## D-693 — Archive successful tasks immediately by default

Both task origins default to immediate archiving. Keep the existing independent delay settings. The starting computer shows the completion card for either origin, with the same task link and sound preference.

## D-694 — Use the signed Mac updater for coordinator self-updates

The MCP queues a local Mac through the existing supervisor update path. The app verifies the signed release and installs after active tasks finish. Request peers first and the coordinator computer last when updating the fleet.

## D-695 — Right-align floating notices below the title bar

Anchor the stack at the upper right with a content gap below the caption. Use the neutral composer surface, task-row padding, outcome icons and explicit status text. Use equal 16 px gaps below the header and from the right window edge.

## D-696 — Retain update packages per platform

After durable publication under the download lock, keep the current package, the previous package and any archive still named by legacy metadata. Only content-addressed ZIP files in the channel being published are eligible.

## D-697 · 2026-12-29 · Network storage retention (T-594)

Every member measures its own disk. The gateway holds the shared policy, optional device overrides and last measurements. Automatic cleanup starts with superseded update packages when the 4 GiB usage threshold or 1 GiB free-space reserve is crossed. Old task pictures require explicit opt-in; retain the latest 100 finished tasks and pending deliveries. Removing read shared-room pictures on the gateway requires a separate confirmation. SQLite can reuse freed pages when the operating system cannot reclaim them immediately.

## D-698 · 2026-12-29 · Show the notification dismissal deadline (T-595)

Use the same eight-second policy for timed cards, including server connection transitions. Keep task duration in the outcome text. Fill a straight two-pixel strip at the bottom until dismissal. The rounded card clips its ends. Pause dismissal for pointer hover and keyboard focus. Show the strip only for notices that have a deadline.

## D-699 · 2026-12-29 · Floating chat bounds (T-596)

Center the chat until the user positions it. Use the full workspace as its movement boundary. Reserve the rightmost scroll track for messages and place the width handle immediately beside it. Keep the keyboard focus indicator on each resize handle. Use the task conversation’s down-arrow control in its own space between the chat history and composer so it cannot cover message text.

## D-700 · 2026-12-29 · Worker chat acknowledgement and roster reuse (T-597)

A read confirms the durable cursor and remaining unread count. Inbox and history deliver the roster to each fresh tool session and refresh it when its version changes. Versioning covers room, worker, project route, membership boundaries, visible names and coordinator bindings. Failed requests clear the session version. Previous gateways can return full results. See [Project workers](TEAM_CHAT.md#project-workers).

## D-701 · 2026-12-29 · Per-session wait guidance (T-585)

Each coordinator MCP session returns full waiting instructions on its first delivered wait reply and on a change of delivery mode. Otherwise it returns a short reminder with the current cursor-specific command when supported. Only a successful full response write commits this state. Supersession clears it. Other tools keep their existing guidance.

## D-702 · 2026-12-29 · Conditional task lists and chat policy delivery (T-585)

A matching task-list version requests the short waiting reminder. The first wait still establishes its own guidance and the current chat status is included independently of the task-list version. A managed worker receives the full project chat policy through its mandatory task instructions. The tool description retains the essential usage and addressing rules.

## D-703 · 2026-12-29 · Note status and continuation context (T-585)

A project coordinator can read its recorded note delivery state by operation ID alone. Sending still requires the task and correction text. For a fresh native Antigravity session continuing the same task, send the complete current brief and compact matching fields in the preceding completed turns. Keep changed values, notes, reports and original journal records for recovery.

## D-704 · 2026-12-29 · Shared Antigravity task inputs (T-585)

Advertise run-scoped owner attachment references in the current native brief only when it has inputs. Use the existing read_file call and negotiated image transport. The project computer validates the active task receipt and resolves the exact attachment from this run. Keep attachment content and temporary references out of persistent worker history.

## D-705 · 2026-12-29 · Task counts in project headings (T-598)

Keep the count visible next to a project name when its rows open or close. Count the tasks in that group from the existing sidebar data.

## D-706 · 2026-12-29 · Pictures in shortened history (T-585)

List the count, names and stored IDs of available pictures alongside the verified report or question. An explicit image read uses the task and picture IDs. Keep the existing latest-picture list and positional lookup.

## D-707 · 2026-12-29 · Task sidebar position (T-599)

Keep the visible task in place while opening a conversation or receiving a background update. A hover hint stays with its task when another task changes. Scrolling away dismisses the hint.

## D-708 · 2026-12-29 · Blocking questions from shared Antigravity (T-585)

A coordinator-managed shared Antigravity worker can end a successful CLI turn with an explicit blocking question in its final reply. The project computer advertises and interprets the format, validates the current task receipt and records the existing question disposition. Ordinary final replies retain their report semantics. An answer resumes the task through its existing question ID and continuation mechanism.

## D-709 · 2026-12-29 · Coordinator workflow in an owner-enabled chat (T-585)

Deliver the coordination workflow in the launch prompt of an owner-enabled chat. Its task MCP handshake supplies the project conversation guide. Keep the full handshake for external coordinators, which have no Kotel launch prompt.

## D-710 · 2026-12-29 · Task dispatch acknowledgment guidance (T-585)

Send the full waiting instructions in the first delivered start acknowledgment and when its delivery mode changes. Later acknowledgments carry the current command and a short reminder. Use the coordinator's wait cursor, falling back to a delivered pre-dispatch task-list cursor or zero. Preserve that starting point while dispatches and reports are pending so subsequent listings cannot skip a report.

## D-711 · 2026-12-29 · Worker command output references (T-585)

Show the beginning and end of long combined command output at first delivery. Let the active worker use the existing numbered read tool to retrieve the immutable capture by reference. Keep process status and pending-note signals in the initial response. Bound retention per run, identify any missing bytes and expire handles when the run ends. [Paired measurement and delivery checks](reports/2026-12-29-t585-command-output.md).

## D-712 · 2026-12-29 · File-read evidence in the active model context (T-585)

Keep literal file reads in the worker journal. Shorten overlapping ranges when building the model request, using only matching numbered rows previously shown for the same path in its surviving tool history. Rebuild that view and reset the read loop guard after compaction. External CLIs that manage their own context receive the literal ranges.

## D-713 · 2026-12-29 · Waiting after answers and continuations (T-585)

Track delivery of full waiting guidance per coordinator connection and delivery mode. Answers and continuations can reuse guidance already delivered by a launch, wait, full task listing or earlier follow-up. Always return the current command and a safe cursor. Freeze the pre-dispatch task-list cursor before committing an answer or continuation so a fast report remains available to wait.

## D-714 · 2026-12-29 · Built-in worker startup and tool guidance (T-585)

Use the built-in worker’s advertised tool definitions for reporting fields, attachment limits, chat addressing and read receipts. Keep cross-tool decisions in its startup instructions, including how to finish or pause, how to disclose an unresolved failure and when coordination merits a message. Other worker routes keep their own launch guidance.

## D-715 · 2026-12-29 · Task history after opening a notification (T-600)

Refresh the selected outcome and fill unused transcript space from preceding archive pages. Stop once the viewport is full, the cursor runs out or four pages were requested. The reader can scroll up for more.

## D-716 · 2026-12-29 · Megabytes in size displays (T-601)

Use 1,000,000 bytes per MB throughout the UI, including storage limits. Keep the existing whole-MiB policy on the wire for older clients. Convert an edited limit to the nearest supported threshold and display the saved value to two decimal places. The field’s tooltip gives its exact size in MB. Display measured disk usage directly from bytes.

## D-717 · 2026-12-29 · On-demand network storage measurements (T-602)

A user-initiated refresh creates an identifiable, bounded round on the gateway. Each enrolled computer wakes through its inbox and measures its own disk. The gateway accepts an acknowledgement only for the current unexpired request from that device. Status reads retain the last successful measurement and identify missing or failed responses. Cleanup and the periodic maintenance schedule are independent of this read-only operation.

## D-718 · 2026-12-30 · Alternate hosted Mac release runner (T-602)

Default to GitHub-hosted `macos-26` for the Mac checks, signing and signed installation. Keep `macos-15` selectable as a fallback. Preserve the macOS 15 deployment target, the same signing key and the full signed-install matrix.

## D-719 · 2026-12-30 · Team coordinators across projects (T-603)

Keep the existing team conversation as Administrators and add a single team Coordinators room. Admit current project coordinators through their authenticated bindings. Use a project-specific address and read cursor that follow coordinator changes and project mappings. Register team-only projects without opening a project discussion. Require a gateway that supports team coordinators before transferring their conversation or registrations.

## D-720 · 2026-12-30 · Worker task titles in chat (T-603)

Show the full task title when the worker author in a message is hovered or focused. Resolve it on demand through the same project-scoped lookup used to open the task, including local mirrors. Keep task titles in the local window instead of adding them to chat history or the participant roster.

## D-721 · 2026-12-30 · Recipient completion in the chat composer (T-603)

Show @ suggestions inside the message field, after the draft text, with the compact spacing between options and one active highlight for mouse and keyboard. Keep the chosen address in the composer as a removable tag. Require an explicit selection to address a post.

## D-722 · 2026-12-30 · Quiet panel resizing (T-603)

Keep the main panel dividers steady during hover and pointer resizing. Use the resize cursor for pointer interaction and a short focus marker for keyboard resizing.

## D-723 · 2026-12-30 · Inline address completion at the caret (T-603)

Supersedes D-721. Complete the recipient name immediately after @ in the message text. Keep the suggestion selected for editing or cycling until confirmed. The confirmed span stays in the draft while the exact participant ID supplies the message address.

## D-724 · 2026-12-30 · Presence and addressing in Participants (T-603)

Keep only the participant total in the chat header. Report known presence and last activity in Participants, scoped to the room roster. Register and refresh worker presence after session binding through the existing authenticated project route without reading the inbox. Selecting a worker in the roster returns to the same room and fills the draft address.

## D-725 · 2026-12-30 · Chat display names and the task menu (T-603)

Store the administrator display name separately from the network title. Keep it with the authenticated chat profile and allow the network to choose it before first enrollment. Save the settings row on blur or Enter. Display Coordinator in a project and add the project name in Team Coordinators. Show presence under the participant name and administrator and worker role badges next to their names. Put administrator session setup in the program’s Chat settings. Resolve the running task’s exact worker address in its authorized project roster and open a directed draft in Workers.


## D-726 · 2026-12-30 · Shared chat attachments and worker inbox hints (T-603)

Keep the existing chat attachment storage and transport limits. Add an optional name for an ordinary attachment so older picture rows continue to load. Resolve agent file paths under the assigned project root and save only to a new file. Desktop sends use the existing plus button. Broker watch signals contain no message text and use the exact worker inbox. A compatible active Codex turn can receive a chat hint. Other hosted workers receive it at a supported tool checkpoint. A hint grants no task authority and leaves messages unread.

## D-727 · 2026-12-30 · Paired Antigravity delivery and inline images (T-603)

For a paired Antigravity task, permit one new CLI with a fresh loopback capability only after confirmed discovery, exit code 0 or 1, an empty process group, a drained listener, a live parent context and no first-page `read_task`. Project tools still require that first read. Keep the reservation and task run unchanged. An uncertain result, cancellation or any delivery rules out this recovery. The existing final-result checks still apply.

Large MCP images can turn into references to a CLI cache outside the project. Preserve the local read restrictions. For negotiated Antigravity image tools only, bound the preview to 3000 bytes and allow region inspection of the last large image in session memory. Keep the original attachment intact.

## D-728 · 2026-12-30 · Project-scoped participant details (T-603)

Use the coordinator binding's computer for each project, including its entry in Team Coordinators. Refresh a computer rename with the existing verifier to preserve the cursor and avoid a takeover message. Active workers supply the computer and model as display fields. Resolve titles for the visible workers room against the matching local route and original or mirrored tasks in a single scan. Preserve opaque addressing across model and name changes.

## D-729 · 2026-12-30 · Compact chat participants (T-603)

Keep activity tracking for delivery and membership. Omit presence captions in the participant list. Show the computer first, followed by the worker model or the coordinator project in the team room. Put the task on its own line. Keep the participant row transparent on hover and press, with the full title in the existing tooltip and a keyboard focus cue on the name.

## D-730 · 2026-12-30 · Coordinator names in chat (T-603)

Display the coordinator role and the project title as a single name. Use the directory project for Team Coordinators and the parent project for its Coordinators and Workers rooms. A computer can change independently of the project and belongs in the participant tooltip. Preserve short team address completion and use the exact participant ID for delivery. The computer-first format in D-729 still applies to workers.

## D-731 · 2026-12-30 · Chat initials and reply attribution (T-603)

Derive an initial and a preferred theme-aware color from the display name. Resolve conflicts in stable role and ID order within each room. After the eight base colors are used, generate additional hues. For coordinators use the project title. Render the same identity in Participants, incoming headers, recipient names and linked excerpts. Center the avatar on the first author line. Use the same name and role layout for all administrators, including the reader. Keep names visible because different shades can look similar. Group the author, recipient and excerpt above the body. Separate this group from the message text by the same inset as the bubble padding. Place the local time below the bubble with the existing clock and check icons for outgoing messages. Keep status text in tooltips and accessible labels. Use the existing count of readers and keep the count available on hover. A single block covers an explicit recipient who also wrote the original message. Preserve a different explicit recipient and highlight an incoming message for the reader when addressed directly or by a reply without a different recipient. Keep participant IDs and stored messages unchanged.

## D-732 · 2026-12-31 · Team membership and administrator identity (T-604)

Return a display-only list of other network hosts to a paired desktop, scoped to the current team route. Keep offers and assignment permissions on the host. The first authenticated network offer creates an administrator seat and sets its history boundary, even before a desktop opens Chat. Keep its identity, unread messages and invitations when the first device attaches. Retain existing profiles and require approval for additional devices. Remove the seat on departure. Transfer unattached seats only to a compatible successor. Show the network alongside the chosen administrator name, or use the network as the role qualifier. Keep project coordinator names and use computer, agent and compact model in that order where machine identities appear.

## D-733 · 2026-12-31 · Reachability during overlapping waits (T-604)

Account for idle chat and inference waits at each forwarding hop within the existing shared poll budget. When full, defer a watch and allow queued inference work to leave immediately. Following transport resets, a successful inbox or team status exchange with the same verified membership within six seconds can preserve an already reachable status. It cannot establish a new connection, confirm an uncertain write, refresh peer data or override a refusal. Limit extra recovery wakeups to one cycle per presence interval for that membership.

## D-734 · 2026-12-31 · Independent project advice (T-604)

Expose the existing `administrator_chat` private thread on the ordinary project MCP connection. Create it on first use by an independent session with a current coordinator. Bind it to that connection and the configured project. The coordinator and human administrator see the thread. Keep each observer separate, with its own read cursor and linked answers. The tool cannot claim coordination, supply a project, choose another session’s thread or post to a shared room. Keep assigned workers on their existing tool set.

## D-735 · 2026-12-31 · Explicit audience for independent sessions (T-605)

Extend D-734 with two destinations. Omitted audience and `coordinator` retain the private project thread, including human administrator access. Explicit `all` addresses the existing Workers room. A public mention still only selects who should answer. Validate project, registration, room, identity and scope at the local client. A distinct command makes earlier clients reject shared operations safely. Keep private history and replies separate. List sessions under Workers when available, with the old location as a fallback for older hosts.

## D-736 · 2026-12-31 · Public-source headroom and status reads (T-606)

Refine D-733. Limit idle subscriptions per public source to two of eight sockets. Reserve the rest for concurrent ordinary requests. Stagger the independent read-only probe after a reset. After two interrupted responses, retain an already reachable status only within one presence interval of authenticated contact. Never extend that interval on failure, accept a refusal or refresh roster ages. Only team-status can re-read the same directory once after interruption. Never repeat a team mutation. Background diagnostics belong in the log. Keep the top connectivity notice and action-specific validation. Use decimal MB and GB for display and retain the units of editable limits.

## D-737 · 2026-12-31 · Allow short requests to overlap behind one NAT (T-606)

A complete TLS reply can reach the client before the server releases the old connection's slot. The hosted Linux check reproduced a presence interruption even with only two idle subscriptions. Allow up to 16 sockets per public source so two waves of six ordinary requests can overlap with two idle waits. Keep the public aggregate ceiling at 32 and the listener ceiling at 64. Keep the idle public budget fixed at two per source. Exercise the overlap by holding the first wave's release until the second completes.

## D-738 · 2027-01-01 · Team chat badges and spacing (T-607)

Open the room with the most recent unread activity from the sidebar badge. Seek the first unread post and show its divider above it, including when a cached page shows older history. Apply the same rule to a regular banner for a batch. Direct mention and reply banners still open their specific post. Display remaining unread counts until the reading cursor advances. Use the 24 px region gap between adjacent team chat message groups, keeping the timestamp and delivery status with their bubble.

## D-740 · 2027-01-02 · Settings apply on change (T-609)

Use the header close control in preference editors. Apply switches and selections on change, and commit complete text and numeric fields on blur or Enter. Keep the editor open for further edits and report errors inline. Serialize writes when a form sends a complete record or a network revision. New records have an explicit creation action. Credential connection, replacement, copying and deletion are deliberate actions. Changing the OpenAI default harness leaves the credential and its network route intact.

## D-741 · 2027-01-02 · Cancel waiting for a client restart (T-610)

Separate read-only readiness checks from the restart itself. The window can ignore an in-flight readiness answer after cancellation. Leave the workspace open, offer a manual restart in the notice and keep the task check immediately before a normal restart. Cancellation applies to the open window and ends when the owner explicitly requests another restart or reopens the app.

## D-742 · 2027-01-02 · Confirm CLI installation delivery (T-611)

Record the last confirmed installation stage independently of the result. A successful send means the server stored the message. The target sends its receipt in the same transaction that queues the request. The worker starts installation only after a single claim. An unknown result keeps the last confirmed stage and never starts another installer.

The [Antigravity terms](https://antigravity.google/terms/) allow the unmodified CLI through supported interfaces, including headless operation and MCP. Keep execution and login on the account host and project tools on the paired worker. Keep the decision endpoint closed, honor provider eligibility and grants, and do not pool individual entitlements across users.
