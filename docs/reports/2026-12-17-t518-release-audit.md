# T-518 — Kotel 1.0.43 release audit

## Scope and scoring

The starting change set from v1.0.42 to a1f05767 contained 263 changed paths including tests and documentation. The review mapped package dependencies across the repository, checked the release delta and traced the high-impact paths below. The test inventory counted 1,275 Go test declarations across platform build tags. That number is not a run count. This is a risk-based code review with automated checks. It does not claim line-by-line coverage or a live run on every platform.

Scores are engineering judgments after the fixes. A 9 indicates a contained boundary with failure and recovery evidence, 7 indicates a functioning boundary with significant remaining cases, and 5 indicates expensive coupling or a gap in a critical control.

| Area | /10 | Evidence and remaining work |
| --- | ---: | --- |
| Architecture | 8 | The store owns durable state. The supervisor owns execution. The broker transports requests. Per-harness adapters handle protocol differences. The supervisor and window still pull many packages together. |
| Process and task lifetime | 8 | Checked reservation ownership, non-replay on interrupted streams, worker pinning and process containment. A native Mac guard test reaped a wedged child, checked one replacement, explicit quit and parent loss with the pipe held open. Long idle soak on other hosts remains separate. |
| Network and queues | 8 | Reviewed the durable outbox, watch traffic, paired inference and transport error mapping. A committed request with an unknown result must stay unknown. Follow up on tail latency with simultaneous status delivery and model traffic. |
| Permissions and privacy | 8 | Separate personal and team provider lists are empty in production. Reviewed stale grants and the host and coordinator checks. Sharing local inference remains independent. Preview suppression is heuristic. A second live team network is still needed. |
| Harness integration | 7 | Process supervision and event matching are shared. Tool streams and argument mapping stay with the adapters. File delivery on smaller models and the cost of repeated verification remain open. Experimental prompts stay outside the release. |
| Window maintainability | 6 | Picker and chat scenarios have coverage in two browser engines. The main script exceeds 13,500 lines. Extract the picker and progress rendering independently behind their existing tests. Structured diagnostic codes would reduce dependence on message wording. |
| Update path | 8 | Inspected signed build ordering, pinned runtimes, active work and update cancellation. The signed upgrade matrix must pass for the actual candidate. A queue alone is not a blanket installation lock. |

## Issues reproduced and fixed

1. A diagnostic split between two writes lost its category. The reader now keeps a prefix selected from fixed constants. Tests cover every split, single-byte writes, empty fragments and unrelated input. No raw error stream is persisted by the classifier.
2. Owner command previews could expose assignment values on later lines, environment wrappers and basic authentication arguments. A stripped URL or assignment could also expose its last component in the short action label. Regression cases check both owner and non-owner events, including a normal unbuffered invocation.
3. When browsing a different model, the harness check depended on the global selection. The model row now supplies the current or default route to the submenu. An unselected model shows its built-in default when present. Previewing it leaves the draft untouched. The regression failed with zero checked items before the change and passed in both engines after it.
4. The Windows source scan found a path from file opening to the affected string conversion in [GO-2026-5024](https://pkg.go.dev/vuln/GO-2026-5024). The task reference limit reduces exposure. The finding does not demonstrate exploitation. Updated x/sys to v0.44.0 and the source minimum to Go 1.25.0 as required by that dependency. Updated the imported curve library to v1.1.1 for [GO-2026-4503](https://pkg.go.dev/vuln/GO-2026-4503), which had no detected call to the affected function. No module was added. The follow-up source scans found no reported vulnerabilities on macOS, Windows and Linux for amd64 and arm64.

## Verification boundaries

Cross-compilation checks compilation only. The browser fixtures use fictional data. Native update verification, signatures and public feed availability belong to the release workflow and must be checked for the exact main revision. No working chat, device installation or model request is required for the audit. The release does not close open performance or long-duration acceptance work.

The minimum compiler passed module verification, formatting, vet and the focused Go regression tests on the Mac. The current compiler passed the four-target build and test-binary compilation script. The model selection regression passed in Chromium and WebKit. The native Mac guard check passed with strict compiler warnings. Check the integration request for the full race and window suites, then the release run for packaging and installation results.
