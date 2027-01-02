# Coordinator Capability Inventory and Access Policy

This document inventories Kotel application functions and defines which capabilities are exposed to the project coordinator (via MCP), which consequential operations require explicit human confirmation, and which remain restricted to the local owner UI.

Related tasks: T-449, T-450, T-451, T-452, T-453, T-462.

Use the project’s `AGENTS.md` and its `Docs/` (or `docs/`) for standing rules and project decisions. Use `tasks` for live work and pass its cursor to `wait`. Stored project briefs were retired in T-572.

## 1. Allowed Directly for the Coordinator

### Inspection and Read-Only State
- `list_agents` — list this project's computers (local, My Network, eligible Team executors), project folder, agent models, running/waiting counts, usage limits, and Kotel versions.
- `agent_version` — check the installed CLI version of a registered agent on this computer or another online computer in My Network.
- `tasks` — list open or historical tasks for this project with cursor and version.
- `wait` — wait for project task events after a cursor. An active linked coordinator can also receive a separate unread conversation signal.
- `search_task_archive` — find specific finished or archived tasks by text, status, or file path.
- `coordinator_chat` — read the shared coordinator room of the explicitly linked project, send a message or reply to the current audience and advance this coordinator’s read position. Project selection, binding and disconnection remain owner actions. No human-only room, ordinary worker or cross-project access.
- `task_messages`, `task_output`, `task_images`, `shared_task_cards` — read worker progress, full final messages, attached images, and shared cards.
- `transfer_network_server` (`action: "status"`) — inspect My Network server host/member/transfer state.

### Routine Task and Feedback Operations
- `start_task`, `answer`, `continue_task`, `note_task`, `cancel`, `archive_task`, `hide_task` — manage project tasks within existing safety rules (never auto-retry failed/interrupted/blocked runs; never bypass reservations).
- `report_feedback`, `export_feedback`, `clear_feedback` — manage the local feedback journal (`clear_feedback` only when the owner asks).

### Non-Destructive My Network Management and Software Maintenance
- `rename_computer` (T-450) — rename this computer or any computer in My Network while preserving its computer ID and tasks.
- `network_invite` (T-451) — obtain a one-time My Network computer invitation from either the server or any paired computer. Strictly scoped to adding a computer to My Network (separate from Team gateway invitations).
- `update_messenger`, `cancel_messenger_update` — request or cancel queued Kotel updates on Windows/Linux (macOS updates stay in the app UI).
- `update_agent_cli` (T-462) — update an installed CLI on one or more selected My Network computers. Each supervisor skips busy providers and probes versions before and after the update. Poll by request ID. See [batch usage and recovery](reports/2026-12-12-t462.md).
- `install_agent_cli` (T-453) — initiate or poll non-interactive installation of a supported agent CLI (`claude`, `codex`, `grok-build`, `antigravity`) on this computer or another online computer in My Network using the fixed official installer, then register it in Kotel. Claimed once before execution so interrupted installs are never retried automatically. Install-only requests keep local `sign_in_steps` for the human owner. An installation also reports `stage`: `queued` on the requesting computer, `sent` after the server stores it, `delivered` after the target saves the request, and `running` when installation work starts. A `delivered` receipt requires an updated target. If a final result is missing, `unknown` with `reason: no_reply` retains the last confirmed `stage`. Records created before stage tracking may omit it. Poll by `request_id`.
- For an explicit request to install **and** sign in on one other online personal computer (T-551), use e.g. `install_agent_cli({"agent":"codex","computer":"<peer-id>","sign_in":true})`. Poll with `request_id` alone through `installing`, `checking_login`, `waiting_for_owner` and `verifying`. Ask the owner to check the destination shown by the initiating Kotel desktop and complete the browser prompt there. Never ask for a link or code in chat. Both clients need this version. The desktop also offers **Sign in on another computer** on the Antigravity card. The local card checks account sign-in separately from model availability and displays recognized provider denials. Only `ready` confirms the registered CLI reports an authenticated profile. Sharing, task acceptance and folder trust are independent. If the flow expires or is unconfirmed, check the target before any further action. An unsupported CLI can use local sign-in.

## 2. Consequential Operations — Explicit Human Confirmation Required

These operations are exposed both in the window (with a modal warning and explicit confirmation dialog) and to the coordinator (with a mandatory `confirm: true` gate that refuses execution until the owner explicitly confirms):

- `remove_computer` (T-452) — revokes a paired computer's access to My Network. Refuses without `confirm: true`, and refuses to remove the active server. Completed task history is preserved; a new invitation is required to rejoin.
- `transfer_network_server` (`action: "start"`, T-449) — transfers the My Network server role to a chosen online paired computer while preserving membership, tasks, and pending messages. Refuses without `confirm: true`, refuses if another transfer is in progress, and stops safely without automatic retries on failure or uncertain outcome. `action: "cancel"` cancels a transfer only before cutover (`preparing` or `copying`).

## 3. Restricted to Local Owner UI Only (Not Exposed to Coordinator)

The coordinator must never execute or bypass the following local owner-controlled actions:
- **Interactive sign-in, OAuth, API keys, sign-out, and folder trust** (`agent-login`, `agent-logout`, trusting a workspace folder): the owner performs these actions. For T-551 the owner can use the initiating desktop and browser to confirm login on the selected personal computer. The coordinator receives status only. The CLI keeps the account on the destination.
- **Security and execution-permission toggles**: full access for agents, full access for network tasks, accepting remote tasks (`accept`), sharing logs over the network (`log_share`), and Team task policy (`deny` / `ask` / `allow`).
- **Network topology bootstrap and Team gateway administration**: enabling/disabling the local My Network server (`enable`/`disable`), joining/disconnecting from a My Network server (`connect`/`disconnect`), creating/joining/leaving a Team gateway, and generating Team gateway invitations.
- **Destructive local management**: deleting projects, clearing task archives, uninstalling agent CLIs, and changing local window/sleep/notification preferences.
