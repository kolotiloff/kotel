# T-512, T-510 and T-498 — model selection, independent checks and delivery

December 15, private builds. [Timings and token counts](2026-12-15-t510-verification.csv). The ledger includes earlier unsuccessful development runs, setup errors and discarded experiments. Nested rows overlap. Test runner totals include setup. Worker time is active time on the executing computer. Wall time for live tasks runs from submission to the first observed terminal state on the Mac and includes polling at roughly two-second intervals. It excludes idle checks between tasks. Steps are observed model calls, which can dispatch several tools. Input includes cache reads and prior turns. Total is input plus output. An empty timing means no separate observation.

## Model and worker selection

The Mac's Qwen3 was loaded and shared, but the Windows worker had no saved binding for it. The model list also has a shorter limit than the local agent roster. Preview 329 keeps installed harness metadata across a legacy broker even with all shared cloud routes disabled. The worker advertised 20 bindings with only 12 entries in the generic list. Five task-only bindings resolved to the same Mac endpoint.

A new Windows task with standard permissions used the built-in harness and the Mac model. The selected ID, remote worker, reported model and verified answer agreed. 37 times 19 produced 703 in one call, 18.344 s active and 20.284 s wall, 2,319 input and 817 output tokens. The Windows copy of Qwen3 was unloaded. The test was archived.

Chromium and WebKit exercised the production picker against fixtures and a separate replay of the observed model inventories and policy. The menu selected the same binding as the live task. Unloaded manual sources disappeared, on-demand loading restored the source and a stale selection could not redirect the task. The worker retained its direct CLIs. Old grants did not add cloud-only sources. Team inference and joining were checked in isolation. No live third-party Team account was used. The paired check confirmed the Windows background client, without an independent check of the foreground window.

## Two independent workloads

All five runners used their own new tasks on PC-1 and Qwen4 with NInfer, 262,144 tokens. The instructions prohibited project reads, writes and network access. These are one-shot performance observations, not estimates of average speed. The public response and stored full output agreed for all five successful interval runs and the four completed grid submissions after removing the usage footer. Each trial's input, cache and output totals matched the sums of its recorded calls, including the partial counts on failure. Earlier cache and scheduler runs had a distinct short report and longer final message. Check both when grading.

### Weighted intervals, preview 329

For each seed in 11, 37 and 83, schedule 17 half-open jobs on one machine. For index i from 0 to 16, start at (7i² + Si + 3S) mod 29, add 1 + (S + 5i) mod 7 for duration and assign reward 1 + (i² + 2Si + S) mod 9. Maximize reward. Count all optimal subsets, find the smallest integer mask and sum their masks modulo 1,000,003. Two independent enumerations agreed on all feasible schedules, one using finish times and one using occupied time slots. All five reports supplied three unique correct numeric rows. The score covers numeric results, not writing style or proof of the runner's stated implementation.

| Harness | Fields | Worker s | Wall s | Calls | Tokens |
| --- | ---: | ---: | ---: | ---: | ---: |
| Kotel | 12/12 | 7.680 | 10.084 | 4 | 15,342 |
| Codex CLI | 12/12 | 17.420 | 20.184 | 3 | 49,126 |
| OpenCode | 12/12 | 19.544 | 22.585 | 4 | 50,416 |
| Pi | 12/12 | 46.598 | 48.404 | 3 | 43,605 |
| Qwen Code | 12/12 | 61.852 | 63.072 | 3 | 71,161 |

Kotel finished first with the fewest tokens. Fewer calls did not predict the fastest answer. All five tasks were reopened, checked and archived.

### Grid routes, preview 327

Two solvers used individual moves backward and entire runs forward. A separate exhaustive check covered 125 small grids. Each runner received the same guidance to bound simulation, compare independent traces and stop after verification. An earlier unguided Kotel run was stopped at the observer deadline after 481.500 active seconds and 24 calls with no submission. The guidance was an experiment. It did not change the product prompt.

| Harness | Strict fields | Worker s | Wall s | Calls | Tokens |
| --- | ---: | ---: | ---: | ---: | ---: |
| OpenCode | 15/15 | 84.870 | 87.289 | 3 | 77,086 |
| Codex CLI | 15/15 | 96.424 | 99.405 | 4 | 140,656 |
| Kotel | 15/15 | 98.149 | 103.329 | 12 | 220,454 |
| Pi | 10/15 | 84.360 | 87.531 | 6 | 157,568 |
| Qwen Code | No answer | 50.698 | 52.613 | 1 | 22,837 partial |

Pi corrected its first row but submitted that case twice. The corrected values match all 15 fields. Qwen Code reported an empty model reply. Kotel took 13.279 s more worker time than the fastest strictly correct runner. The goal of matching the fastest correct result across tasks remains open.

<details><summary>Grid problem</summary>

    Find optimal routes in three rectangular grids. The start is (0,0) and the goal is (W,H) inclusive. Every move is one unit: R increases x, D increases y. No more than three consecutive moves in the same direction. Use the following exact integer costs:
    * For each landing point (x,y), charge ((x*17+y*23+S+3*x*y)%7) on arrival. Do not charge the origin.
    * Every time the direction changes, add 2 for that move. The first move has no direction surcharge.
    * Landing is forbidden when (11*x+13*y+S)%37==0 except at the start and goal which are always allowed. Allowed endpoints still obey movement limits and costs.
    * A route is the entire string of its moves. Count all routes with the minimum total cost as an exact integer. Select the lexicographically first of these minimum-cost strings using D before R. Hash the selected ASCII string with SHA-256 in lowercase with no newline or whitespace.
    Cases (name W H S): A 16 11 2, B 35 38 17, C 76 70 27.

    For each case calculate the minimum total cost, count of optimal routes, number of turns (direction changes) on the selected route, lengths of ALL consecutive runs of that selected route as comma-separated positive integers, and its hash. Check the results independently. Give one plain line per case in both the report and the final answer, strictly in this format:
    A cost count turns run1,run2,... hash
    B cost count turns run1,run2,... hash
    C cost count turns run1,run2,... hash
    Describe how you verified, briefly. No code or raw trace.

</details>

## Delivery and admission

- Signed private update to preview 329 took 256.806 s. Among 85 status samples there were no reported reconnects. The oldest presence was 15 s. Four package-part sends encountered transport faults, then the normal delivery queue recovered. Six independent version requests during transfer finished in 1.575–3.075 s, with 70–77 ms on the peer. The first two scheduled probes lacked their helper and never measured the link. They are marked separately.
- With a simulated 190 ms round trip, 12 model exchanges per mode had medians of 595.48 ms on new connections, 595.49 ms with client-only reuse, and 193.66 ms with both ends reusing connections. Two of ten forced disconnects then lost the next request in the experimental transport. Discarded reuse. The retained transport passed 40 three-turn disconnect tests. No automatic replay was added.
- The broker now counts queued, dispatched and streaming jobs against one limit of 32 per host and endpoint. Releasing a stream returns its slot. The 40 admission tests passed. This change is separate from the installed clients. The production broker was not updated.

### Shared list size

A valid test page of 50 summaries containing JSON-escaped punctuation occupied 307,711 bytes. The receiving limit is 262,144 bytes. The unmodified client reproduced HTTP 400 in the isolated TLS test. D-495 retained all 50 rows and their metadata by reducing only report previews on the wire. The same test then passed, as did the full broker race suite. The recorded historical failures lack the original request bodies, so they cannot be attributed conclusively to this case.

### BFCL v4 controls

Four separate cases per harness, one attempt each, with MacBook tools and paired PC-1 inference on Qwen4 through NInfer. The benchmark finished in 81.237 s, with 81.224 s in the suite. Each row below sums the elapsed times of four cases. The trial ledger gives individual times, token counts and steps. Reopening the store reproduced all statuses, durations, step counts and grading notes. The benchmark kept its original four-minute per-attempt deadline and strict grader.

| Harness | Passed | Elapsed s | Steps | Tokens |
| --- | ---: | ---: | ---: | ---: |
| Kotel | 4/4 | 10.721 | 4 | 3,893 |
| Pi | 4/4 | 12.486 | 8 | 12,569 |
| OpenCode | 4/4 | 13.275 | 8 | 17,542 |
| Qwen Code | 4/4 | 19.285 | 8 | 36,889 |
| Codex CLI | 4/4 | 25.446 | 9 | 92,574 |

### Local control on MacBook

The two-case Qwen3 control took 305.671 s including a 305.662 s suite. Kotel passed both cases in 24.570 and 18.745 s. Codex CLI returned chat text without a result file after 21.996 s. The next case reached the 240 s deadline and terminated at 240.348 s with no file. The local engine reported an active generation during the last two minutes. The recorded 469 output tokens are partial. The four outcomes and timings survived reopening. No retry or change in grading. Investigate response termination and tool submission on that configuration separately from paired routing.

### Validation scope

The full native race check finished in 913.820 s after the routing and access changes. Subsequent edits were checked separately. Both updated packages passed their race checks in a 783.800 s run. The full broker race suite passed again in 36.690 s after the shared-list change. Vet passed. The last cross-build check took 71.080 s for macOS arm64 and amd64, Linux amd64 and Windows amd64. These are compile checks. The legacy broker and the Windows foreground application were not upgraded with the queue changes.

The first browser replay accidentally inherited the fixture's enabled cloud switch. Replacing the simulated policy with the observed policy removed the unrelated computer. This is separate from the production menu tests. Initial setup failures and the deliberately failing oversized page test are included in the ledger.
