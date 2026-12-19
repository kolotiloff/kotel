# T-525 · Download feedback and paired agent acceptance

## Installed 1.0.45

All seven personal computers reported 1.0.45. Each live check used a new restricted task and requested the first line of a project version file. A pass required a completed project command and a matching version. Durations are active task time. Token totals are as reported by the worker and include cached input. No keys were copied and no permissions or working sessions were changed.

| Agent or model source | Project | Result | Seconds | Input | Cached | Output |
| --- | --- | --- | ---: | ---: | ---: | ---: |
| OpenAI API on A, Kotel Harness | B | Pass | 6.19 | 3695 | 1664 | 44 |
| Qwen 3 4B on A | B | Pass | 26.31 | 5109 | 2504 | 790 |
| Qwen 4 35B on B | B | Pass | 25.39 | 5183 | 2587 | 78 |
| Qwen 4 35B on B, submitted from A | C | Pass | 10.53 | 5177 | 4601 | 80 |
| Grok Build on A | B | Pass | 26.08 | 70499 | 60800 | 457 |
| Codex on A | B | No confirmed agent response | 13.47 | — | — | — |
| Codex on B | A | Non-success HTTP response before confirmation | 1.55 | — | — | — |

A separate restricted OpenAI API request with Pi was rejected before task creation. External harnesses require full access. No escalation was attempted. The explicit API flag and model were confirmed in task data. The sidebar in the installed version showed a Codex label for this run. Provider billing records were not examined.

## Isolated acceptance on macOS

Codex 0.177.3 attempted the task tool but the noninteractive CLI rejected the approval prompt. After allowing only the private task MCP server by default, the official CLI read the task and the requested file. Antigravity 1.6.1 also read both using an embedded server. On the patched branch, two separate Kotel instances on a single Mac paired over loopback. Each real agent completed exactly one read and returned the fixture value. The Codex case exercised the member-to-broker direction. Agent accounts and project fixtures remained separate.

The installed version discarded the HTTP status for the reverse failure. Its cause remains unknown. The patched worker distinguishes access denial, session conflict, transport errors and other HTTP statuses without forwarding response bodies. Repeat both directions on physical machines after updating. No customer process was replaced for this audit.

## Other coverage

Team access was tested with isolated peers and simulated agents including grant, denial and revocation. No connected second team member was available. Claude was paused. The installed Antigravity was outside the old allowlist. No real team or Claude task was launched.

The update watch, controls, dictation, voice transfers, benchmarks and agent lifecycle browser checks used simulated responses in Chromium and WebKit. They cover the stationary offer, downward arrow motion with a fixed tray, cancellation, reduced motion, local and remote update states and alignment of the API status. The remote progress marker covers the full active request because the peer protocol does not report the byte transfer separately.
