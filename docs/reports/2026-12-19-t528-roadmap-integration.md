# T-528 — Combined continuation and window checks

The integration starts at 1.0.47, build 348 (`4db0823b`). Two pending changes were reviewed against the shipped version.

- [T-521, #411](https://github.com/kolotiloff/kotel/pull/411) at `e280c6fe7d0a04a00bdd0506cb2700441d415062` supplies coordinator model selection and command timing. Reapply the behavior using the current continuation and network paths. Keep newer provider bindings and access checks.
- [T-522, #412](https://github.com/kolotiloff/kotel/pull/412) at `652557eecdb6a8a949e74247e10f7daaa62f70b3` predates the shared progress arrow in T-525. Reuse that arrow in the remaining installation dialog and retain the existing motion checks.

## Local checks on macOS

The core and MCP tests passed under the race detector. A follow-up uses the saved conversation, provider, executor and permissions. An omitted model keeps the selection. An identical operation is idempotent. A conflicting retry, mid-turn switch, change of provider or replacement of a local model is rejected. Tasks with a separate agent or API host require omission of the model. No physical peer or paid call was used for these checks.

Chromium and WebKit passed the focused controls, dictation, update-watch, benchmarks, chat-work and project-split checks. These cover the Whisper Tiny transfer, hover cancellation, stationary available updates, computer rows, notifications, Harness downloads, installation, restart, error and retry. With reduced motion the arrow stays still. The dialog keeps the same SVG across progress updates. In WebKit the 18 px icon and label shared a vertical center with an 8 px gap in both themes at 600 and 1100 px. The port-change fixture closes the first page before opening a fresh one to avoid polling during navigation. It still checks for page errors and restored preferences.

Command counters stay hidden for the first five seconds. At 5, 20 and 80 seconds the tests check compact labels, alignment and chevron placement, including the split project view.

These changes are under review separately from the published release. All ten [hosted checks](https://github.com/kolotiloff/kotel/actions/runs/50524968536) passed on [#418](https://github.com/kolotiloff/kotel/pull/418) at `ec9bac5cdb0767db5aa16c60f21b4cdc7989966e`, including both Mac jobs and the Linux cross-build.

The complete macOS window suite passed all 26 groups on each of Chromium and WebKit.
