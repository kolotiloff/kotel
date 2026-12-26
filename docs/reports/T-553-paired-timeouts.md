# T-553 — Paired command timeout followed by HTTP 403

Three task histories on 1.0.52 recorded a 3,600-second command timeout, then a refusal one to three seconds later. The hour tracked the command. Total task duration varied. No host-side reason was captured for those refusals. The negotiated wait on the host is 63 minutes. The CLI or its tool connection can end earlier. The shared version probe regression in T-552 is a separate observation.

## Change

- Recognize a direct Python subprocess argument list for file comparison, including scripts passed to Python on standard input. The existing one-minute implicit limit applies.
- For a paired command inheriting the one-hour ceiling, use five minutes when it contains a recognized `cm log`, `find`, `update` or `undo` invocation. The limit covers the entire shell command. Ask the agent to split these operations. Explicit timeouts remain subject to the existing ceiling. Detection is heuristic and cannot resolve arbitrary computed commands.
- Preserve the timeout and warn about partial effects if the next exchange fails. Never repeat the command or its result upload. No renewal of grants or change to the host wait.

## Verification

Go tests cover representative shell sequences, Python argument lists, ordinary builds, explicit limits and shorter deadlines. A temporary process hits a one-second deadline. A loopback host rejects its result with HTTP 403. Check one launch and one upload, both causes and no private response body.

Physical acceptance is pending. On disposable checkouts with idle peers, observe a reported timeout and a follow-up read on a live session. Capture a sanitized host refusal category if it closes early. No work was replayed on the owner's computers.
