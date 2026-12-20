# T-530 — Five harnesses with Qwen 4 and NInfer

The owner cleared the machines for isolated trials. Both personal clients advertised 1.0.46. The Mac background process included the earlier paired-agent patch. These tests do not establish installation of [1.0.47](https://github.com/kolotiloff/kotel/releases/tag/v1.0.47). The Windows machine hosted Qwen4-35B-A3B-UD-IQ4_XS-ninfer-v3 with a 262,144 token context. The tests ran serially. No permission default was changed.

## Windows execution, Windows inference, Mac observation

A new session per request computed a digest with one fixed Python command using in-memory input only. No project edits. The first standard-access run with Kotel Harness started with an unloaded model, took 15,685 ms active and 16,484 ms observed and reported the expected digest. The four external harnesses refused standard access before a command or model call. Those refusals are expected and are excluded from timing comparisons.

With per-task full access and the model resident all five returned the correct answer. Each used two model calls. Active time comes from the task, observed time includes Mac polling. TTFT is the reported first-token metric. Times in ms. Cached input is included in input.

| Harness | Active | Observed | TTFT | Input | Cached | Output |
|---|---:|---:|---:|---:|---:|---:|
| Kotel Harness | 953 | 2280 | 40 | 5305 | 5043 | 145 |
| Pi 1.10.0 | 3386 | 4495 | 42 | 7399 | 3708 | 326 |
| Codex CLI 0.177.4 | 5318 | 5944 | 69 | 25934 | 13009 | 256 |
| OpenCode 1.19.6 | 5536 | 7214 | 47 | 15613 | 7811 | 156 |
| Qwen Code 0.29.10 | 11041 | 12741 | 83 | 17633 | 8797 | 503 |

The Mac task feed contained the command and one answer. Reopening the feed preserved start and end rows. External start and end rows describe the wrapper. The command is in the progress rows. Numeric exit codes for the external tools and GUI replay remain unverified. Kotel Harness had the shortest active time on this one command. The order was fixed and repeated prefixes could be cached. This does not establish a performance ranking.

## Mac execution, Windows inference

A private runner linked the T-529 worker on top of T-528 at `ec9bac5c` to the paired Windows endpoint. The task read a file with a space and Cyrillic text in the relative path, requested a literal command, then required a one-line edit and the digest. Each attempt had a new workspace. The grader checked the expected file and preserved inputs separately from the command trace. The Mac pilot has its own identifiers and does not consume slots for Windows execution. There is no direct CLI timing control for this route.

| Harness in launch order | Execution ms | Steps | Input / cached / output | File correct | Exact command seen | Digest in answer |
|---|---:|---:|---:|---|---|---|
| Kotel Harness | 7844 | 9 | 15810 / 13855 / 1007 | Yes | No | Yes |
| Pi | 29803 | 16 | 291175 / 269094 / 3356 | Yes | Yes | Yes |
| Codex CLI | 15169 | 5 | 48535 / 38720 / 464 | Yes | Yes | Yes |
| OpenCode | 20070 | 0 | 0 / 0 / 0 | No | No | No |
| Qwen Code | 180134 | 44 | 775419 / 672309 / 18146 | No | No | No |
| Pi | 11115 | 5 | 14142 / 11219 / 415 | Yes | Yes | Yes |
| Codex CLI | 20054 | 0 | 0 / 0 / 0 | No | No | No |
| OpenCode | 8995 | 5 | 39131 / 31398 / 507 | Yes | Yes | Yes |
| Qwen Code | 164309 | 44 | 980949 / 877378 / 32710 | No | No | No |
| Kotel Harness | 8833 | 9 | 15468 / 13443 / 902 | Yes | Yes | Yes |

The second round starts with Pi. The Mac external CLIs used the same versions as the Windows controls except Qwen Code 0.30.0. A broken Python launcher affected the first two attempts. An explicit launcher verified with Python 3.9.6 replaced it before the third. The first Kotel Harness attempt altered the command. The second issued the exact command and later ran an extended version. The table records presence only. It does not certify exactly-once execution. Judge the digest separately from extra explanation in the response.

OpenCode in round one and Codex CLI in round two both failed in the shared NInfer runtime ID lookup before a first model call. Their times match the 20 s discovery deadline. The catalog still showed a loaded model. Both tools completed in their other round. No packet trace identifies the cause. Next time, measure the read-only model list request at the proxy and receiver before changing any timeouts. Do not replay inference.

Qwen Code reached 44 steps twice. The first attempt was cancelled at the 180 s limit. The second returned a blocked explanation. Neither produced the digest or changed the target file. The second round used a separate workspace for each attempt, with an additional pause before its final two slots. The model was unloaded after checking that no active jobs remained. The Windows host confirmed the unload.

## Outstanding controls

The seven private fixtures passed positive and negative controls, including two offline mesh reimports in Blender 5.3.0. Use a disposable Windows project for native file edits. Record the engine build and sampling parameters, precondition the cache, repeat in rotated order and collect direct CLI controls and reopened tool traces before computing medians or attributing integration overhead. The model catalog, command feed and private Mac driver answer different questions. No production project is a file-edit fixture.
