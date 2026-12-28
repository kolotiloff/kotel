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

## Automatic host status after reconnect

The earlier fixture published presence once at startup. This run used the normal presence, inbox and task scheduling loops on both isolated clients, with the same gateway and Antigravity test CLI. The worker and MCP bridge ran a build of the candidate. The fixture waited for both clients to learn their paired membership before submitting the five tasks.

The gateway was offline for **48.033 seconds** while the five command results were pending. The host status expired during the cut. After reconnect, the project saw the host available in its window roster in **1.688 seconds**. The first submission of a new task was accepted at **1.693 seconds** and completed through the same agent host. No fixture code published presence, refreshed the roster or ran the scheduler directly.

All five original results reached their own agent sessions once. The reports appeared in their original histories within **3.136 seconds**. The gateway recorded five original launches and one fresh launch. All six tasks kept one run and one report each, and their sessions and reservations cleared.

The ordinary presence loop now wakes after the first successful inbox request following a failed request on the same connection. It takes one more snapshot after a network interval so the roster can include peers that published just after the first snapshot. Normal reporting continues on its existing cadence.

## Parallel failure isolation

Two batches ran on the same isolated pair, with the Kotel code at `a0659569a87912ee7ad08655f82fcd506e64ddcc`, the shared gateway and the Antigravity test CLI. Each batch reached five concurrent CLI processes with one in-flight project command per task. The gateway stayed available to both clients.

For the refusal, the host withdrew a model grant used only by the affected task, then received that task's command result. The ordinary host permission check returned HTTP 403. The project task history displayed «Компьютер агента отклонил запрос (HTTP 403)» with guidance to check access, sign-in and CLI compatibility. The four other tasks were still running when the refusal was recorded. All four saved their reports within 794 milliseconds of releasing the affected task's command.

For the timeout, the gateway held the completed command's result upload and read-only recovery requests for just one session until the worker's configured deadlines expired. The four other tasks saved their reports in **1.015 seconds** while the affected task kept waiting. After **2 minutes 30.178 seconds**, that task failed with «Компьютер агента не ответил вовремя». This interval covered the 90-second exchange deadline and one minute of read-only recovery.

All ten task histories recorded one run and all ten project commands executed once. The two affected tasks had one failure and zero reports each. The other eight had one report each. The project sent one command result per task without repeating either failed operation. Every native CLI process, session and worker reservation cleared. The local check script passed with focused race tests for refusal diagnostics, command timeout reporting and parallel native sessions. The historical shared failures and live provider acceptance remain open.

## Parallel HTTP 502 and 409

Four batches used the same isolated pair, shared gateway and Antigravity test CLI. The product code matched `a0659569a87912ee7ad08655f82fcd506e64ddcc`. All five tasks in each batch reached separate CLI processes with a project command in flight. Each injected fault applied to one session and left the gateway reachable for the other four.

Kotel distinguishes a local 502 caused by a transport failure from an explicit HTTP 502 response received over the network. The host also has several independent reasons to return 409. This check exercised the host's sequence validator after a command completed. The historical reports lack the corresponding transport and host details, so the original incidents remain open.

| Fault on the affected session | What the gateway and host observed | Affected task history | Four other reports |
| --- | --- | --- | --- |
| Connection closed after the host prepared the reply | One result upload reached the host. The next read-only lookup recovered the cached final. | One normal report within 906 ms. No failure entry. | Within 840 ms. |
| Connection kept breaking after the host prepared the reply | One result upload reached the host. All 16 read-only lookups were cut during the recovery window. | «Соединение с удалённой моделью прервано (HTTP 502)» after 60.329 seconds. No report. | Within 1.024 seconds while the affected task waited. |
| Gateway explicitly returned HTTP 502 | The fixture sent an HTTP 502 response and the worker made no lookup or repeat upload. | «Сервер в сети Котла вернул ошибку HTTP 502». No report. | Within 648 ms. |
| Wrong sequence on one result upload | The host returned HTTP 409 with «Неверный номер запроса» before handing the result to the CLI. | «Компьютер агента не подтвердил порядок сообщений (HTTP 409)» with guidance to check the task before continuing. No report. | Within 903 ms. |

Each duration is measured from releasing the affected task's project command. All 20 tasks recorded one run, one command execution and one command result submission each. The 16 unaffected tasks and the recovered task each had one report. The three terminal failures each had one failure entry. Every CLI process, native session and worker reservation cleared. The local check script passed with focused race tests for error classification, cached replies and sequence checks.

## Paired MCP discovery and long clarifications

The same isolated pair used the Antigravity test CLI and the built Kotel task bridge. The product code matched `a0659569a87912ee7ad08655f82fcd506e64ddcc`. The control used the configured stdio MCP bridge to reach the agent host's real `kotel_task` endpoint. Project file access used only `kotel_task.read_file`.

| Startup condition | Result in task history |
| --- | --- |
| The CLI exits cleanly without starting the MCP bridge | `mcp_unconfirmed`. Kotel observed no MCP connection for the task. |
| The CLI initializes MCP and exits before requesting tools | `mcp_initialized`. Kotel observed initialization but no tool list. |
| The CLI receives a tool list including `read_task` and exits without calling it | `mcp_tools_listed`. The list was sent but the task was never read. |
| The CLI exits with a nonzero status before connecting | A generic task failure explains that the agent did not confirm completion through project tools. The history omits the discovery stage. |

Each startup case recorded one failed run, no report and no automatic restart. The valid discovery response included `read_task`, `read_file` and `run_command`.

The test submitted **22,380 UTF-8 bytes** (13,308 characters) through the ordinary owner message action in three cases. It continued a completed task, explicitly continued the task that had failed before its first MCP read, and sent a note while a project command was still running. In every case the second run kept the original task ID and received both the full clarification and the 17,103-byte original assignment. The new instruction began on the first page. Reading all ten pages and following the byte offsets reconstructed the text byte for byte, including its final line and multibyte characters.

The resumed run after the MCP failure produced a valid report on the original task. The run handling the note saw the first run's held draft and saved one final report for the updated task. The local check script passed with focused race tests for task startup, MCP evidence, continuation and pagination. Discovery and pagination in a live provider session, and more specific diagnostics when the CLI exits early with an error, remain open.

## Early CLI exit and MCP history

The same isolated pair used a rebuilt Kotel binary, the shared gateway and the Antigravity test CLI. The test CLI used the configured stdio bridge for MCP requests and exited with code 1 at each selected stage. The project history recorded the following results.

| Last observed stage | History message |
| --- | --- |
| No confirmed connection | «Задание не прочитано. Котёл не зафиксировал подключение к MCP этой задачи.» |
| MCP initialized | «Агент подключился к MCP. Отправка списка инструментов не подтверждена.» |
| Tool list including `read_task` sent | «Котёл отправил список инструментов с read_task. Агент не прочитал задание.» |
| `read_task` returned successfully | The ordinary execution failure. Task history records the nonzero exit. |

The first three messages were checked by passing the recorded failures through the window's formatter. Each failure had one launch, one outcome and zero reports. Sessions and worker reservations cleared. The three clean exits before a task read still gave their respective MCP messages.

The paired test also delivered all 22,380 clarification bytes and the original 17,103-byte task through ten pages in each of the three continuation and note paths. A task that failed before reading resumed on explicit continuation and saved its report. The live provider session remains deferred.

## Coordinator note during a gateway outage (T-570)

The owner requested one change covering both the active-run checkpoint and gateway recovery in [PR #460](https://github.com/kolotiloff/kotel/pull/460). The isolated two-client fixture uses a TLS gateway and the actual worker MCP executable. It sends a coordinator note during a 48-second disconnect and interrupts the upload of a workspace command result from an existing Antigravity CLI session.

The standalone note branch delivered the note to a direct remote executor, while its paired CLI path stopped with HTTP 502. With gateway recovery included, the host confirms the original pending result after the reconnect. The original CLI process reads one note, acknowledges it, makes the corrected write and publishes one report. The fixture checks one session launch and one task run. It separately verifies direct remote delivery and repeats the coordinator operation ID after acknowledgment. The original remote run still has one note and one report. The tests use a CLI fixture and a disposable project pair; working clients and live models are outside this run.
