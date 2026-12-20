# T-531 — Model discovery and Mac launch ownership

## Reproduction and repair

A Dock bookmark opened a review installation at 1.0.46. The background client also reported 1.0.46. Project integrations targeted the stable installation at 1.0.42. An alias for the previous application name resolved to that same stable installation. Updating the copy launched by the Dock had left those integrations behind.

Verified the signed 1.0.47 release package, exchanged the installed bundle, repaired the Dock URL and bookmark, checked for local work and restarted the desktop and its idle client. The legacy name still resolves to the installed bundle. The running client matched its bundled executable byte for byte. Both coordinator servers reloaded from the installed app. Two existing transports remained attached to their parent chats and forwarded calls to the new servers. Three remote jobs were still running after reconnection. The test installation was retired. The Windows peer reported 1.0.46. A separate preview was found on disk. Its presence does not identify a running process. The two diagnostic tasks were archived. No peer was updated.

The candidate checks an ordinary Mac launch against both Applications folders before acquiring the desktop lock or starting the bridge. A duplicate activates the running installation, or offers to open the installed app. Cancellation or a failed handoff exits the duplicate. Dedicated preview bundles keep their own path. Existing releases cannot enforce this rule when launched independently.

## Separate catalog issue

A fresh read-only coordinator request to installed 1.0.47 returned eight Codex choices and 49 OpenAI API choices. The account list added models that were never selected. Replaying just the public model IDs in a private test store with a fake key reference produced the same eight selectors in both groups after filtering. The window view and coordinator agreed, including the effort settings. No paid inference ran. A paired fixture also checks the narrower intersection when the host lacks a selected model. Explicit supported API requests keep their original validation.

Local agent IDs are executable bindings. Resolve their names, runtime models and harnesses on the executor. A missing peer record cannot inherit another computer's bindings. API billing has its own agent entry.

## Verification

- The full `bash scripts/check.sh` suite passed on macOS arm64 with Go 1.27.5.
- The composer and API source browser scenarios passed in Chromium and WebKit. The saved selection was checked independently in the Go window view and coordinator response.
- The Swift desktop type check and bundle tests passed on macOS. The fixture covered a second regular copy, both installation domains, an alias, the saved bookmark and an interrupted rename. The status item now loads the existing template mark at 18 points. The released application still uses the old symbol.
- Three isolated guard cycles covered a wedged child, a single replacement, explicit quit and loss of the parent with an open pipe. The desktop fixture reused the same supervisor and preserved the queue across reconnections with zero attempts. Restart, unsuccessful update and coordinator relay tests passed. No emergency recovery service was installed.

An interactive run of the new duplicate prompt and menu bar icon in a distributed app remains pending. No new release was authorized.

## T-532 — Short process observation for stage 5

On the restored Mac, sample the four processes identified by the active supervisor and its parent chain every five seconds for 180 seconds. All 37 observations had a single desktop and the same four identities and parent links. Four checks at one-minute intervals found zero local agents working and three tasks on remote computers. Local software tests ran during the interval. This is a connected observation under background traffic. A quiet baseline across all systems is still needed.

| Process | Median CPU, % | Peak sampled CPU, % | Resident memory, MiB |
| --- | ---: | ---: | ---: |
| Window | 0 | 0.1 | 98.4–100.4 |
| Guard | 0 | 0 | 0.6 |
| Window bridge | 0 | 0.2 | 27.9–28.2 |
| Client | 3.5 | 18.8 | 49.0–50.6 |

No temperature reading or separate GPU measurement was available. This sample cannot rule out long-lived resource growth, and does not include WebKit, chat transports or remote workers. Next capture a quiet reference and a comparable remote-task interval. Keep takeover and rollback disabled until verified independently with disposable profiles.
