# T-603 paired Antigravity acceptance, 2026-12-30

On macOS, the paired project and agent-host test used fresh fixtures and separate Antigravity 1.6.6 sessions with `gemini-4-neon-medium`. An external test overlay restored the installed CLI environment inside the isolated test runner and traced tool calls. The project sent a synthetic picture through the Workers room. No live project, user conversation or task content was used.

| Case | Observed result |
| --- | --- |
| Baseline | A small PNG worked. A noisy 1600 × 950 JPEG became a cache reference and local reading was denied. |
| Large chat image | The worker fetched the JPEG with `project_chat` and returned the four panel colors in order, red, blue, yellow and green. The task prompt did not supply the colors. |
| Detail | In a separate run, the worker called `inspect_image` on a 60 × 60 region starting halfway across the source and correctly reported yellow. |
| Startup | A test shim initialized MCP, listed tools, confirmed the presence of `read_task` and exited with code 1 before calling it. The group was empty. The next process ran the installed CLI, read the task once, fetched the picture and returned all four colors. Rechecked after the group handle change. |

The startup case exercises recovery deterministically. It does not establish why the upstream CLI sometimes exits. Ordinary tests use fixtures for persistent startup failure, missing discovery, clean exit, failure after task delivery, bounded previews, stale references and invalid regions. These checks cover the paired task path. They do not constitute a release or a live test on Windows.
