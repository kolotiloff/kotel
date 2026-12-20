# T-527 — Paired Codex response delivery

## Evidence

On 1.0.46, two tasks using Codex on the Mac timed out after a verified file read on the Windows project computer. The project worker was waiting for the next agent turn. A separate attempt was refused before execution.

With temporary diagnostics on the Mac, two baseline runs succeeded. A reset occurred during polling before transmission. The original logs cannot attribute either lost reply to a specific connection. A controlled test closing the first TLS handshake reproduced a delivery failure for both a native turn and a buffered reply. See [D-566](../DECISIONS.md#d-566--recover-paired-agent-exchanges-before-delivery-t-527).

A restart also exposed a readiness delay. The Mac initially advertised no eligible agents while checking sign-in. The first attempt with only the transport change was refused. Both directions and a two-read task passed once the roster refreshed. The final candidate also announces changes in confirmed availability immediately.

## Physical retest

The Mac ran the local background client built from the 1.0.46 base with both changes and no diagnostics overlay. Windows kept the released 1.0.46 client. Each task used a fresh Codex Sol 6.2 Medium session with standard access and no API key. The task read the project version file. The times below are recorded active durations.

| Codex host | Project host | Requested reads | Verified reads | Final reports | Seconds |
|---|---|---:|---:|---:|---:|
| Mac | Windows | 1 | 1 | 1 | 13.192 |
| Windows | Mac | 1 | 1 | 1 | 19.240 |
| Mac | Windows | 2 | 2 | 1 | 18.215 |

All three tasks finished with the expected editor version. Each read produced exactly one verified start and end pair. No project writes were requested or reported. These results verify the tested paths. They cannot establish the frequency of intermittent network faults.

## Regression coverage

The transport tests count connections and HTTP deliveries. A single dropped greeting permits one successful delivery. A second dropped greeting ends the attempt. A lost acknowledgement or a non-rewindable body never causes a replay. Separate checks cover private error details and changes to the confirmed agent roster.

## Release follow-up

The [macOS Antigravity fixture](https://github.com/kolotiloff/kotel/actions/runs/50509802620/job/155851340156) returned HTTP 409. A paired regression test held the first reply open while submitting its tool result. The host still held the poll lock until the broker acknowledged delivery. This reproduced HTTP 409 before the fix.

The host now records the next expected tool result and unlocks before sending. The test accepts the matching result, rejects a duplicate after advancing to the next tool, and verifies the final reply. Three consecutive runs passed locally under the race detector. The physical timings above predate this additional change.
