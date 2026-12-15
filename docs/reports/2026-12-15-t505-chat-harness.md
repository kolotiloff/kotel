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
