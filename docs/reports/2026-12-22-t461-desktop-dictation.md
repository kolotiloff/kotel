# T-461 — Local desktop dictation

## Scope

The Windows and Linux window can use the existing composer and voice settings. The window owns the microphone. The Go recognizer handles only signed 16-bit mono samples at 16 kHz, for at most 60 seconds. A separate 10-second check offers local playback. Start and stop with the microphone or Ctrl+Shift+D inside the text field. Escape cancels. Selecting a model and recording do not submit a task.

The top document owns one recorder for all panes. WebView2 keeps its permission prompt. WebKitGTK exposes a microphone confirmation only for an audio-only request with the right page active. A preview has no microphone permission. The [WebKitGTK permission request](https://webkitgtk.org/reference/webkit2gtk/stable/class.UserMediaPermissionRequest.html) provides separate device flags. The window uses Web Audio, releases tracks before inference and ignores cancelled results. No recording goes into the project or the network task protocol. The local worker removes its temporary wave and text files after the recognizer exits.

The package embeds a pinned CPU build of whisper-cli and its license in the single executable. Tiny, Base and Small use the same verified multilingual weights as on macOS, downloaded only on request. The desktop implementation currently offers Whisper only. Existing native macOS recognition and model selection remain separate.

## Verified

- Go race tests with simulated downloads and a test recognizer cover checksum failure, cancellation, fallback to an unavailable model, preference persistence, recognition failures and cleanup. The loopback handler checks window credentials, origin, permitted actions, language, byte count and method.
- A synthetic tone in Chromium and WebKit exercised the real Web Audio capture path with a substitute media device. Both engines inserted a mocked result at a selection, kept the draft after cancellation and recognition failure, released tracks even after a late permission result, reported denial and a missing device, and made no task submission. The existing macOS bridge fixture and speech race suite also passed on both engines.
- A separate isolated macOS run used an installed whisper-cli and a verified copy of Whisper Tiny with a synthesized Russian sentence. Two offline recognition calls returned the sentence. Both Chromium and WebKit then passed that audio through the window, the local HTTP handler and the actual recognizer. Each replaced only the selection, left surrounding text in place and released the input track.
- Test packaging with distinct placeholder payloads verified that each of the Windows and Linux x64 and ARM64 update archives contains one program with the matching payload and license. These are packaging tests only.
- The first full run timed out in the existing five-second coordinator version check under parallel load. That check passed five isolated race runs. The complete macOS race suite passed on repetition with four concurrent packages and unchanged test deadlines. Module verification, vet and compile-only checks of binaries and tests passed for macOS arm64 and amd64, Linux amd64 and Windows amd64. Picture attachments, composer commands and task pane tests passed on Chromium and WebKit.

## Native build checks

[Initial checks](https://github.com/kolotiloff/kotel/actions/runs/51079455397) on `8a8c2296` built and started the recognizer on both Linux architectures and Windows x64. On Windows ARM64 the pinned ggml CPU backend rejected the default MSVC compiler during configuration. This blocked packaging. The macOS Go 1.25 job was cancelled without a recorded step. The other Go jobs and the window checks passed.

Select the ClangCL toolset only on Windows ARM64. Keep the existing architecture and static runtime settings. A local shell syntax check and a simulated CMake invocation for all four targets verified argument selection and executable staging. The full macOS checks passed with four concurrent packages after the toolset change. The Windows ARM64 build and downstream package checks still need the native runners.

## Native acceptance still required

The host for these checks was macOS. No physical Windows or Linux microphone was accessed. Verify the four native CPU builds and the packaged executables. On each desktop test permission denial, a missing input, download cancellation, installation, model selection, test playback and Russian dictation in both a new draft and a reply. Repeat offline. Check cancellation while recording and during inference, then switch tasks mid-recording. Verify no draft was sent and the device is available to other applications. On Linux check WebKitGTK media support and GStreamer capture plugins. No release was made.

## Follow-up acceptance

[Checks on bc5a93bb](https://github.com/kolotiloff/kotel/actions/runs/51103661951) built and started all four recognizers. The Windows and Linux package checks and both signed upgrade fixtures passed, as did macOS stable. The macOS Go 1.25 job was cancelled before setup, including on an isolated rerun.

For a dedicated acceptance run include `[x] Run desktop dictation acceptance` in the same-repository pull request description before pushing. The job stages the native recognizer from that run, embeds it with the package build tag and uses an isolated profile. It downloads the Denis voice and Whisper Small through the existing managers. It synthesizes one Russian sentence locally and uses a file-backed virtual microphone in Edge on Windows and Chromium on Linux. It checks recognition after reopening the model, draft selection replacement, cancellation, track release, cleanup and absence of task writes. This is separate from tests of physical capture and the desktop shells.

On macOS a local test sent a previously synthesized Russian recording through Chromium's file-backed input and the actual local recognizer. The first run recognized the sentence but counted empty metadata polls as writes. The test now handles that read-only poll separately. The repeated test passed with editable text around the selection preserved, no task submission and both tracks released.

## Recognition quality

In the [first native run](https://github.com/kolotiloff/kotel/actions/runs/51122373015), Edge on Windows and Chromium on Linux received a transcript from the real local handler. Whisper Tiny missed the required word “проверка” on both systems. The test stopped at that assertion. This run does not verify the subsequent cancellation checks.

On macOS, a separate local control synthesized the same sentence with the Denis voice. Tiny returned “проектка” when reading the audio directly, both with automatic language detection and explicit Russian. It returned “пообедка” through the file-backed device, even with a second of leading silence. On the same recording, Small produced all the words correctly with either language setting and through the window. A second recording generated with the pinned v1.13.0 synthesizer also passed all three Small checks on macOS. This isolates an accuracy problem on this particular voice. It does not measure typical accuracy on a human speaker.

The next acceptance run uses Small with the same phrase and required word stems. The capture file starts with one second of silence so the browser has time to connect the worklet. The production selection and language defaults are unchanged. On `48d3c389`, [Windows Edge](https://github.com/kolotiloff/kotel/actions/runs/51128128825/job/157893459876) and [Linux Chromium](https://github.com/kolotiloff/kotel/actions/runs/51128128825/job/157893459809) returned the full phrase correctly. Selection replacement, cancellation, track release, recording cleanup and no task writes all passed. Physical device checks remain with the owner.
