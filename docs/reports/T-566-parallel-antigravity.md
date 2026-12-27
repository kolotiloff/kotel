# T-566 — Five tasks on one Antigravity host

On 27 December 2026, two isolated Kotel instances on a single arm64 Mac ran the 1.0.57 (358) code at `67bb0f93b08bfdee1b25fa37eaa52d181a04fa7b`. The project side queued and dispatched real supervisor tasks. The paired agent host used one registered Antigravity CLI fixture and a separate embedded session per task. The fixture used the built Kotel task MCP bridge for tool discovery, instructions, project files and commands. This run used no live provider account.

In each batch, all five tasks reached the running state with five distinct, simultaneously active CLI processes. Each session read its own task and a uniquely marked file from the project side before either fault was introduced.

| Injected condition | Observed outcome |
| --- | --- |
| One project command remains blocked during the observation window | Four tasks reached `done` and each saved its own report in 497 ms after the barrier released them. The fifth task was still running. The normal task cancellation reached `cancelled` without creating a report. |
| One CLI process exits with status 23 after task and file discovery | Only that task reached `failed` (219 ms). The four others were still running at that point. All four saved their own reports within 652 ms of the injected exit. |

Each task recorded one run. Each completed task recorded one report. Both batches retired the five observed CLI processes and cleared the native sessions and worker reservations in the test profile. A fresh task completed through the same Antigravity registration after both batches.

The timings describe this fixture run. Stage 1.2 remains open for failures of shared dependencies such as provider access or the gateway, and for live acceptance.
