# T-567 — Five tasks across a shared gateway outage

On 27 December 2026, two isolated Kotel instances on one arm64 Mac ran the 1.0.57 (358) product code at `67bb0f93b08bfdee1b25fa37eaa52d181a04fa7b`. This reused one Antigravity CLI fixture with one embedded session per task from [T-566](https://github.com/kolotiloff/kotel/pull/456). Both clients used the same standalone Kotel gateway. The test severed active gateway connections and blocked all its HTTP routes, then restored them at the same address. Both clients, the gateway process and its database stayed up. The test used no live provider account.

Each batch reached five simultaneous project tasks and five CLI processes before the cut. Each project command produced a unique result. For each batch the gateway observed five launch requests and one command-result upload attempt per task.

| Scenario | Project outcome after reconnection | Agent host evidence |
| --- | --- | --- |
| About 2 seconds offline after the host generated all five replies | 5 reports, 0 failures. Each task recovered its own report. | 5 cached finals read by the original tasks, one lookup hit per task. |
| About 2 seconds offline before the gateway accepted the completed command results | 0 reports, 5 failures. | The gateway rejected all 5 uploads during the cut. After reconnect, all 5 lookups reported a cache miss. The host had generated no finals. |
| 8 seconds offline after the host generated all five replies | 0 reports, 5 failures. All automatic lookups took place during the cut. | A separate read-only lookup after reconnect retrieved each of the 5 cached finals. The original task histories still had zero reports. |

Every task recorded exactly one run. The two short outages retired the original sessions and reservations through the existing flow. The long-outage probe closed the retained sessions through the normal stop request after checking their cached replies. A fresh task completed through the same gateway and CLI after all three batches.

In the 8-second baseline run, each task spent all three lookup attempts before the connection returned. A lookup on the original release could recover a cached reply. A missing command result needed a separate delivery step.

## Candidate retest

The worker now keeps the same turn open for up to one minute of recovery. The host can confirm under its existing sequence lock that it still expects an exact tool result or progress poll. The worker sends that turn again only after this confirmation. The host's existing sequence check rejects a late duplicate. The worker then reads the reply already accepted by the host. A launch request can only use a read-only recovery query. Older hosts still answer standard cache lookups.

The same isolated pair, gateway and Antigravity CLI fixture ran the three batches again with the fixed Kotel code on both peers. The project worker and task MCP bridge used the built candidate binary.

| Scenario | Outcome |
| --- | --- |
| About 2 seconds offline after the host generated all five replies | 5 reports and 0 failures. The project recovered all five cached replies in about 4 seconds after reconnect. |
| About 2 seconds offline before the gateway accepted the completed command results | 5 reports and 0 failures. The host confirmed the five results were pending. The gateway forwarded one accepted upload per task, and the project saved all five reports in about 4 seconds after reconnect. |
| 8 seconds offline after the host generated all five replies | 5 reports and 0 failures. The project automatically recovered all five cached replies in about 2 seconds after reconnect. |

Each of the 15 tasks recorded one run, one command execution, one delivery of its command output and one report in its own history. Each batch cleared its sessions and worker reservations. A fresh task completed through the same gateway and CLI.

The outage applied to gateway connectivity while both clients stayed up. Acceptance used the test CLI and covered outages of about two and eight seconds.

## 48-second acceptance

Two additional batches used both isolated peers at `007ec7b5a44560f8617cb8a116a53f3aef602625`, the same test Antigravity CLI and the same gateway disconnect fixture. The worker and MCP bridge used a clean build of that revision. The test stopped all gateway traffic while both peers stayed up.

| Cut timing | Measured outage | Original task history after reconnect |
| --- | --- | --- |
| Before the gateway accepted the completed commands' outputs | 48.011 seconds | Five results delivered once and five reports saved within 2.567 seconds. |
| After the host had generated all five reports | 48.007 seconds | Five ready reports recovered automatically within 1.995 seconds. |

All five original tasks in each batch were still running just before reconnection. Each of the ten tasks recorded one run, one command execution, one delivery of its command output and one report. Both batches cleared worker reservations and native sessions.

The first batch recovered all in-flight work before the harness tried to queue the next batch. That new submission was refused because the harness's one-time host presence had aged past 45 seconds. The cached-reply run refreshed presence after verifying recovery. A fresh task then completed.
