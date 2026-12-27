# T-553 — Paired command timeout followed by HTTP 403

Three task histories on 1.0.52 recorded a 3,600-second command timeout, then a refusal one to three seconds later. The hour tracked the command. Total task duration varied. No host-side reason was captured for those refusals. The negotiated wait on the host is 63 minutes. The CLI or its tool connection can end earlier. The shared version probe regression in T-552 is a separate observation.

## Change

- Recognize a direct Python subprocess argument list for file comparison, including scripts passed to Python on standard input. The existing one-minute implicit limit applies.
- For a paired command inheriting the one-hour ceiling, use five minutes when it contains a recognized `cm log`, `find`, `update` or `undo` invocation. The limit covers the entire shell command. Ask the agent to split these operations. Explicit timeouts remain subject to the existing ceiling. Detection is heuristic and cannot resolve arbitrary computed commands.
- Preserve the timeout and warn about partial effects if the next exchange fails. Never repeat the command or its result upload. No renewal of grants or change to the host wait.

## Verification

Go tests cover representative shell sequences, Python argument lists, ordinary builds, explicit limits and shorter deadlines. A temporary process hits a one-second deadline. A loopback host rejects its result with HTTP 403. Check one launch and one upload, both causes and no private response body.

Physical acceptance is pending. On disposable checkouts with idle peers, observe a reported timeout and a follow-up read on a live session. Capture a sanitized host refusal category if it closes early. No work was replayed on the owner's computers.

## T-563 verification

Start from the 1.0.57 (358) source at `67bb0f93`. Use two isolated clients and a scripted Antigravity process over the real paired channel. An explicit one-second comparison timeout returns partial output. The CLI then reads the project and reports. Revoke the grant after the same timeout in a second case. The project keeps the timeout, the uncertainty warning and a fixed access refusal. A project-side counter confirms one execution. The direct and split toolbox controls cover a fast comparison, blocked comparison, cancellation and limit selection for unrelated commands.

A shell that exits with its output still open previously recorded code zero on a failed tool call. The Harness now keeps the result unconfirmed and a different successful check cannot clear it. A lookup cancelled while login is being rechecked previously cancelled the entire paired session. The next valid lookup now retrieves the cached reply, and confirmed withdrawal still stops the session. A fake CLI that exits with code 7 before reading the task now reports the observed MCP stage. The report never copies CLI output or the private transport response.

The note and reply control finished a remote note run while the origin still lacked the final confirmation. After both stores reopened, delivery and replay produced one verified final report on each side and two delivered notes at the origin. Focused races also covered a late confirmation, progress forwarding, and the CLI model and effort arguments on continuation.

Formatting, module verification, vet and focused macOS race tests checked these changes. The five-session, result lookup and explicit denial controls passed. These fixtures do not determine the reason for the original refusals on physical clients. Live Antigravity, mixed versions and device acceptance remain open. No automatic replay, deadline changes or wider permissions were added.
