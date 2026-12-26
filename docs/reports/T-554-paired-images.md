# T-554 · Reading images from a paired project

The project computer in 1.0.53 split every file into numbered text lines. The paired agent host always returned a text block. Sending a screenshot in a final report uses another path.

## Contract

Both endpoints need the new build. Use `kotel_task.read_file` with the project-relative path. A PNG, JPEG or static WebP produces one MCP image block containing its MIME type and base64 data. The ordinary text path keeps its line numbers and ranges. An invalid image or over-limit source returns a tool error. A mixed-version pair rejects supported image paths with update guidance.

The project computer checks the usual read policy and limits input to 16 MiB, 16,777,216 pixels and 16,384 pixels per side. The preview fits 2,048 pixels on the longest side and 1 MiB before base64 encoding. Small valid images retain their bytes. Large previews preserve aspect ratio and use PNG for transparency. Opaque previews may use JPEG. The original file stays untouched.

## Verification

- The isolated paired test runs a project worker, a model proxy and an agent host with a stand-in CLI. Check the MCP result type and decoded bytes, denied out-of-project reads and normal text and write calls in the same session.
- File tests cover casing and signature detection, malformed input, size limits, transparency, text ranges and mixed-version behavior.
- Live visual recognition is pending. On a disposable pair with both clients updated, use a fresh task and a reference whose contents are absent from the prompt. Confirm the model describes the visible details after a project read. Do not use working sessions.
