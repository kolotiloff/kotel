# T-565 — Paired Antigravity command stalls and cancellation

## Evidence

The [earlier incident review](T-550-reliability.md) identified five interrupted task histories whose last command contained a file or revision comparison. Some histories have a recorded command start without a matching result. The preserved history gives the command and elapsed wait. It does not show the state of the original GUI process or which file descriptor was still open.

The installed comparison CLI documents that a changeset comparison with a file path and a comparison between two file revisions can open the Diff window. An unattended tool call can remain active while the comparison process waits for that window. A child inheriting an output pipe can also keep the tool call waiting. The missing result alone cannot distinguish these cases.

The paired route runs the command on the project computer and holds the tool call on the Antigravity computer until the executor returns a result. In 1.0.57 the executor gives recognized comparison commands a one-minute inherited deadline. A shorter policy or an explicit allowed timeout still applies. The executor publishes elapsed progress every 30 seconds. The command deadline is separate from the remote session lifetime and access refusals.

## Isolated acceptance on 1.0.57 (358)

Two paired clients ran on one Mac with separate stores. The project client started the real worker. The agent client started an Antigravity protocol fixture using Kotel's real stdio MCP. The comparison fixture simulated the wait with a foreground command. In the cancellation case it also kept a child process holding its output and ignoring TERM.

| Case | Observed behavior |
| --- | --- |
| Quick comparison | Returned output over MCP and saved the report. |
| Explicit one-second timeout | Returned the timeout to the CLI and persisted the command outcome. |
| Comparison without an explicit timeout | Returned the one-minute timeout and advice to use a noninteractive comparison in 60.8 seconds from task start. The command exited and the agent completed its report. |
| Cancel while the comparison is running | The task feed recorded the running command and 30 seconds of progress. The supervisor's normal cancel path closed the task, stopped the command and its stubborn child, and ended the remote fixture CLI in about 2.8 seconds. The original task receipt could no longer read the task. The worker group was empty and its reservation was retired. |
| Other work and a fresh task | The separate slow command continued through cancellation and reported after release. A new task on the same pair returned a report. |

This verifies the paired command policy and cancellation on the shipped revision. A live GUI comparison on an independent test checkout remains open.
