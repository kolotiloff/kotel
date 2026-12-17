# T-510 — Distinguish exact replies from ordinary worker reports

## Setup

A private macOS worker used a paired Windows model host with the same [request accounting and guards](2026-12-17-t510-request-cost.md#method). The base revision was 366e8b33. Each cell used a new workspace, the same task and supplied test within a comparison, automatic reasoning effort, one attempt and no access to other solutions. Order rotated between projects. The driver required an unchanged supplied test, edits confined to two modules, correct conversion and formatting, one delivered report and a successful exit. A failed output contract counts as a task failure even with correct files. Elapsed times are for whole worker runs. Token totals include cached input. Calls count model requests.

## Independent edge checks

A private instruction encouraged comparing small inputs against a separate calculation from the requirements and stopping at the first mismatch. Each solution passed 220 cases, 1365 exhaustive short inputs and five extra cases including four with 50000 elements.

| Task | Original ms / calls | Private instruction ms / calls | Reference CLI ms / calls |
| --- | ---: | ---: | ---: |
| Maximum odd-length suffix sum at each position | 31476 / 12 | 30432 / 9, wrong report | 45031 / 12 |
| Ordered register updates and deletions | 21270 / 9 | 21357 / 9 | 21662 / 7 |
| Count greater predecessors | 22335 / 11 | 10199 / 6 | 23542 / 7 |
| Total | 75081 / 32 | 61988 / 24 | 90235 / 26 |
| Tokens | 130097 | 90636 | 364839 |

The private arm appended a multi-line summary to a required single word. It completed two of three tasks. The other workers completed all three. Keep the algorithm instruction out of the product.

## D-530 — One delivery rule for the built-in worker

The worker received both the text-only reporting option and a generic instruction to finish via report or ask with a fixed list of facts. The latter conflicted with the requested reply. The built-in coordinator worker now gets a delivery rule for its own tools, followed by the shared project, escalation and resource guidance. The CLI prompt remains unchanged. The model still chooses whether to ask, send an exact answer or send a detailed report. There is no matching against task wording, forced output, field stripping, extra inference call or automatic resubmission. Review, unresolved failures, attachment limits and tool validation remain in effect.

The first private comparison used the new delivery rule. Both versions passed 220 cases and all 781 short input sequences per task. The two descriptive tasks required the names of both files and the supplied test. Four tasks required exact text, including a compact JSON object.

| Task | Original ms / calls | New rule ms / calls |
| --- | ---: | ---: |
| Consecutive runs | 14203 / 9 | 12682 / 6 |
| Unique strings | 18605 / 10, wrong report | 12436 / 6 |
| Previous occurrence distances | 19190 / 9 | 31627 / 13 |
| Consecutive differences | 9870 / 5 | 12020 / 8 |
| Local maxima | 23331 / 10 | 12454 / 6 |
| Prefix ranges | 16885 / 7 | 10802 / 7 |
| Total | 102084 / 50 | 92021 / 46 |
| Tokens | 164014 | 149683 |

The original worker met three of four exact replies and both detailed requests. It added change notes to the requested Russian word. The private version met all six contracts. Two tasks took longer, including a 12.4 s increase for occurrence distances. The aggregate difference is specific to this sample.

## Integrated worker

The integrated wording also specifies the existing text-only field requirement. Three new tasks compare this version with the reference CLI.

| Task and reply | Built-in ms / calls | Reference CLI ms / calls |
| --- | ---: | ---: |
| UTF-8 byte offsets, exact Russian word | 11146 / 7 | 13416 / 6 |
| Prefix extrema, files and test names | 8655 / 5 | 36280 / 10 |
| Ordered string frequencies, exact JSON | 8374 / 6 | 16121 / 5 |
| Total | 28175 / 18 | 65817 / 21 |
| Tokens | 51591 | 245167 |
| Generated tokens | 3164 | 8171 |

Both versions met all three delivery contracts, preserved the supplied test and passed 220 initial and 781 exhaustive inputs per project without assistance. The built-in worker read all three files before editing. Review requested a second submission for byte offsets. Only one report reached the sink. The other two tasks used one submission each.

Prefix extrema accounts for 27625 of the 37642 ms difference. This small sample cannot establish general speed parity or measure the isolated effect of the wording change. Earlier rounds used different tasks. Keep varied multi-step tasks in subsequent comparisons and separate the time spent connecting to the model host from generation and local commands. The built-in and reference runs respectively spent 7423 and 9023 ms acquiring connections across all model calls. No network or retry policy changed here.

## Connection setup across the 27 runs

All 217 successful model POSTs recorded a new TCP connection and TLS handshake. Acquisition spans request start through assignment of the connection. It excludes the subsequent wait for the first response byte. The built-in group includes the private instruction variants. The groups cover different numbers and mixes of runs, so this breakdown is diagnostic only.

| Worker | Runs | Calls | Median acquisition | p90 | Total acquisition / elapsed | Acquisition after first call in each run |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Built-in and variants | 21 | 170 | 415 ms | 697 ms | 80.522 / 359.349 s (22.4%) | 71.563 s |
| Reference CLI | 6 | 47 | 407 ms | 502 ms | 20.084 / 156.052 s (12.9%) | 17.539 s |

The last column bounds the setup time that could be avoided under ideal reuse. Actual savings remain unknown. The current model client creates a new transport for each call and the broker disables persistent connections.

Private loopback checks used the pinned streaming client, the existing model request sender and temporary TLS servers. No deployment settings changed.

- Three race-checked repetitions with six numbered calls each needed six connections with current behavior or either side changed alone. Enabling reuse on both sides took one connection. Closing the idle connection or dropping the third reply after receipt took two connections. The dropped request returned an error and the receiver saw each number exactly once.
- Five repetitions through a temporary paired broker handler issued five calls on one connection. Three valid requests returned matching streams. A missing credential and a revoked device each received HTTP 401. No model job remained queued.
- Three repetitions with the existing listener limits and simulated source addresses held one idle connection per client. At the per-source limit, a new connection from the same source failed. A different source succeeded and the original source succeeded after idle expiry. Computers sharing an address could interfere even when idle.

A separate prototype retained at most one eligible connection per source, only after a successful authenticated model reply. Ten race-checked repetitions each included 17 sequential model requests and 15 alternating health checks. While the original connection was idle, six additional calls queued concurrently and a health check still succeeded from that source. One cancelled call left the queue and the remaining five received the correct replies. The original connection then served another request within the 17 and rejected the revoked credential. All pending jobs and retained slots cleared. These were synthetic checks on loopback with a simulated shared address.

Next test bounded reuse for authenticated inference with capacity reserved for other operations, short idle expiry and cleanup on network changes. Preserve certificate checks, per-request authorization, cancellation and the prohibition on retrying uncertain submissions. Measure actual elapsed time under mixed load before changing defaults.
