# T-510 — Interrupted checks and delivery latency

## D-535 — Recognize a status print on a retry

A failed verification ran twice when a worker appended a line to display the exit status. The replay key now ignores one literal trailing line containing `echo $?` or `echo EXIT=$?` on a POSIX shell. An escaped newline stays literal. The original command, standard input, execution evidence and ordinary duplicate counts remain intact. The narrow match only affects a command already blocked after a timeout or unknown exit. An edit still resets the guard. Printed status text never establishes an exit code.

The regression fixture wrote its marker twice before the change and once after it. A different command ran successfully. Controls distinguish changed input, redirection, further work, escaped newlines and a fixed printed number. Three targeted race runs passed. This guard does not detect arbitrary shell rewrites.

## Four paired projects

One model served both workers on a paired computer. Each run used a separate workspace, a 30-call fixture budget and an exact one-word delivery contract. The starting files, grading rules and prompts matched within each pair. Each worker ran first twice. The model and the two private workers used the existing inference route. The mailbox and production feed changes below were outside the timed loop. The native test suite was running concurrently, so small differences warrant caution.

| Project | Built-in ms / calls | Reference ms / calls |
| --- | ---: | ---: |
| Longest suffix with equal bit counts | 30689 / 15 | 20854 / 9 |
| Smaller values on the right | 11783 / 8 | 15107 / 7 |
| Distance to the next greater reading | 18640 / 13 | 19700 / 7 |
| Nearest smaller index on the left | 15111 / 10 | 16903 / 9 |
| Total | 76223 / 46 | 72564 / 32 |

Both workers passed all output and report checks without intervention. Independent checks covered 272 inputs for the first task and 582 for each remaining task, including empty inputs, ties and signed values where applicable. They checked the output type, absence of input mutation, compact rendering, exactly one converter call per render and the allowed files. The original supplied tests also passed on all final workspaces. A separate audit used four input sizes from 10000 through 80000.

With the requested complexity included, the built-in worker met four of four contracts and the reference three. Counting smaller values on the right required O(n log n). The reference inserted into a sorted list, shifting all prior elements on ascending input. Its median CPU time over three calls grew from 16 to 862 ms as the input grew eightfold. The built-in solution used coordinate compression and a binary indexed tree, growing from 11 to 107 ms. The other solutions used one pass with a prefix map or a monotonic stack.

The built-in worker used 174193 input tokens including 165646 cached, plus 15415 output tokens. The reference used 364052 input tokens including 353087 cached, plus 12211 output tokens. Request traces recorded 42 of 46 and 28 of 32 calls on existing connections respectively. The built-in worker was faster on three projects but took 3659 ms longer in total. Eight calls proposed one command each that failed an inline assertion. Those requests alone accounted for 18430 ms and 5975 generated tokens. These costs include useful checks in the same command. They cannot all be classified as waste. The aggregate speed target remains open.

An isolated follow-up gave each variant the same failing inline assertion on a correct implementation and on a defective one. The initial tool call was fixed and excluded from the step count. All four continuations took two model calls. The experimental reminder gave an incorrect expected list for the defective implementation. The existing worker supplied the correct expected and actual lists in both cases. Keep the experiment out of the product.

## D-536 — Drain complete worker messages in bounded writes

A hosted Windows test hit the existing ten-second limit with a report already recorded and a burst of transcript lines still to process. No Windows profile established the precise cause. The ordinary line reader now commits up to 16 consecutive plain messages together when the next whole line is already buffered. It flushes before a blocking read, any other event or the end of the stream. Each message retains its own ordering, clipping, disposition and outbox record. Streaming RPC, partial text and task completion rules stay unchanged.

The strengthened test checks all 400 messages in order and their post-report disposition on each of three launches. Each launch now cleans up its supervisor on failure. Separate checks cross the local and forwarded limits inside batches and compare the two clipping rules. In a private fixture with an added 5 ms per feed transaction, three launches took 10.53 s before and 2.77 s after. Native race runs without the injected delay took 13.51–14.01 s before and 13.33–13.43 s after. These timings include process startup and teardown. The Windows deadline stays unchanged.

## D-537 — Share pinned connections for paired mailbox delivery

Single sends and fully accepted batches can use the same short-lived transport as paired inference. Both ends opt in. Each request still authenticates separately. The existing one-second idle timeout, one retained socket per source and four overall remain in force. A network change retires the old transport. An incomplete batch or an invalid request cannot opt into another use. The single-message decoder now checks the entire bounded body. The ordinary eight-second wait for response headers starts after the request write and stops on headers. The overall fifteen-second timeout still covers the receipt. Inference streams keep their independent timing policy.

Three private race runs delivered 19 ordered messages per run in ten requests across two idle gaps. With a simulated 384 ms connection setup, the updated path opened three connections each time. Cumulative request times were 1332, 1350 and 1328 ms. The earlier single-use baseline measured 4028, 4008 and 4011 ms. Separate runs checked partial acceptance, cancellation after storage, authorization changes, membership isolation, old servers, a lost response, delayed headers and a delayed body. Alternating inference and delivery reused a connection on 15 of 16 requests in both orders. Concurrent delivery during inference opened an independent connection.

A separate paired task fixture used three simulated CLI workers, the real supervisors, a TLS broker and two clients sharing one source address. Each task delivered 16 ordered messages and one verified report. A temporary test adapter toggled server support, charged 384 ms at the first send on a connection and kept the 80 ms per-request fixture delay. Nine tasks in each mode ran in alternating groups. Median submission to worker entry was 530 ms with single use and 519 ms with reuse. First text arrived after 1513 and 1423 ms respectively. Final state appeared after 2618 and 2151 ms. The single-use arm opened 46 connections for 46 sends. The reuse arm opened 36 for 45 sends. This measures a controlled network with simulated workers. It cannot establish a change in cloud generation speed.

The three simulated workers also passed failure, cancellation, connection loss during cancellation, asymmetric delivery and fallback without batch or watch routes. These checks ran in isolated workspaces. No installed client or server changed. Live delivery and hosted Windows verification remain pending.

The full macOS arm64 check script passed, including module verification, vet and native race tests. The changed broker, store, local worker and supervisor test binaries cross-compiled for Windows and Linux on amd64. Cross-compilation checks build compatibility only.
