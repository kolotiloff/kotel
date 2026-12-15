# T-505 · Local chat model and harness picker

## Scope

The local desktop preview groups existing selectors by endpoint in new and continuing chats. Selecting the model chooses the built-in runner when available. If an older computer only advertises an external runner for a model, the row names it explicitly. The flyout offers the available runners. The caption retains the model and harness and includes the server computer for a shared model. Local launch settings are available from the controls icon beside the Harness heading.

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
