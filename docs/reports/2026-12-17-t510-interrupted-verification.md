# T-510 — Verification costs and interrupted commands

## D-534 — Tell the worker at the first interruption

The replay guard already rejected a literal retry after the shell returned no usable exit code. The worker first learned the reason for the guard on that retry. A wrapper can change the command without changing the workload. In one private run a worker appended a status print, ran the expensive check again and saw a successful shell exit after an interrupted child.

Give the worker the warning in the original tool message. Ask it to inspect partial effects and use a smaller independent check bounded in time and memory, or report uncertainty. Keep any existing budget warning. Only the structured unknown exit qualifies. A real exit code, cancellation, deadline or text resembling an interruption stays on its existing path. The raw command result, journal evidence, review rules and execution policy stay unchanged. This is advice. It does not detect equivalent programs or impose a memory limit.

Two regression tests failed on the previous runner. The signal fixture now checks the first message as well as the blocked retry and a successful different command. A table covers simultaneous budget warnings, other failures and misleading text. Three focused race runs and the full macOS arm64 check script passed. Local worker test binaries compiled for macOS on both architectures, Linux amd64 and Windows amd64.

## Controlled recovery

A separate paired model ran four continuations. The first tool call was fixed. The fixture ended its own process for a large argument before doing any calculation. The model then reviewed the code and ran a smaller check. The valid implementation and a version returning one less than the correct sum used identical tasks and an unchanged checker. Each delivered exactly one report, mentioned the interruption and left all files intact. Both versions found the defect at zero, with actual value minus one and expected value zero.

| Fixture | Previous ms | Revised ms | Previous live calls | Revised live calls |
| --- | ---: | ---: | ---: | ---: |
| Correct | 3778 | 8506 | 4 | 5 |
| Incorrect | 4025 | 4825 | 5 | 4 |

The purpose of this change is earlier feedback about uncertain effects. The previous worker also recovered in both cases and was faster in this small sample. No speed gain or guaranteed prevention of restated commands follows from this test.

## Six fresh projects before the change

The baseline was revision `9aecc64f`. One private variant changed the general computation advice to request independently calculated expected values on tiny inputs. Each task used a fresh workspace, one attempt and an unchanged test file. Run order rotated. Times include tools and delivery. The first three project fixtures contained real logic defects and a rendering error. The supplied examples missed the logic defect in two of them. The independent grader rejected each broken implementation with the renderer fixed. The remaining three were held back for a second set of checks.

| Task | Built-in ms | Calls | Private ms | Calls |
| --- | ---: | ---: | ---: | ---: |
| Sliding admission window | 13509 | 6 | 8654 | 5 |
| Running tasks after restarts | 10806 | 9 | 7192 | 5 |
| Busy time across overlapping intervals | 10491 | 8 | 14807 | 8 |
| Lower median of each prefix | 20348 | 10 | 18924 | 8 |
| Longest distinct suffix | 55268 | 30 | 14414 | 9 |
| Largest product ending at each position | 18049 | 10 | 38140 | 21 |

The baseline passed six of six. The private variant passed five of six. The last private run needed three interventions from the external memory guard. Its output files passed independent grading, but it does not count as an autonomous success. Keep that advice out of the product.

The first three projects passed 320 cases each and 2,801 additional enumerated cases per solution, with two extra wide ranges for busy time. The other three passed 220 cases and 5,461 exhaustive short inputs each. Further checks at two larger scales passed with bounded numeric outputs. Checks included input preservation, the return value, single conversion during rendering and output formatting.

On the longest suffix task, the generated checker overwrote its best result with every shorter valid suffix. The worker eventually corrected the checker. Two additional paired continuations restored the project and transcript after two consecutive errors for the suffix and median tasks. Extra advice about tracing intermediate values took 34,483 ms and 17 calls versus 21,115 ms and 10 calls with the existing reminder. All four passed. Leave the reminder unchanged.

## Separate message transport experiment

A private loopback prototype allowed single sends and fully accepted batches to use the existing paired inference transport. It retained the shared connection cap, per-request checks and a separate header deadline for messages. No server or installed client changed.

In three race-tested repetitions per mode, each run sent 19 messages in ten requests with two idle gaps over one second. The fixture added 384 ms per new connection. It checked ordering and acknowledgement across both inbox pages. Median cumulative request time excluding deliberate gaps fell from 4,011 ms with ten connections to 1,231 ms with three. The first test draft read only the first 16-message page. The final test reads both pages and verifies the inbox is empty after acknowledgement.

Five mixed rounds per order confirmed reuse on 15 of 16 alternating requests. During overlap the model reused seven of eight connections and the sender opened a separate connection each time. Partial batch acceptance, duplicate operation IDs, disconnect, revocation, old servers, missing receipts, a lost response on a reused connection and a delayed response body were tested separately. The broker race suite passed with the prototype. The numbers measure simulated setup latency only. They do not establish a live end-to-end improvement. Five further race-tested repetitions changed membership between two isolated networks. The old network was rejected, the new one used a fresh connection and the independent recipients saw only their own messages. A second sender behind the same address still sent messages while the first held the available idle slot. Cancellation after storage on a reused connection returned zero confirmed messages and made no automatic second attempt. The recipient still saw each stored item once.

Keep the experiment private pending a simpler implementation of the message deadline and live end-to-end validation.
