# T-585 · A shared Antigravity worker asks its coordinator

On the isolated project and agent-host pair, a coordinator launched one shared Antigravity task, received its blocking question, answered it, and received the worker's final report. At baseline `310fe1d5` the same question completed the task as a report.

| Step | Observed on the revised pair |
|---|---|
| Coordinator dispatch | `start_task` selected the project peer for the files and the other peer for its shared Antigravity CLI. |
| Worker needs a decision | The worker read the task through native MCP and sent a question containing quotes, Cyrillic text and a line break. The task entered `waiting_coordinator`. The coordinator received the question in `wait`. There was no report or runnable continuation. |
| Coordinator answers | The coordinator answered the question by ID. Repeating the same answer operation queued exactly one continuation. The supervisor resumed the stored Kotel session for the same task, shared host and model. The next `read_task` contained the original question and the complete answer. |
| Worker finishes | The worker used the selected value in its ordinary final reply. The task reached `done`. Its history contained one question, one answer and one report across the initial and answer runs. |

## Worker contract

When the project-side worker manages a shared Antigravity task for the coordinator, the first page of `read_task` explains both ways to end the current run. A normal final reply becomes the report. To pause for the coordinator, the worker sends the entire final reply as `KOTEL_ASK "Which file should I use?"`. The argument is one JSON string. The worker's chat tool refers to the current task instructions for blocking questions. The same brief carries the answer on resumption.

The project worker decodes the question after a successful CLI turn and records it through the existing task receipt. The regular task lifecycle publishes the question when the run closes. Only the question text appears in the conversation. A malformed reserved reply fails the run. Ordinary reports containing a question mark, a quoted example or a fenced block retain their original meaning. The image trailer remains available on reports.

## Coverage

The paired check used two isolated loopback stores, the production coordinator MCP, the project-side worker executable and the remote project MCP endpoint. The supervisor launched and closed both worker runs through its usual task path. The fixture read the assigned session ID from storage and verified its reuse on the answer run. A scripted Antigravity CLI read its brief over MCP on each run. Its responses exercised the actual delivery path without an authorized provider account. Both briefs included the current question and report instructions. The chat tool and its rules referred to the available workflow.

Runner regression checks covered a lost transport response recovered from the host, a refused receipt, malformed or mixed question/report output, ordinary report delivery, another shared provider and direct owner chats. The recovery case had one launch and one recorded question. The refused receipt produced a failed run and zero reports. User workspaces and working Kotel clients were outside the test.
