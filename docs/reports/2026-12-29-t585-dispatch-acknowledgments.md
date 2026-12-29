# T-585 · Waiting instructions in task dispatch acknowledgments

The first successful `start_task` acknowledgment in a coordinator connection gives the full waiting instructions. Subsequent acknowledgments in the same delivery mode carry a short reminder. Each includes the task ID, a safe event cursor and either the ready-to-run background watch command or a concrete active `wait` call. A change of delivery mode restores full instructions. The first dispatch acknowledgment and the first wait reply are tracked independently.

## Six remote tasks

| Acknowledgments | Bytes before | Bytes after | Reference tokens before | Reference tokens after |
|---|---:|---:|---:|---:|
| First | 1,354 | 1,259 | 374 | 356 |
| Next five together | 6,970 | 2,740 | 1,986 | 1,091 |
| **All six** | **8,324** | **3,999** | **2,360** | **1,447** |

Through six launches the change saved **913 reference tokens (38.7%)**. With generated IDs and temporary paths replaced by identical values on both sides, the totals were 2,381 and 1,462, a difference of 919 tokens. The [earlier estimate](2026-12-29-t585-worker-activity.md) removed the waiting field entirely from five replies. Here those replies keep the command, cursor and short reminder.

The baseline was `2d109ab7`. Both versions used the same six assignments on the isolated two-peer fixture, actual MCP coordinator and task servers, supervisors and watcher. Scripted worker CLIs produced the reports, and a local test receiver recorded the coordinator wake. The SmolLM2 reference tokenizer counted each complete MCP acknowledgment text separately. These counts cover the dispatch replies only. Cloud model usage and cache billing were outside this run.

## Report delivery

- On both builds the coordinator received six complete reports with six distinct assigned task IDs in one wake, advanced from cursor 0 to 30 and received no duplicate events on the next wait. The worker queue had no pending runs.
- The revised coordinator executed the watch command from its sixth acknowledgment directly. The old command required substituting the cursor into a template.
- In the interleaved check, the coordinator started at cursor 5. The first worker reported before the remaining five were assigned. All six start acknowledgments retained cursor 5. The returned command woke the coordinator, which received all six reports and advanced to 35. A second wait was empty.
- With six concurrent MCP requests, the first acknowledgment written carried the full instructions, the other five carried the reminder, and the coordinator received exactly one report per task.
- The regression tests cover a nonzero initial task-list cursor, a rejected launch, an idempotent retry, an unread report during another task listing, delivery-mode changes and a failed response write.
