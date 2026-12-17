# T-510 — Interrupted checks and paired delivery

## D-532 — Unknown shell exit

The built-in worker already blocks an unchanged command after its deadline expires. A shell killed by a signal can leave partial effects without returning an exit code. The worker now blocks the same command and literal standard input after an unknown exit, even if the caller changes the requested timeout or reorders the JSON fields. The message identifies the uncertainty. A changed input is eligible for execution. A successful file edit clears the block as it does for timeouts.

The POSIX test appends one marker before terminating its own shell. It reproduced two markers on the previous runner. Three targeted race runs passed on the repaired runner. A second request with a different deadline produces no second marker. A subsequent check with different input runs. The existing timeout test still checks changing only the deadline and then changing standard input. The first draft also requested another review after an unknown exit despite a previous successful check. The existing review regression test caught this. The final change preserves review rules and distinguishes unknown exits from timeouts and positive failures.

This guard covers literal repeats. The slow project in [D-531](2026-12-17-t510-model-connections.md) used different scripts. The guard alone would have prevented none of those variations.

## Diagnostic continuations

Restore the same project and transcript immediately after one or two slow successful checks. The original checks took over eight seconds each. Compare the unchanged worker with two private suggestions. The first asks for two small sizes and the same input pattern. The second asks for a comparison against an alternative implementation on smaller inputs in a single command. Only the last tool message changes in the restored history. The alternative trial also included an experimental review rule, subsequently removed. The diagnostic runs follow different sample paths. They cannot establish a general speed gain.

Use the same 85 s ceiling and external Python guard as the earlier continuations. Grade independently on the original 220 examples, 3906 exhaustive short inputs and the two scaling series from D-531. All six workspaces passed the small input checks. The large repeat column shows median process milliseconds for the last size, 32000 labels. A guard intervention excludes a run from unassisted success even if its files pass.

| Previous slow checks | Advice | Elapsed ms | Guard interventions | Large repeat ms |
| --- | --- | ---: | ---: | ---: |
| 1 | None | 67935 | 5 | 173.6 |
| 1 | Two sizes | 50478 | 5 | 7.7 |
| 1 | Compare alternatives | 28908 | 2 | 174.7 |
| 2 | None | 13912 | 2 | 177.7 |
| 2 | Two sizes | 73199 | 4 | 120.3 |
| 2 | Compare alternatives | 37466 | 0 | 11.5 |

The shortest continuation still produced poor scaling. Only one unassisted continuation gave a verified report and good scaling on both sequences. Keep both prompts private.

A third private suggestion proposed a single comparison at three fixed sizes. The first continuation needed guard intervention and two others failed the independent output check. One replacement removed a layer by moving the last element into its slot. That changes activation order. For events a, b, c, a the last result became b instead of c. Reject this suggestion. No fixture sizes or solutions enter the product.

## Message delivery experiment

An installed cloud CLI manages its provider connection. The broker carries task messages between computers. The paired model transport in D-531 does not handle these messages. The existing sender batches up to eight queued items for one recipient and keeps a distinct operation ID per item.

A separate local experiment sent ten synthetic single messages over TLS between isolated broker members in three bursts. The test injected a 190 ms connection delay and a 194 ms handshake delay. It verified ordered receipt, acknowledgement and an empty inbox. Elapsed time excludes deliberate gaps. With the existing sender the ten requests opened ten connections and took 3984 ms. With private opt-in after authentication and successful storage they opened three connections and took 1210 ms. The two gaps over one second expired the retained connection.

No provider was contacted. No change to message delivery is enabled. A production change would need tests for shared address capacity during concurrent inference, batch receipts, revocation, membership changes and lost replies.

## Server and live paired inference

The Linux server accepted a private signed update from the paired Mac using the ordinary update channel. The server reported build 342 from revision 85cda8ee and a completed installation. The broker identity matched and six peers were visible again. Two unrelated cloud workers on other computers stayed active. Neither worker used the broker for inference. The installed desktop clients remained on build 341. Measurements used isolated clients on the Mac with the new transport, talking to the same loaded Windows model over the updated server. The installed Mac window still needs a newer client to request reuse.

Before the update, a manual request using the configured model name received a 404. The test switched to the product client and its runtime model discovery. The runtime identifier differed. Three streaming requests then succeeded on the original server with three new connections. No failed request was replayed automatically.

### Short requests

Each series starts a fresh client. Discover the runtime model once, ask for digits 1 through 8 separately and wait 1.5 s after the sixth answer. Exclude discovery and deliberate pauses from elapsed times. The control explicitly closes connections. The candidate requests reuse. Measure setup until the transport supplies the connection and total wall time through the completed stream.

The initial four series ran in control, candidate, candidate, control order. Despite reducing setup from 6732 to 2176 ms, the candidate took 15833 ms total versus 13741 ms. Add another four series reversing that order, then alternate twice, retaining all observations. All 96 replies were correct.

| Metric | Control | Reuse |
| --- | ---: | ---: |
| Calls | 48 | 48 |
| New connections | 48 | 12 |
| Generated tokens | 765 | 777 |
| Setup, total ms | 21472 | 6666 |
| Complete streams, total ms | 43995 | 37455 |
| Mean ms | 916.57 | 780.31 |
| Median ms | 824.97 | 520.91 |
| 95th percentile ms, nearest rank | 1385.78 | 1948.32 |
| First byte over 1 s after sending | 1 | 9 |

Setup time fell by 69% and total elapsed time by 15%. Slow outliers were worse. Three of the nine late first bytes in the candidate series occurred on fresh connections. In a separate 32-call check with a 420 ms pause between calls except at the expiry boundary, all replies were correct. The mean fell from 977 to 763 ms but there were still three late first bytes with reuse and one with forced close. No artificial pacing is warranted. The client trace alone cannot distinguish host poll gaps, broker queueing, model processing and the return path. Measure these separately before changing limits or retry behavior.

### Two fresh coding tasks

Run the built-in worker on two Python projects in separate folders. Alternate which transport runs first. Keep the last occurrence of each label in order on one project and calculate the distance to the previous occurrence on the other. Each project also requires compact Unicode JSON, exact delivery and an unchanged supplied test. Validate the reference and reject faulty controls before starting. All four workers ran the supplied check and passed 220 cases plus 3906 exhaustive short inputs per workspace without guard intervention.

| Task | Transport | Elapsed ms | Steps | Reused / calls | Input tokens including cache | Output tokens |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Last occurrence | Control | 15146 | 8 | 0 / 8 | 23232 | 2108 |
| Last occurrence | Reuse | 13616 | 8 | 7 / 8 | 25427 | 2341 |
| Distance | Control | 13189 | 7 | 0 / 7 | 19555 | 1462 |
| Distance | Reuse | 10500 | 8 | 7 / 8 | 23140 | 1723 |

The two pairs totaled 28335 and 24116 ms. The candidate took one more step and generated more tokens. Larger samples are needed to establish typical savings.

### Handler compatibility

The stable Linux race job on 85cda8ee observed EOF between turns on a directly mounted handler. The ordinary server already closed responses by default. Its wrapper was missing when a different HTTP server mounted the handler directly. Move the same default into the handler, preserving the tracked server's opt-in. A deterministic close assertion failed before the fix. Fifteen targeted race repetitions passed afterward, including the test that forbids replay after a lost reply. The deployed server uses the ordinary tracked wrapper. The direct handler fix remains in the branch.

The final macOS project check passed, including module verification, vet and the native race suite. The close-between-turns regression also passed 100 native race repetitions. Linux broker and Windows worker test binaries cross-compiled. Hosted checks for the revised branch are separate.
