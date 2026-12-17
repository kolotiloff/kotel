# T-510 — Reuse short gaps between paired model requests

## D-531 — Scope and limits

The [previous measurements](2026-12-17-t510-worker-format.md#connection-setup-across-the-27-runs) found 217 new connections for 217 model calls. Keeping an idle channel for every client exhausted broker capacity for computers sharing an address in the first private trial.

Only a paired client sending an inference POST to chat completions or responses requests reuse. A broker normally closes each response. It can retain a connection after authorizing the request and receiving a successful model status. The team path, host polls, discovery, other operations and unsuccessful responses continue to close. A client or broker without the new behavior still works with one connection per call.

The caller retains at most one idle connection for one second. Replacing or clearing membership and closing the service discard its cached transport. The broker permits at most one retained socket per source (IPv4 or IPv6 /64) and four in all, counted from the response headers through closure. An additional request can still run under the existing listener limits. Its response closes the connection when there is no retention slot. The five-second server idle deadline remains in effect.

TLS pinning, redirect refusal and per-request authorization remain in place. Preserve the [initial TLS recovery rule](../DECISIONS.md#d-513--recover-a-reset-before-a-model-receives-a-request-t-498-t-510). Do not resend a request after uncertain delivery.

## Timing replay

The baseline used the broker sources from b8cf0885. Both builds used the same private race-checked loopback fixture. Each of the 27 recorded sequences started a fresh paired broker and caller. The fixture applied the recorded TCP and TLS phase durations at connection setup using client trace hooks. Between requests it waited for the recorded gaps estimated from successive step timestamps and request durations. Each numbered request had to reach the expected peer and receive the matching streamed reply. Both builds passed all 217 checks.

| Recorded sequences | Requests | New connections before / after | Elapsed before / after |
| --- | ---: | ---: | ---: |
| Built-in and experimental variants | 170 | 170 / 21 | 99.402 / 25.307 s |
| Reference CLI | 47 | 47 / 6 | 26.272 / 7.922 s |
| Total | 217 | 217 / 27 | 125.674 / 33.229 s |

These are elapsed times for a timing replay including gaps and loopback overhead. Model computation, actual network traffic between computers and shell execution were outside the replay. Longer idle gaps, contention and older brokers can reduce or eliminate the benefit.

## Recovery and capacity

- Targeted race checks covered both inference routes, a second caller sharing the source, an unrelated operation, an older client, an older server, membership removal, revocation on an open socket, slot limits and a lost reply after the second POST was received. No extra delivery followed the lost reply.
- Five private repetitions through the new broker handlers and guarded listener used a simulated shared public source. A health request succeeded alongside an idle connection and six queued calls. One call was cancelled. The five remaining replies matched, a revoked caller received HTTP 401 and the queue and connection count returned to zero.
- Three private checks exceeded the idle interval, observed a fresh connection, reused it for the next request and then changed the expected certificate fingerprint. The next connection failed verification before dispatch. Broker test binaries cross-compiled for Windows, Linux and macOS on amd64. These builds were not executed on those targets.

## New client with the installed broker

A private Mac worker used the Windows model host and the existing broker. No software was installed. All 72 inference requests still performed a handshake. This checks compatibility only. Live measurement of reuse requires an updated broker as well as an updated client.

The three new projects used separate folders, rotating order and the [previous delivery checks](2026-12-17-t510-worker-format.md#setup). Both workers were asked to use linear or expected linear time. The private driver allowed 30 steps and 210 seconds per run. These are test limits. Each project had 220 initial examples and a second oracle covering all 3906 inputs of lengths 0 through 5 over five values. All six final workspaces returned the expected values and preserved the supplied test. Timings include the guard-assisted run.

| Project | Built-in ms / calls / tokens | Reference CLI ms / calls / tokens |
| --- | ---: | ---: |
| Shortest covering range, earliest tie | 39408 / 11 / 46959 | 35215 / 9 / 117601 |
| Distance to next strictly higher reading | 23559 / 10 / 38477 | 17369 / 6 / 66631 |
| Toggle layers, reset and return most recent active | 210038 / 27 / 181024 | 30342 / 9 / 112231 |

The first two projects passed both output contracts. The built-in worker used fewer total tokens but took 62967 ms against 52584 ms. It generated 11212 tokens against 7132 and made six more requests. It fixed an actual bug after a supplied test failed on the first project. On both projects it also tried incorrect expectations in its own tests.

The last built-in run hit the private time limit with no report. Commands consumed 135796 ms. The fixture guard interrupted five expensive checks after about 10 CPU seconds each. Count this run as a failure. The reference delivered the requested JSON. Both implementations had a scaling issue on different inputs despite passing the short checks.

### Large inputs for the last project

On the test interpreter (Python 3.9.6), activate N distinct labels, then deactivate all in reverse order or toggle the first label another N/2 times. Validate every output and the unchanged input. Report median process milliseconds over three isolated processes. These measurements describe this workload and interpreter only.

| Implementation and sequence | 4000 | 8000 | 16000 | 32000 |
| --- | ---: | ---: | ---: | ---: |
| Built-in, reverse | 1.808 | 3.221 | 6.362 | 12.318 |
| Built-in, repeat | 4.799 | 12.940 | 58.959 | 177.397 |
| Reference, reverse | 4.919 | 10.818 | 38.649 | 144.280 |
| Reference, repeat | 0.960 | 2.190 | 5.280 | 14.718 |

A smaller reproduction isolated repeated removal and insertion of one key in a populated set for the built-in solution and repeated reverse iteration after key deletion in the reference. Neither passed the scaling requirement across both sequences. Do not treat delivery or the timing replay as evidence of task speed parity.

## Recovery experiment

Restore two checkpoints from the interrupted layer test in separate directories. The first followed step 11. The second followed step 16 after consecutive interruptions. Restore files, transcript, tool observations and the remaining step budget without executing previous commands. Rotate the order of baseline and candidate. The candidate appended one reminder to the recorded interruption. It advised checking partial effects, measuring two smaller sizes and disclosing remaining uncertainty. Each continuation had an 85 s ceiling and a tighter private guard at approximately 1.5 CPU seconds per Python child. These diagnostic continuations are separate from the fresh runs.

| Checkpoint | Reminder | Elapsed ms | Guard interventions | Outcome |
| --- | --- | ---: | ---: | --- |
| First | Yes | 34925 | 2 | Exact report, original implementation unchanged |
| First | No | 77301 | 5 | Private step limit |
| Consecutive | No | 4596 | 1 | Repeated failure stop |
| Consecutive | Yes | 53617 | 3 | Private step limit |

Every continuation received external help. All four workspaces passed the small output checks. The reminder failed to produce a reliable recovery and stays out of the product. Keep uncertain process exits distinct from timeouts and positive exit codes. Next compare ways to constrain verification work before repeating costly commands, including cases with real implementation bugs.
