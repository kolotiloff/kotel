# T-506 · Separate project and cloud agent computers

## What runs where

Choose a project computer, then an agent computer from the model picker. The project computer keeps the folder, task lock, receipt, tool process and command policy. The agent computer runs the selected signed-in CLI for one decision at a time in a fresh temporary directory. The task history and tool definitions travel with each request. Project text and tool outputs can therefore reach the selected provider. The sign-in stays on its host. Each step uses a fresh CLI process, so the timings below include startup and repeated context.

The host owner controls all supported cloud accounts with one switch in Permissions → My Network. The switch covers their configured sign-ins and quotas, including a later sign-in. Earlier individual permissions remain as saved until changed. The first click on a partial switch disables all grants. Local model visibility remains independent. A change of network clears grants. The worker will not choose a different provider or computer after a refusal. A host with an unverified CLI version stays unavailable.

## Live run on December 15

Both computers used signed private preview 307 from `68932f739806b25f551c8207cddac1cdec3dfc06`. Each test opened a new task from the MacBook for PC-1 with a MacBook agent. The project registration was FPVKD. The test used one Windows command to create its own temporary file, write and read a marker, replace it, check the result and remove the file in a finally block. The command did not edit project files. Each report identified a different temporary file on Windows. Each task had one command start and end, two recorded model decisions and a verified report. Antigravity was absent from PC-1. MacBook grants were restored after each use. No Claude login or change to its paused state.

| Agent on MacBook | Model | PC execution | Sent to report | Sent to acceptance | Input incl. cache | Cached | Output |
|---|---|---:|---:|---:|---:|---:|---:|
| Antigravity 1.5.31 | gemini-4-hydrogen-medium | 23.114 s | 24.937 s | 2.674 s | 35,657 | 0 | 2,685 |
| Codex 0.177.3 | gpt-6-luna, high | 16.950 s | 19.372 s | 2.130 s | 24,382 | 0 | 346 |
| Grok Build 2026.12.10-bbb5732 | composer-2.5 | 31.291 s | 35.469 s | 1.236 s | 31,675 | 9,984 | 2,182 |

PC execution comes from the returned run duration. Sent, acceptance and report times use the origin's event timestamps at millisecond precision. Polling first saw completion after 26.189 s, 20.168 s and 36.199 s respectively. Delivery and scheduling overlap. Event arrival intervals cannot isolate tool time. These three different models ran one functional check each. The figures do not establish a speed ranking.

## Step timing and repeatability

Preview 308 from `2f258ab54677bbdbff82b13879c629f7c2f748b0` records agent invocation time and the entire request round trip. Both are measured with elapsed clocks. The difference includes forwarding, queueing and serialization. It cannot measure pure network latency. Tool execution happens after a decision returns. Missing measurements stay blank in old data.

| Two isolated clients, real Codex executable and scripted provider | Read | Edit | Command | Report | Test |
|---|---:|---:|---:|---:|---:|
| Project starts, agent elsewhere | 563 / 566 | 50 / 53 | 49 / 51 | 46 / 49 | 1.57 s |
| Agent host starts, project elsewhere | 561 / 564 | 50 / 53 | 46 / 48 | 57 / 61 | 1.09 s |

Step cells show agent / round trip in ms. The second test checked timing in the relayed history. Only the project copy changed and only that computer produced the test marker. The provider observed zero native host tools. A configured sample MCP server did not run. Both test clients ran on macOS.

## Live timing check on preview 308

MacBook and PC-1 confirmed background version 1.0.43-preview.308. The Mac window also ran 308. The Windows window was not independently inspected. A fresh Codex task repeated the temporary-file check. It reached acceptance in 1.438 s, recorded 14.899 s of PC execution and returned a verified report 16.574 s after submission. The polling client saw completion at 18.192 s. Usage was 24,382 input tokens, zero cached and 324 output.

| Decision | Agent | Round trip | Difference |
|---|---:|---:|---:|
| Request Windows command | 8.226 s | 9.247 s | 1.021 s |
| Submit report | 4.393 s | 5.174 s | 0.781 s |

The same measurements were present after reopening the feed. The first row times the decision to issue the command. Its execution was a separate event. The two round trips total 14.421 s, leaving 0.478 s for all other worker activities combined. The final check showed all temporary Mac permissions off and no running PC workers.

## Checks

| Check | Elapsed |
|---|---:|
| Standalone signed-in decision, Antigravity / Codex / Grok Build | 6.116 / 5.434 / 11.662 s |
| Standalone directory read and write refusal, Antigravity / Grok Build | 11.703 / 8.541 s |
| Paired scripted command lines, Codex / Antigravity / Grok Build / Claude Code | 0.40 / 0.48 / 0.41 / 0.42 s |
| Settings and narrow layouts, Chromium / WebKit | 72.700 / 82.796 s |
| Model selection and dispatch, Chromium / WebKit | 3.742 / 5.703 s |
| Chat events and step timing, Chromium / WebKit | 5.043 / 7.698 s |
| Full check during development | 15 min 41.27 s |
| Preview 308 vet / focused race tests | 2.237 / 35.261 s |
| Build 307, macOS / Windows | 52.416 / 20.584 s |
| Switch Mac / paired PC update to 307 | 2.244 / 261.86 s |
| Build 308, macOS / Windows | 67.13 / 18.908 s |
| Switch Mac / paired PC update to 308 | 2.249 / 279.71 s |
| Grant revocation, attachment, provider, coordinator and policy race checks | 21.078 s |
| Session identity, duplicate continuation and queued cancellation under race detection | 1.72 s |

The grant tests retained the worker snapshot, revoked each host grant, then required a refusal from the host. The core tests covered a missing peer frozen during reconnect, a future limit reset, the correct receipt for an attachment, idempotent continuation with a narrower access setting and cancellation before dispatch.

The first real Codex probe stopped before the turn because the account had a notification program configured. A process-only override disables notifications for network decisions. The config check is still mandatory. The first reverse fixture used an unversioned developer executable and was rejected by the minimum client check. The signed-version fixture passed. The full check started before the last changes. The affected paths were rerun separately.

## Live continuation and reverse direction on 308

A MacBook Codex continuation using standard access returned the previous Windows marker with no new command. Elapsed time to report was 8.118 s and polling observed completion at 8.347 s. Agent time was 5.583 s of the 6.392 s round trip. All three decisions remained visible. The temporary grant was removed.

The owner enabled PC-1 sharing. Codex on PC-1 used the MacBook workspace for one command that created, read, replaced, checked and removed its own temporary file. The report contained the expected Darwin marker. The Mac recorded 15.217 s of activity and 15.334 s from submission to report. Polling observed completion at 16.216 s. Usage was 23,451 input tokens, zero cached and 331 output. The command decision took 7.994 s of 9.782 s round trip. The report decision took 3.770 s of 4.590 s.

PC-1 reported Grok Build 2026.12.10-878bda3 in 3.700 s. The version differs from the tested build. The Windows acceptance task confirmed the version, then automatic approval review rejected the PowerShell command before either temporary-folder test ran. Time to report was 69.039 s and polling saw completion at 70.590 s. No new version was enabled.

## Group permission checks

Chromium and WebKit exercised partial grants, group disable and enable, refused changes, navigation and equal switch right edges at 1150, 520, 390 and 320 px. First pass took 72.216 and 80.923 s. The final copy review and functional rerun took 71.940 and 81.093 s respectively.

## Private preview 309

Both background clients confirmed 1.0.43-preview.309 from `dffb115ef834f8954fb4c6b3fefef088044c375a`. The Mac window matched. The Windows window was not independently inspected. All Mac grants stayed off and PC-1 still advertised Codex. With PC-1 Codex and a MacBook project, a fresh task returned the correct Darwin marker after one command. The reopened history retained the agent computer, two decisions, one command start and end, and one report.

| Check | Elapsed |
|---|---:|
| Focused tests with default temporary path, control socket setup failed | 23.243 s |
| Focused race tests using the project's short temporary path, passed | 19.220 s |
| Group permission rollback / server change / four paired providers | 1.57 / 1.87 / 14.46 s |
| Paired Codex / Antigravity / Grok Build / Claude Code fixtures | 3.64 / 3.60 / 3.59 / 3.63 s |
| Full check during development, passed, including laptop sleep | 50 min 13.70 s |
| Signed builds, macOS / Windows | 77.81 / 19.127 s |
| Mac switch / first Windows send rejected before roster sync | 3.389 / 1.346 s |
| Transfer interrupted by lid closure, failed without installation | 38 min 26.46 s |
| Confirmed Windows update after wake | 277.58 s |
| PC-1 Codex on MacBook, submission to report / active / observed | 16.210 / 16.199 / 17.230 s |
| Command decision, agent / round trip | 8.744 / 9.628 s |
| Report decision, agent / round trip | 4.943 / 5.756 s |

The final task used 23,444 input tokens, zero cached and 436 output. Each new transfer followed a definite refusal or terminal failure, a fresh readiness check and confirmation of the old version with no package left in the queue.

## Remaining acceptance

- Verify isolated tool restrictions for the PC-1 Grok Build version before enabling it. Repeat the Mac workspace test with that sign-in.
- Claude Code 2.1.346 was tested with scripted output only. The owner has no active sign-in for this check. Verify live isolation and account behavior before a general release.
- Exercise cancellation and continuation during a real network interruption, two independent sign-ins and an exhausted account. Preserve the original project and avoid replaying side effects. Check image delivery and the separate shared local model path. Do not treat the synthetic tests as proof of those live scenarios.
