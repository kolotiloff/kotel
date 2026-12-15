# T-510 and T-498 — Windows command execution and delivery during updates

Private acceptance, 15 December 2026. See the [timing ledger](2026-12-15-t510-windows-queues.csv). No public release.

## Windows command execution

On PC-1, the isolated Codex CLI 0.177.4 harness with Qwen4 on NInfer failed the in-memory proof on preview 320. Both command events failed. The readiness query returned `notConfigured`. The task ended in 14.218 s including 11.430 s on the worker, with three model calls.

The harness intentionally starts without the owner's configuration. It had no explicit Windows backend and omitted SystemDrive. The [launcher in 0.177.4](https://github.com/openai/codex/blob/rust-v0.177.4/codex-rs/mxc-sandbox/src/transport.rs) requires SystemDrive and LOCALAPPDATA. The earlier generic Unicode error could not identify the missing field. The [readiness handler](https://github.com/openai/codex/blob/rust-v0.177.4/codex-rs/app-server/src/request_processors/windows_sandbox_processor.rs) can report ready based on the selected backend alone. Verify with a real command.

The worker now supplies the host drive and selects MXC for execution and readiness. The credentials, configuration and writable project scope stay separate from personal CLI sessions. The change runs no setup, does not modify Windows policy and never retries in a weaker mode. Windows must support MXC.

## Queue behavior

Only the network loop selects durable messages, applies receipts and advances the inbox. One package part may be in flight separately. The existing rules still determine which task and version messages can pass it. Update operations, unknown kinds and dependent messages remain barriers. The next part waits for a receipt. A full mailbox is skipped until the next regular tick. A shutdown joins the pending transfer. Unconfirmed messages retain their original operation IDs.

A test broker withheld the first upload while a version request and response completed in both directions. The test then released the transfer and checked order and acknowledgements. A second test cancelled while the first part was held and verified both parts remained queued. Both cases passed twice with the race detector.

Version receipts now separate the broker interval from the local wait after the inbox response arrives. Broker timestamps use the same clock at both ends. Older brokers may round enqueue time down to the second, so the broker figure is an upper bound. Missing or inconsistent timestamps yield no estimate. These intervals exclude the network trip back from the broker.

## Acceptance observations

Diagnostic preview 321 on PC-1 used eda545e. The backend reported ready in 619 ms. The fixed workspace echo passed in 212 ms. In a fresh scheduler exercise the model ran 22 successful shell calls and six unsuccessful ones in 35 steps. It passed 8/8 functional checks in 174.982 s (176.505 s of worker time, 180.333 s observed). It failed the separate integrity gate with one unexpected entry, no damaged fixed files and no missing or invalid required files. The grader records counts only. Neither the entry's identity nor its creator is known. Keep this a partial result. No scoring rules changed.

The Mac wall clock jumped by hours during the model load and the load recorded 135.931 s on the monotonic clock. Exclude both values from the comparison of command times. The first attempt to select the newly loaded model found an incomplete roster and started no task. The matching host, harness and model were confirmed before submitting the trial. The Mac switched from 318 to 322 with no local worker running and the same reservation digest. One version query immediately after restart returned no record. The initial package preflight stopped before a send. The next check confirmed a current roster, no queued package and no pending query before sending.

The sender on preview 318 delivered diagnostic 321 to PC-1. The sender on 322 (35b69b6) delivered the standard package with the new upload scheduling. The six requests during each transfer used the same coordinator version operation. The first transfer overlapped up to three other tasks. There were none during the second transfer. These are operational observations, not isolated throughput measurements.

| Sender | Recipient package | Median total | Median until local departure observed | Median peer processing | Range |
|---|---|---:|---:|---:|---:|
| 318 | 321 | 6.590 s | 2.110 s | 72.5 ms | 4.645–8.851 s |
| 322 | 322 | 1.592 s | 0.771 s | 71 ms | 1.575–2.617 s |
| 323 | 323 | 1.609 s | 0.788 s | 71 ms | 1.290–3.689 s |

After receipt, replies in the first post-change series waited 0–2 ms before processing on the Mac. The second series waited 0–91 ms locally. These six-sample medians describe the version operation during a transfer. They do not measure model response time. On 323 the slowest observation had a broker upper bound of 3.234 s and 1 ms of local waiting. Keep tracking the slower deliveries. No central server was upgraded.

Standard preview 322 passed the independently computed 51-row SHA-256 proof on PC-1 in 18.144 s including 15.451 s on the worker. The Mac received the report and step details, including two successful commands and two command errors. Preview 323 (e6c162d) includes the two additional chat start types with explicit access or attachments. The ordering test covers five types of start followed by cancellation, an update barrier and a version request.

Standard preview 323 repeated the in-memory proof successfully in 20.856 s including 17.328 s of worker time. The feed recorded four calls, two successful commands, one command error and the final report. After the check PC-1 reported no active workers and only Qwen4 on NInfer loaded. The Mac package outbox was empty.

The three PC-1 deliveries and confirmations took 277.908, 248.866 and 272.883 seconds. The clients showed no connection warning in 91, 83 and 90 samples respectively. Sampling cannot exclude brief interruptions. The second Mac restart also required waiting for the roster to populate before sending. The final background clients confirmed private preview 323. The Windows foreground window was not verified.

## Verification

The full check on the 322 source passed all 19 packages with tests. The elapsed wall time includes a host clock gap. Package durations are in the ledger. After adding the two chat start types, focused core and supervisor race tests passed, including full mailbox, permissions, attachments and cancellation. Final vet and compilation of binaries and tests passed for macOS arm64 and amd64, Windows amd64 and Linux amd64. The complete script was not repeated for the last two start types. The first two attempts at the held-upload test lacked a peer in the simulated roster. Adding the test host explicitly fixed the fixture. A clock-skew test exposed second-level truncation of the enqueue time, corrected for new brokers.
