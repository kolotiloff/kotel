# T-492 · Starting paired NInfer runs

2026-12-14. Tested source on the Mac with PC-1 serving Qwen 4 via NInfer. Both installations stayed on private 282. OpenCode 1.19.6 and Qwen Code 0.30.0 ran on the Mac. This check covers the paired inference path only. The [previous report](2026-12-14-t492-paired-282.md) covers native Windows tasks and earlier controls.

## Method

Each file read used an isolated CLI home, the same project, prompt and permissions, and a new marker in each round. Route order and CLI order varied. Direct starts the CLI with the current runtime ID after the same discovery request. Old runs the 282 code. New overlaps discovery and process startup (D-452). A loopback observer checked credentials and the runtime model ID before using the paired broker. The saved name differed from the runtime ID. No model ID was reused across launches.

All durations below are milliseconds unless specified. First is elapsed time to the first chat POST reaching the observer. Total ends when the CLI returns. HTTP sums the chat exchanges through the observer, including transport and inference. Outside is total minus those exchanges. Lookup overlaps startup on the new path. Gap sums intervals from each response ending to the next request starting. Background build and test work overlapped some trials. Transport, caches and generation times varied.

## Matched warm trials

Exclude round one and require two requests, the marker in the tool result and the marker in the answer on all three routes in a round. Each column is a separate median. The working overhead target is the greater of 500 ms and 5% of direct total. All attempts including errors appear below.

| CLI | Route | Rounds | Lookup | First | HTTP | Gap | Outside | Total | Connect | First body | TTFT | Confirm |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| opencode | direct | 2,3,5,6,8 | 776 | 2094 | 3892 | 34 | 2147 | 5732 | 525 | 2362 | — | — |
| opencode | old | 2,3,5,6,8 | 764 | 2384 | 2701 | 34 | 2455 | 6371 | 417 | 988 | 1088 | 31 |
| opencode | new | 2,3,5,6,8 | 1158 | 1647 | 2570 | 36 | 1769 | 4296 | 408 | 1006 | 1121 | 28 |
| qwen-code | direct | 2,3,4,5,6,7,8 | 779 | 1635 | 2600 | 51 | 1730 | 4559 | 394 | 1007 | — | — |
| qwen-code | old | 2,3,4,5,6,7,8 | 740 | 1565 | 2726 | 52 | 1654 | 4674 | 413 | 1080 | 1104 | 29 |
| qwen-code | new | 2,3,4,5,6,7,8 | 727 | 897 | 2834 | 55 | 1071 | 4177 | 408 | 1002 | 1250 | 30 |

Connect measures the first chat connection from the observer until the transport acquired a connection. First body is the first upstream body read. TTFT uses worker telemetry for the first generation. Confirm is the interval between the pending read and the CLI confirming the read. Direct runs lack the integrated telemetry.

The final sample returned the current marker in 47 of 48 launches, including 15 of 16 on the new path. All 31 successful integrated launches reconciled the step starts and the token counters from individual usage events with the final totals. Median time to first request fell by 737 ms for OpenCode and 668 ms for Qwen Code. Both matched totals are inside the provisional overhead target. The larger OpenCode total improvement includes variable upstream time and a small matched sample.

## Paired reads by round

Each cell gives first POST / total / number of chat requests. A dagger marks a failed or incorrect trial.

### Final implementation

| CLI | Round | Direct | Old | New |
| --- | --- | --- | --- | --- |
| opencode | 1 | 2553 / 6143 / 2 | 1640 / 6522 / 2 | 1004 / 3677 / 2 |
| opencode | 2 | 1754 / 5732 / 2 | 3103 / 7754 / 2 | 1647 / 4296 / 2 |
| opencode | 3 | 4164 / 10282 / 2 | 3530 / 6371 / 2 | 2621 / 5548 / 2 |
| opencode | 4 | 3769 / 9047 / 2 | 2579 / 5490 / 2 | 2707 / 16133 / 2 † |
| opencode | 5 | 2886 / 5648 / 2 | 2084 / 9591 / 2 | 1165 / 4424 / 2 |
| opencode | 6 | 2094 / 4999 / 2 | 2384 / 5007 / 2 | 974 / 3614 / 2 |
| opencode | 7 | 2182 / 13426 / 3 | 1839 / 4677 / 2 | 1200 / 4947 / 2 |
| opencode | 8 | 1799 / 7070 / 2 | 1813 / 4355 / 2 | 1718 / 4202 / 2 |
| qwen-code | 1 | 2226 / 5805 / 2 | 1449 / 7618 / 2 | 1888 / 5626 / 2 |
| qwen-code | 2 | 1231 / 3746 / 2 | 1565 / 4318 / 2 | 711 / 3639 / 2 |
| qwen-code | 3 | 1817 / 10138 / 2 | 1920 / 4820 / 2 | 1342 / 4177 / 2 |
| qwen-code | 4 | 1802 / 4337 / 2 | 1654 / 4198 / 2 | 897 / 3564 / 2 |
| qwen-code | 5 | 1635 / 4559 / 2 | 3014 / 5841 / 2 | 1922 / 5554 / 2 |
| qwen-code | 6 | 1501 / 4070 / 2 | 1490 / 4674 / 2 | 825 / 8947 / 2 |
| qwen-code | 7 | 1457 / 5993 / 2 | 1467 / 4017 / 2 | 1111 / 4206 / 2 |
| qwen-code | 8 | 2832 / 5527 / 2 | 1388 / 6316 / 2 | 740 / 3485 / 2 |

OpenCode round 4 read the correct marker. Its second request returned HTTP 400 after 11,032 ms. The broker has a 10 s read deadline and can also relay a host error. The status and timing alone do not identify the source. Kept the failed trial, preserved first-step usage and continued with a different marker. No retry or deadline change.

The direct OpenCode CLI in round 7 issued three POSTs. The first had a write event and no response headers, then the CLI issued another request. The first exchange has unknown remote outcome. That round stays out of all matched medians and its HTTP aggregate is unknown. Kotel did not resubmit it.

On an isolated loopback broker, truncating the upload after 41 ms produced a read failure and HTTP 400. Stalling the upload until the read deadline produced unexpected EOF at 10,001 ms. Neither observation identifies the live error. Future controls should distinguish a failed upload from a relayed engine rejection without retaining request bodies.

### Discarded stdin prototype

| CLI | Round | Direct | Old | Prototype |
| --- | --- | --- | --- | --- |
| opencode | 1 | 1608 / 6525 / 2 | 2656 / 5639 / 2 | 1381 / 10175 / 2 |
| opencode | 2 | 2409 / 6188 / 2 | 1891 / 4566 / 2 | 1406 / 3936 / 2 |
| opencode | 3 | 2224 / 4738 / 2 | 1998 / 6335 / 2 | 3497 / 7162 / 2 |
| opencode | 4 | 2427 / 9819 / 3 | 2473 / 6131 / 2 | 1572 / 4087 / 2 |
| opencode | 5 | 1961 / 4769 / 2 | 2033 / 4922 / 2 | 1311 / 5769 / 2 |
| opencode | 6 | 2435 / 5039 / 2 | 1889 / 6866 / 3 | 1276 / 3926 / 2 |
| opencode | 7 | 1740 / 4320 / 2 | 1721 / 5644 / 2 | 1723 / 4538 / 2 |
| qwen-code | 1 | 1377 / 4110 / 2 | 1506 / 4189 / 2 | 887 / 6909 / 2 |
| qwen-code | 2 | 1718 / 4338 / 2 | 2211 / 5463 / 2 | 868 / 3789 / 2 |
| qwen-code | 3 | 1989 / 6201 / 2 | 1287 / 4889 / 2 | 902 / 5620 / 2 |
| qwen-code | 4 | 2267 / 8204 / 2 | 1608 / 4950 / 2 | 1085 / 3825 / 2 |
| qwen-code | 5 | 1272 / 10039 / 2 | 1374 / 4113 / 2 | 952 / 3583 / 2 |
| qwen-code | 6 | 1368 / 4137 / 2 | 1305 / 9954 / 2 | 1012 / 3935 / 2 |
| qwen-code | 7 | — | — | — / 1088 / 0 † |

The prototype delayed stdin. Qwen Code exited before inference in round 7 after a 1,078 ms lookup. Its installed reader waits just 500 ms for initial input. The prototype was abandoned. A separate 2,200 ms fixture reproduced the failure. The final version sends stdin immediately and holds the authenticated model POST until discovery succeeds.

## Local fixtures

Real CLIs, deterministic loopback tool call and response, no inference host. A fixture verifies the runtime ID and the file contents in the second request. Columns show first POST / total. The warm median excludes the first measurement.

| Series | Delay | CLI | Route | 1 | 2 | 3 | 4 | 5 | 6 | Warm |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| final | 0 | opencode | old | 1157 / 1314 | 1225 / 1393 | 1250 / 1397 | 1102 / 1248 | 1195 / 1344 | 1142 / 1304 | 1195 / 1344 |
| final | 0 | opencode | new | 1269 / 1403 | 1187 / 1338 | 1334 / 1520 | 1095 / 1240 | 1097 / 1242 | 1200 / 1381 | 1187 / 1338 |
| final | 0 | qwen-code | old | 659 / 803 | 743 / 900 | 688 / 843 | 607 / 749 | 688 / 840 | 640 / 787 | 688 / 840 |
| final | 0 | qwen-code | new | 693 / 844 | 670 / 820 | 649 / 794 | 668 / 825 | 638 / 774 | 657 / 819 | 657 / 819 |
| final | 800 | opencode | old | 1859 / 1982 | 1895 / 2043 | 2142 / 2309 | 1934 / 2097 | 1949 / 2107 | 1800 / 1933 | 1934 / 2097 |
| final | 800 | opencode | new | 1100 / 1221 | 1193 / 1370 | 1100 / 1235 | 1049 / 1187 | 1142 / 1294 | 1065 / 1198 | 1100 / 1235 |
| final | 800 | qwen-code | old | 1398 / 1538 | 1410 / 1543 | 1425 / 1566 | 1451 / 1594 | 1404 / 1546 | 1463 / 1627 | 1425 / 1566 |
| final | 800 | qwen-code | new | 807 / 940 | 806 / 925 | 807 / 958 | 806 / 929 | 808 / 946 | 807 / 929 | 807 / 929 |
| pilot | 0 | opencode | old | 1899 / 2090 | 1370 / 1531 | 1470 / 1654 | 1319 / 1510 | 1351 / 1512 | 1019 / 1161 | 1351 / 1512 |
| pilot | 0 | opencode | new | 1539 / 1749 | 1195 / 1361 | 1358 / 1562 | 1123 / 1271 | 1219 / 1405 | 1123 / 1269 | 1195 / 1361 |
| pilot | 0 | qwen-code | old | 800 / 994 | 758 / 970 | 690 / 869 | 621 / 772 | 655 / 805 | 592 / 735 | 655 / 805 |
| pilot | 0 | qwen-code | new | 906 / 1051 | 691 / 837 | 952 / 1136 | 642 / 787 | 708 / 896 | 728 / 879 | 708 / 879 |
| pilot | 800 | opencode | old | 1856 / 1992 | 1912 / 2052 | 1844 / 1978 | 1922 / 2071 | 1799 / 1934 | 1891 / 2015 | 1891 / 2015 |
| pilot | 800 | opencode | new | 1365 / 1508 | 1352 / 1501 | 1354 / 1502 | 1420 / 1597 | 1384 / 1548 | 1552 / 1705 | 1384 / 1548 |
| pilot | 800 | qwen-code | old | 1410 / 1562 | 1369 / 1519 | 1477 / 1627 | 1451 / 1599 | 1348 / 1501 | 1437 / 1575 | 1437 / 1575 |
| pilot | 800 | qwen-code | new | 965 / 1120 | 1033 / 1206 | 987 / 1135 | 980 / 1135 | 967 / 1101 | 967 / 1140 | 980 / 1135 |

| Diagnostic | Route | CLI | First | Total | Requests | Result |
| --- | --- | --- | --- | --- | --- | --- |
| fixture-800 | old | opencode | 1951 | 2069 | 2 | pass |
| fixture-800 | old | qwen-code | 1536 | 1664 | 2 | pass |
| fixture-800 | prototype | opencode | 1314 | 1451 | 2 | pass |
| fixture-800 | prototype | qwen-code | 1000 | 1142 | 2 | pass |
| fixture-2200 | prototype | qwen-code | — | 2213 | 0 | failed |
| fixture-2200 | final | qwen-code | 2214 | 2329 | 2 | pass |
| fixture-2200 | final | opencode | 2206 | 2272 | 2 | pass |

With no forced lookup delay the final warm total changed by −6 ms and −21 ms for OpenCode and Qwen Code. With 800 ms added to model discovery, the medians changed by −862 ms and −637 ms respectively. These runs isolate initialization from model generation. Process and scheduling variation remain.

## Benchmark and statistics

| Suite | Harness | Elapsed | Steps | TTFT | Status |
| --- | --- | --- | --- | --- | --- |
| gsm8k | kotel | 2691 | 1 | 1019 | passed |
| bfcl | kotel | 2168 | 1 | 704 | passed |
| gsm8k | opencode | 7577 | 2 | 1034 | passed |
| bfcl | opencode | 3660 | 2 | 945 | passed |
| gsm8k | qwen-code | 3722 | 2 | 1615 | passed |
| bfcl | qwen-code | 3690 | 2 | 1444 | passed |

The isolated supervisor runner used the normal paired model proxy. All six trials passed. BFCL took 9,518 ms and GSM8K took 13,991 ms. The whole run took 23,524 ms including orchestration. The reopened copy matched every trial status, elapsed time, step count and verifier note, both suites and the total. This small control did not reproduce the earlier timeout.

Weekly local-provider usage queries returned no coverage gaps before or after the final series. Task counts and token totals were identical on each computer across those two snapshots. Mac query times were 14 and 12 ms, PC-1 query times 1,208 and 817 ms. These isolated trials do not contribute ordinary task records.

## Checks

| Directory | Check | Wall seconds | Exit |
| --- | --- | --- | --- |
| First | original | 1.405 | 0 |
| First | buildbase | 1.137 | 0 |
| First | slowbase | 4.269 | 0 |
| First | build1 | 0.598 | 0 |
| First | slow1 | 2.935 | 0 |
| First | before-build | 0.987 | 0 |
| First | after-build | 0.943 | 0 |
| First | unit1 | 4.547 | 0 |
| First | contrast | 70.837 | 0 |
| First | matrix | 228.432 | 1 |
| First | timeout-before | 3.331 | 1 |
| First | timeout-after | 5.623 | 0 |
| First | ready-race | 5.717 | 0 |
| First | final-race | 18.418 | 0 |
| First | cross | 92.905 | 0 |
| First | gateway | 26.045 | 0 |
| First | reopen | 3.27 | 0 |
| First | upload-fixture | 11.545 | 0 |
| First | adapter-mode | 1.798 | 0 |
| First | full | 1207.752 | 1 |
| First | full-final | 1368.766 | 1 |
| First | full-standard | 1507.622 | 0 |
| First | export-alone | 12.35 | 0 |
| First | owner-alone | 10.683 | 0 |
| Final | before-build | 0.193 | 1 |
| Final | baseline-build | 0.717 | 0 |
| Final | after-build | 0.684 | 0 |
| Final | matrix | 154.786 | 1 |
| Final | base-diag | 0.915 | 0 |
| Final | new-diag | 0.873 | 0 |
| Final | second | 139.926 | 0 |
| Final | contrast | 63.465 | 0 |

Wall times include setup and are nested for the matrices. The prototype matrix and long-delay reproduction stopped on the stdin bug. The first attempt to build the baseline for the final comparison included new test files in the old source overlay. Excluding those files restored the unmodified baseline. The final matrix stopped on the HTTP error, then continued at round 5 with failure classification enabled. No failed trial was replayed.

The first full run exceeded the 3 s usage export deadline under concurrent load. The next check ran under a restrictive umask of 077. The coordinator test expects to create a file with mode 0640, and an owner-question test also hit its wait limit. With the original shell umask of 022, the permission test passed twice and the complete scripts/check.sh passed in 1,507.622 s. Separate race checks passed for owner questions and both usage stores. The two exports of 1,501 tasks took 400.064 and 404.306 ms. No assertions or time limits were relaxed.

The localagent race suite passed three times. scripts/check-builds.sh compiled the application and tests for macOS arm64 and amd64, Linux amd64 and Windows amd64. The checks used the Mac for execution.
