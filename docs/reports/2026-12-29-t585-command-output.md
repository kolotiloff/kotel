# T-585 · Reading a command result without running the command again

The project computer now shows a preview on the first delivery of a long `run_command` result. The preview gives the total byte and line counts, up to two lines from each end, and an opaque `read_file` reference valid for the active worker run. The same interface works through the shared native CLI. Output up to 2 KiB keeps its original form. The tool catalog and small command responses are unchanged.

A single result can be read in full up to 64 MiB with available temporary space. Above 8 MiB the project peer indexes a private temporary file and reads a small window for each requested line range. If an output exceeds 64 MiB or its temporary file cannot be written, Kotel retains the first 8 MiB and the last 8 KiB and reports any missing interval. Up to 32 captures share a 16 MiB buffer budget and a 128 MiB temporary file budget per run. Older results expire when a limit is reached. The worker releases the temporary files on eviction or exit.

## Before and after on the isolated pair

The experiment used the same two linked loopback Kotel peers as the [priority audit](2026-12-29-t585-cache-priorities.md). The baseline ran revision `74dbfaf2`. Each command appended one execution marker and produced 96 lines totaling 4,128 bytes. Kotel routed the task, correction, acknowledgment and report between the peers. A scripted worker selected the calls. The request sequences were replayed on the same local SmolLM2-135M-Instruct engine (llama.cpp b13146), with the full tool catalog, cold cache for the first request and the same slot for later requests. One generated token per request exposed the engine's cache counters.

| Worker behavior | Model requests | Whole input | Processed fresh | Read from cache |
|---|---:|---:|---:|---:|
| Original full command result | 7 | 30,965 | 4,872 | 26,093 |
| Initial preview | 7 | 23,081 | 3,558 | 19,523 |
| Initial preview and a subsequent read of lines 48–49 | 8 | 27,156 | 3,716 | 23,440 |

For this comparison only the incidental test directory and task/note IDs were matched across runs. The real output handle, tool calls and response contents were preserved. The preview saved 1,314 fresh tokens (27.0%) and 6,570 cached tokens. Including the extra read still saved 1,156 fresh tokens (23.7%) and 2,653 cached tokens. With the original unnormalized request bodies the three fresh/cached pairs were 4,921/26,387, 3,602/19,808 and 3,762/23,780. The first command result, including the pending-note hint, went from 4,213 bytes and 1,463 reference tokens to 400 bytes and 149 reference tokens.

## Delivery and failure controls

- Each of the four built-in worker runs (baseline, preview, middle read and nonzero exit) produced one execution marker, acknowledged its note and delivered exactly one expected coordinator report.
- In the nonzero case the first response kept exit status 23. The test removed the original source file before requesting lines 48–49. The worker retrieved the missing stderr diagnostic from the captured stream and included it in its final report.
- A larger paired check produced 10,240,000 bytes across 80,000 lines. After the input file was deleted, the worker opened lines 70,001–70,002 at byte offset 8,960,000, beyond the memory prefix and more than a megabyte before the end. Both lines were exact, the note was acknowledged, and the coordinator received one report from one command execution.
- A separate paired run used a scripted Antigravity CLI through the native task MCP path. The command exited with status 17, the worker opened the same requested range, acknowledged its note and delivered one exact report. The execution marker again contained a single entry.
- Local regressions cover partial output after a timeout, continued access after the original file is removed, denied edits, isolation between workers sharing a project folder, and the existing repeated-failure guard. Long lines can be retrieved over successive bounded pages. After context compaction the worker can request an index of this run's retained references.

The complete local worker package passed its macOS race tests. The worker package also cross-compiled for Windows and Linux on amd64. Native Windows and Linux execution was outside this acceptance run.

The figures measure a specific scripted workflow on a local model. They do not measure hosted billing or the effect on autonomous tool selection. No working computer, production account or live agent session was used.
