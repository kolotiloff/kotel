# T-547 · API worker feedback

24 December 2026. A second report on 1.0.51 covered five concurrent workers. The user confirmed Astra Medium, harness installation and coordinator progress on that baseline. This follow-up uses local task summaries, isolated tests and synthetic responses. Private prompts, identifiers and logs stay outside the repository.

## Findings and changes

- The recorded API startup errors named a 120-second wait. [T-546](T-546-worker-reliability.md) gives the provider ten minutes to start. It also replaced lifetime tool repeat counts with a recent window. The three reported Luna runs recorded 57, 61 and 74 tool starts. The summaries do not retain all arguments. A specific repeated call cannot be established from those counts.
- Sol Medium and Terra Medium took Chat Completions while Astra Medium and Luna High used Responses for reasoning with functions. Route GPT-6 family reasoning requests with functions through the same adapter. A masked HTTP 400 does not identify a rejected parameter. Check live acceptance separately. Keep request replay disabled.
- Pi's approximately five-minute model waits and two long pauses happened at different stages. Both long pauses ended in manual cancellation with a shell tool still pending. The command summaries cannot establish what each shell process was doing. Require a positive command-specific timeout for bash and PowerShell via the isolated API launch. Give the CLI the requested time and let the model correct omissions before any process starts. No global command deadline.
- An API start and a remote note can see stale peer data. For those two coordinator operations only, wait at most one presence interval plus two seconds on a known pre-dispatch rejection. Repeat all store checks, including access and task state, with the original operation ID. The exact peer snapshots at the time of the reported failures were unavailable.
- Sidebar and archive rows show a key, CLI or local model host only when it differs from the executor. A received task runs here even though its sender is remote. Compare network IDs, including the local alias, independently of display names.
- A validated key-copy dialog asks macOS for informational Dock attention in the background. The signal contains only the action. Dismissal, expiry and explicit approval are unchanged.

## Verification

Paired synthetic tests exercised Sol, Terra and Astra Medium with file reads, responses, tool outputs, a masked rejection and both assignment directions. A separate GPT-5 test still uses Chat Completions. Local and split stores rejected stale starts and then accepted fresh ones. The note test verified no row on stale contact and one delivery after recovery. Fake clock tests cover waiting, cancellation, expiry, definitive errors and uncertain results.

A temporary fixture exercised real Pi 1.10.0 and 1.11.0 CLIs against a loopback model. An omitted timeout produced a correction without writing a marker. A one-second timeout interrupted a four-second sleep. A command with a 1,440-second budget succeeded, and the final reply parsed on each CLI. Separate hook tests exercise both shell names. The approval flow and sidebar host checks passed in Chromium and WebKit. Covered API, CLI and local model sources, matching names on different computers and a task received from a remote computer. The composer checks also passed in WebKit. Inspected full, short, icon-only and ellipsized layouts using the real renderer and fictional activity. Full names remain available on hover. Swift type checking passed on macOS.

Live provider acceptance, native Windows shell supervision, visible Dock attention on a minimized desktop and physical reconnection under load remain open. No real key was copied. No private task was resumed.
