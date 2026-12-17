# T-510 — A child can outlive a timed-out check

## Reproduction

A private macOS test ran two bounded Python checks in parallel under one shell. Both traversed a three-node cycle with a sleep and an independent five-second end time. The tool deadline was one second. One arm had both checks honor normal termination. In the other arm the second check ignored that signal. The test recorded their process groups and checked group occupancy after the tool returned.

| Case | Before, return | Empty within 200 ms | After, return | Empty within 200 ms |
| --- | ---: | --- | ---: | --- |
| Both honor termination | 1018 ms | Yes | 1048 ms | Yes |
| One ignores termination | 3039 ms | No | 3066 ms | Yes |

Before the change, the second group became empty only at the fixture's own end, around 5.1 seconds. Waiting for the shell and draining its pipes did not guarantee that the other process had stopped. The test reproduced the problem in a disposable directory without touching a live task. It does not establish the cause of any earlier incident on another computer.

## Scope of D-529

For a cancelled short-lived command on Unix, take an extra snapshot before the existing group termination. Record non-leader members only if the launch observation still matches the original leader on the same boot. If the shell exits first, allow the rest of the same two-second grace period. After waiting for the shell, force termination of the remaining group only when at least one original child still matches and every visible member is accounted for.

Skip this fallback on snapshot failure, boot change, a visible leader PID, a group change, an unexpected member or a changed start token. A process that detached before observation is outside its scope. This is best-effort cancellation. The command stays cancelled or timed out. No retry, completion proof, task release or registry change follows from this observation. Windows retains its job handling.

## Checks

The private test failed before the fix and passed afterwards with race detection. The repository regression covers a child that closes its inherited pipes and ignores normal termination. Synthetic snapshots cover identity mismatches and ambiguous membership. The extra observation runs only on cancellation. No change to normal command deadlines, access permissions, model settings or task reservations.
