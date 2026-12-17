# T-505 · Local chat model and harness picker

## Scope

The local desktop preview groups existing selectors by endpoint in new and continuing chats. Selecting the model chooses the built-in runner when available. If an older computer only advertises an external runner for a model, the row names it explicitly. The flyout offers the available runners. The caption includes a separate model host and the name of an external runner when applicable. Local launch settings are available from the controls icon beside the Harness heading.

Changing the selection leaves saved settings untouched. At submission, a new local model and harness pair uses the existing worker registration and task snapshot mechanism. This can create a stored binding. Older named bindings and historical snapshots are preserved. The coordinator protocol and remote inventory are unchanged. A worker on another computer can only advertise selectors that it already supports.

## Verification

- The paired inventory was read without dispatching a task. A WebKit replay took 2.028 seconds. With the Mac as worker and the PC-1 model as server, the NInfer entry offered five runners. With PC-1 as worker the same model offered three. The two routes selected OpenCode and returned to Kotel on a direct row click.
- Browser fixtures covered keyboard and mouse selection, narrow navigation at 390 px, server-supplied model levels, missing levels, an explicit High selector, the old saved alias, and the first send through a shared Pi model. One fixture verifies the binding ID and the complete start request. No real project task was started.
- The initial preview exposed a spacing gap and a missing availability label in the continuation select. The revised picker measures with the compact back button hidden and tests the gap, preserves the option state and shows the compact model caption. A focused rerun of the picker took 2.095 and 2.851 seconds across the two browser engines. Chat activity passed in 4.761 and 5.501 seconds.
- Final window checks passed for benchmarks (35 s in Chromium, 39 s in WebKit), task panes (17 s and 20 s), and chat activity (5 s and 6 s). Benchmark coverage here uses UI fixtures only.
- The signed arm64 app and package were verified. Both the Mac window and its connected background client ran preview 298 built from `aec0362` after preview 297. The reservation file digest was unchanged and the client listed all five installed runners. The stable app and the PC-1 client on preview 296 were left in place.

## Reasoning parameter probe

Installed Mac CLIs were routed to an isolated local HTTP recorder. Each run stopped upon the initial request. Wall time to the request includes CLI startup. No real model generated an answer. The High column used a test-only change to runner flags or settings. The product continues to use the external clients' own defaults.

| Client | Default (ms) | High (ms) | Observed effort for High |
| --- | ---: | ---: | --- |
| OpenCode 1.19.6 | 1534 | 811 | Absent with the existing compatible provider |
| Qwen Code 0.30.0 | 750 | 475 | reasoning.effort = high |
| Pi 1.10.0 | 244 | 155 | Absent with the existing model declaration |
| Codex CLI 0.177.4 | 357 | 85 | reasoning.effort = high |

None of the four baseline requests set an explicit effort. This checks the outgoing fields for one provider configuration. It cannot establish which values a real server honors or whether they change the result.

## Picker follow-up

The scroll thumb sits against the menu edge with an 8 px gap to the option. Both menus share a checkmark. Model rows omit the unloaded and on-demand suffixes. The model tooltip reports the selected harness, runtime status and load policy where known. Manual unavailable models stay disabled for new tasks. The harness menu has no duplicate tooltip. Preview 300 still grouped reasoning buttons in the harness list.

- The first repository check took 14 min 49.13 s and found a missing English translation for the chat visibility switch. All other packages passed. The translation was added. Final Go vet passed in 0.754 s and the affected local UI package passed with race detection in 20.756 s wall time. The full suite was not repeated.
- The scrollbar and checkmark tests passed in Chromium and WebKit (2.102 s and 3.007 s). Preview 299 was packaged in 58.706 s and was superseded before launch.
- Final picker tests covered both on-demand policies, manual loading, the active harness and tooltip placement (Chromium 2.630 s, WebKit 3.753 s). Chat tests passed in 4.765 s and 5.053 s. WebKit inventory replays at 1200 and 1512 px passed in 3.251 s and 3.242 s.
- Signed preview 300 from `40680c3` built in 48.259 s. The Mac window and connected background client were verified on 300 with all five runners. PC-1 reappeared in the peer list on 296 after startup.

## Preview 301

Settings now lists Projects, Computers, Agents, Models, Permissions and Benchmarks in order. Models contains engines, model endpoints and harnesses. Agents leads directly to the agent cards. The invitation copy points to Computers. Reasoning levels open in a third menu for the specific supported runner. An ordinary click can still select the model or harness directly.

- Settings navigation, desktop and narrow layouts passed in Chromium (71.420 s) and WebKit (79.125 s). Benchmark and harness settings fixtures passed in 35.041 s and 38.566 s respectively.
- The picker tests passed in Chromium (2.742 s) and WebKit (3.778 s), including nested keyboard controls, a 390 px back button and choosing Auto after High. A WebKit paired inventory replay took 1.624 s. All four advertised choices on the unloaded manual model stayed disabled. No task was dispatched.
- Final Go vet passed in 0.779 s and the local UI race tests passed in 20.874 s. A signed Mac preview from `9a37904` took 50.105 s to package. Verified the running window path, connected background process, five runners and unchanged reservation file digest. PC-1 stayed on preview 296.
- The repeat repository check passed in 14 min 45.18 s. It began during the settings work. The final picker changes were covered separately by the targeted checks above.

## Preview 302

The workspace selector precedes the project. Model search includes a source selector. Agent limits can show groups by computer without combining readings for the same account. Reopening the overview returns to local limits. Progress summaries, status labels and native read reports no longer insert middle dots. No archived data was rewritten.

| Check | Chromium | WebKit |
| --- | ---: | ---: |
| Model selection and first send | 3.032 s | 4.283 s |
| Project, limits, settings and narrow layouts | 72.804 s | 79.709 s |
| Chat activity | 4.880 s | 5.645 s |
| Task panes | 16.793 s | 21.702 s |
| Benchmark interface | 35.932 s | 39.390 s |

- The desktop inventory replay took 1.667 s in WebKit. Go vet took 0.854 s. The local UI and local agent race tests took 20.920 s together.
- The repository check passed in 15 min 4.52 s. It began before the last UI changes, which were tested separately. Packaging signed Mac preview 302 from `b6b01db` took 48.691 s. The window and background client switched successfully and the reservation digest stayed unchanged.

## Preview 303

The computer names in the sidebar, limits, permissions, sharing settings and benchmark pickers use the network name. The general new task starts with all sources. A computer shortcut or workspace change initially filters by that computer. The local model groups precede the cloud groups. Each group uses only the worker's available routes. The source selector stays visible when only the worker is available. In the chat footer the source name appears only when different from the workspace. The built-in runner is implicit. A selected external runner remains visible when the model name is truncated.

- A WebKit replay of the paired inventory took 2.143 s. It exercised both entry points, all sources, local and shared choices, a worker with only its own models and a narrow layout. The PC worker still advertises only saved routes. No live task, remote upgrade, or public release was part of these checks. T-506 describes the separate agent location proposal.
- The model picker checks passed in Chromium and WebKit in 3.647 s and 5.131 s. The benchmark views passed in 35.502 s and 39.842 s. The task panes passed in 17.360 s and 21.958 s.
- A layout assertion still expected search alone to span the menu. The revised test checks the combined search and filter width against the option and scrollbar, plus alignment and separation. The project and limits suite passed in 72.840 s and 82.466 s.
- Go vet took 0.821 s. The local UI race tests took 21.681 s. Packaging the signed Mac preview from `819f3a9` took 60.46 s. The window and background client reopened on 303, the reservation digest was unchanged and the previously loaded on-demand model was restored.

## Preview 304

For a task on this worker using a network model, the sidebar uses the host ID from the saved endpoint. The current roster name takes precedence over the saved name. The task stays under the workspace computer. A direct local run, a missing snapshot and an inconsistent peer binding do not add a computer prefix. The window receives display metadata only. A peer that does not advertise the task's model source still shows the original task label.

- The two snapshot tests took 3.214 s including compilation. Model selection and local and shared sidebar captions passed in Chromium (3.708 s) and WebKit (5.458 s). These tests use fictional conversations.
- Go vet took 1.809 s, selected core race tests took 25.341 s, and the local UI race suite took 24.330 s. The full repository suite was run earlier in the session as recorded under preview 302.
- Signed Mac preview 304 from `4bfb088` took 43.258 s to build. The running window and background client were verified. The client reconnected with an unchanged reservation digest. Restored the idle local on-demand model after the switch. A read-only comparison of two completed tasks against the paired roster took 0.422 s. The first had no separate source. The second matched the remote peer. No new model task was sent.
- Final project, sidebar, agent limits, settings and narrow layout checks passed in Chromium (72.481 s) and WebKit (80.517 s).

## Computers, models and a separate agent host

Private preview 305 (`7ba0d47`) groups providers under each computer and lists Kotel first. A selected agent host is pinned separately from the project. The first experimental personal-network path uses the registered cloud Codex installation with sharing disabled by default. The local Codex CLI harness is a different installation. Unavailable cloud choices explain their requirements. Older clients can continue using same-computer routes.

The isolated paired trials ran the real 0.177.3 executable against a scripted local provider. The workspace had no Codex installation. Read, edit, command and report ran against the project. The same-named file on the agent host stayed intact. Both directions accounted for the scripted 100 output tokens. The direct trial took 0.96 s (2.007 s including the fixture) and the forwarded trial 1.78 s (3.846 s including the fixture). These timings exclude real cloud inference. Disconnect and restore checks took 3.829 s in Chromium and 5.634 s in WebKit. No live account, remote deployment or Windows desktop acceptance. Other cloud adapters, account limits, long-session continuity and attachments remain open.

The baseline and intermediate repository checks took 15 min 5.17 s and 15 min 14.74 s. A further repository check before the final policy and order edits took 15 min 11.10 s. The preview 305 focused race checks took 140.26 s with a short socket directory, following a path length failure. Vet took 2.085 s. Mac and Windows package builds took 82.24 s and 18.524 s respectively. The Mac switch took 2.535 s.

## Model order

Preview 306 (`e213686`) follows ordered endpoint IDs instead of the first saved agent for a model. Previously a used network binding could appear before unused models regardless of their order on the source. The local default follows database insertion order. A legacy host still supplies its own list, which may be alphabetical. Drag a model's text or use Alt+Arrow in Settings → Models to override the list per computer. A remote override is private to the viewer. A new endpoint follows the saved rows.

The store test reopened the database after a manual change, rename and insert. Duplicate, incomplete and unknown-source requests were rejected. Two isolated clients verified owner propagation and independent viewer order in 7.505 s including compilation and the store test. A WebKit inventory replay took 1.040 s. Searching for Codex included three local models offering the Codex CLI harness and five disabled cloud choices in the selected peer group. The cloud count was checked within its provider. The live Mac inventory showed the smaller model first even while the second model was loaded.

| Desktop check, seconds | 305 Chromium | 305 WebKit | 306 Chromium | 306 WebKit |
|---|---:|---:|---:|---:|
| Composer and picker | 3.567 | 5.360 | 3.858 | 5.568 |
| Project split, settings and statistics | 72.794 | 82.945 | 75.891 | 86.787 |
| Task panes | 17.176 | 22.081 | 22.978 | 30.797 |
| Workspace | 2.469 | 3.467 | 4.642 | 6.891 |
| Benchmark UI and harness settings | 35.511 | 38.543 | 35.572 | 38.842 |

Both engines passed the 306 picker, keyboard reorder and drag checks. Final vet took 2.593 s and the targeted UI, supervisor and core race checks took 117.02 s. Signed arm64 Mac and amd64 Windows packages passed verification in 79.35 s and 31.850 s. The private Mac switch took 4.075 s. The window and background client both reported 306, the broker reconnected, the reservation digest stayed unchanged and the idle Qwen 3 model was restored. The Windows package was not deployed. The paired client remains on 296. No public release.
