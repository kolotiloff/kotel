# Answer checks and read latency · T-492 through T-494

2026-12-14. Qwen3-4B-Q4_K_M, llama.cpp, context 40,960. All harnesses ran on the Mac. The paired path used PC-1 for inference through the broker. The installed clients remained on Mac 278 and Windows 279. No native Windows CLI comparison. All times below are milliseconds unless indicated. The controls used fresh sessions and private homes, without changing active tasks.

## What counts as success

For a file lookup with no prescribed wording, verify a read of the supplied file, the correct value and completion. Check step and token accounting independently. Compare direct and integrated execution of the same CLI. A separate exact-format check applies when the owner explicitly asks for a bare number, as in the [Windows chat controls](2026-12-14-t492-windows.md#native-pc-1-tasks). A dataset uses its own verifier. Never rewrite the answer to pass one of these checks.

### One read, free wording

The prompt asked for the code in alpha.txt using the read tool, with no changes to files. All ten trials read the file and returned its code. The three integrated paths used a sentence, a separate line and a fenced block. For each integrated session the final text matched the completed event and the input and output counts matched the two usage events. The direct runs used the same executable, CLI configuration and prompt without the Kotel monitor. Direct controls use the CLI tool event and answer.

| Inference | Built-in | OpenCode direct | OpenCode integrated | Qwen Code direct | Qwen Code integrated | Sum |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Mac | 1013 | 16184 | 18612 | 4718 | 4033 | 44560 |
| PC-1 | 1936 | 3882 | 4062 | 3255 | 3449 | 16584 |

PC-1 ran first in built-in, OpenCode direct, OpenCode integrated, Qwen Code integrated, Qwen Code direct order. The Mac reversed that order. The ten trials took 62.946 s including setup. These individual runs have different prompt cache hits. The Mac OpenCode integrated sample spent 16,168 ms waiting for its first token. The CLI confirmed the read at 17,758 ms. The monitor emitted the matching request 34 ms later. Reproducing that order in both browser engines showed one read with a 5 ms tool time, its model request time and no unconfirmed duplicate.

### OpenCode 1.19.6 alternating pairs

Each pair used the same request and file content. Each trial made two model requests, confirmed one read and returned the expected value. A test-only loopback observer measured both paths. The table lists the first request's cached and newly evaluated token counts and prompt processing time from llama.cpp. Request times include prompt processing. Outside is wall time minus both request spans. Paired request times include the broker. Rows are in execution order within each series. Other tests ran concurrently.

- **m** used separate Mac directories for every trial. Sum 122,836 ms. The first request in the first trial had zero cached tokens. With all four pairs, median direct and integrated totals were 15,536.5 and 14,685 ms. Outside medians were 947.5 and 950 ms.
- **s** kept a single synthetic Mac project folder and changed the file code for every pair. Sum 33,830 ms. After the first pair, the model reused 7,335 tokens and evaluated one new token for request one. It still read the current value. No session history was shared.
- **w** repeated the single-folder design with PC-1 inference. Sum 26,775 ms. In the slowest integrated trial, the first request took 2,155 ms against 1,259 ms direct. Time outside the two requests differed by 11 ms. The trace cannot separate broker delay and remote scheduling.

| Pair | Path | Cached | New | Prompt | Request 1 | Request 2 | Outside | Wall |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| m1 | direct | 0 | 7341 | 14483 | 15316 | 685 | 1026 | 17027 |
| m1 | integrated | 1863 | 5477 | 11505 | 12397 | 672 | 882 | 13951 |
| m2 | integrated | 1861 | 5479 | 11523 | 12419 | 676 | 867 | 13962 |
| m2 | direct | 1863 | 5478 | 11816 | 12726 | 685 | 861 | 14272 |
| m3 | direct | 1861 | 5480 | 12555 | 13496 | 704 | 919 | 15119 |
| m3 | integrated | 1863 | 5477 | 12507 | 13563 | 827 | 1018 | 15408 |
| m4 | integrated | 1861 | 5479 | 14272 | 15243 | 790 | 1110 | 17143 |
| m4 | direct | 1863 | 5478 | 13352 | 14257 | 721 | 976 | 15954 |
| w1 | direct | 0 | 7337 | 482 | 1959 | 1004 | 852 | 3815 |
| w1 | integrated | 7336 | 1 | 10 | 1235 | 1097 | 847 | 3179 |
| w2 | integrated | 7336 | 1 | 17 | 2155 | 1024 | 860 | 4039 |
| w2 | direct | 7336 | 1 | 15 | 1259 | 1029 | 849 | 3137 |
| w3 | direct | 7336 | 1 | 18 | 1301 | 993 | 838 | 3132 |
| w3 | integrated | 7336 | 1 | 11 | 1208 | 972 | 859 | 3039 |
| w4 | integrated | 7336 | 1 | 17 | 1318 | 1089 | 885 | 3292 |
| w4 | direct | 7336 | 1 | 9 | 1262 | 1043 | 837 | 3142 |
| s1 | direct | 1860 | 5476 | 12228 | 13188 | 751 | 877 | 14816 |
| s1 | integrated | 7335 | 1 | 34 | 880 | 753 | 1019 | 2652 |
| s2 | integrated | 7335 | 1 | 42 | 890 | 705 | 1080 | 2675 |
| s2 | direct | 7335 | 1 | 36 | 881 | 705 | 1233 | 2819 |
| s3 | direct | 7335 | 1 | 37 | 874 | 711 | 1108 | 2693 |
| s3 | integrated | 7335 | 1 | 33 | 860 | 725 | 1078 | 2663 |
| s4 | integrated | 7335 | 1 | 37 | 865 | 701 | 1073 | 2639 |
| s4 | direct | 7335 | 1 | 40 | 896 | 739 | 1238 | 2873 |

Warm comparison excludes the entire first pair in each series for both paths. Positive deltas mean additional time through Kotel.

| Series | Direct median | Integrated median | Delta | Outside direct | Outside integrated |
| --- | ---: | ---: | ---: | ---: | ---: |
| m | 15119 | 15408 | +289 | 919 | 1018 |
| s | 2819 | 2663 | −156 | 1233 | 1078 |
| w | 3137 | 3292 | +155 | 838 | 860 |

The three median differences are within the provisional target. Individual deltas can exceed it. Folder reuse strongly affected first-request processing in this repeated lookup. It does not predict the cache hit rate for unrelated owner requests. The benchmark runner still isolates every trial.

## File grading and history

An offline check read the 12 retained answer values from the [two closed runner stores](2026-12-14-t492-windows.md#control-through-the-benchmark-runner). Reconstructing the single-key envelope and grading the values took 1.251 s including test startup. No inference, archive edits or task retries. All 12 scores and outcomes matched the originals. All six GSM8K answers and three BFCL answers passed. In BFCL multiple_13, Qwen Code on both model hosts and OpenCode with paired inference proposed an additional product price lookup before the requested forecast. In all three, the second proposed call matched the accepted arguments. Two calls were submitted for one expected. These are proposed calls in a simulation.

New reports show the submitted and expected counts. Older notes that did not distinguish shape from count remain ambiguous. Grades, request wording, ordering rules, tool permissions and the comparison version are unchanged.

## Verification

Chromium and WebKit passed the benchmark history checks in 33.935 and 37.451 s and the chat checks in 4.879 and 6.894 s. Vet passed in 1.664 s. Compilation for macOS arm64 and amd64, Linux amd64 and Windows amd64 took 46.942 s. Final focused race checks passed for benchmarks (8.004 s), localui (18.351 s), messenger (22.451 s) and localagent (7.723 s), 29.571 s combined wall time.

The full check started before the final edits and took 917 s. The only failure was the new null fixture. An answer of null is rejected at the envelope check, before call-list parsing. The test now expects that existing diagnostic. Core passed in 909.612 s and supervisor in 706.187 s. The affected packages passed the focused race rerun above. The full command was not repeated.
