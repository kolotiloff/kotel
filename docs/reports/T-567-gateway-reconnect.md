# T-567 — Five tasks across a shared gateway outage

On 27 December 2026, two isolated Kotel instances on one arm64 Mac ran the 1.0.57 (358) product code at `67bb0f93b08bfdee1b25fa37eaa52d181a04fa7b`. This reused one Antigravity CLI fixture with one embedded session per task from [T-566](https://github.com/kolotiloff/kotel/pull/456). Both clients used the same standalone Kotel gateway. The test severed active gateway connections and blocked all its HTTP routes, then restored them at the same address. Both clients, the gateway process and its database stayed up. The test used no live provider account.

Each batch reached five simultaneous project tasks and five CLI processes before the cut. Each project command produced a unique result. For each batch the gateway observed five launch requests and one command-result upload attempt per task.

| Scenario | Project outcome after reconnection | Agent host evidence |
| --- | --- | --- |
| About 2 seconds offline after the host generated all five replies | 5 reports, 0 failures. Each task recovered its own report. | 5 cached finals read by the original tasks, one lookup hit per task. |
| About 2 seconds offline before the gateway accepted the completed command results | 0 reports, 5 failures. | The gateway rejected all 5 uploads during the cut. After reconnect, all 5 lookups reported a cache miss. The host had generated no finals. |
| 8 seconds offline after the host generated all five replies | 0 reports, 5 failures. All automatic lookups took place during the cut. | A separate read-only lookup after reconnect retrieved each of the 5 cached finals. The original task histories still had zero reports. |

Every task recorded exactly one run. The two short outages retired the original sessions and reservations through the existing flow. The long-outage probe closed the retained sessions through the normal stop request after checking their cached replies. A fresh task completed through the same gateway and CLI after all three batches.

Automatic recovery passes when the reply is cached and the gateway returns within the lookup window. In the 8-second run, each task spent all three lookup attempts before the connection returned. The current backoff waits are 250 ms, 1 second and 4 seconds. When the original upload never reached the host, a read-only lookup cannot complete that turn. Both gaps remain open under stage 1.2. Preserve one task launch and one command execution while recovering the existing run.
