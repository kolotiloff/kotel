# T-585 · Note status, Antigravity continuations and shared agent discovery

Baseline `88d4e13c`. Both versions used the same two-peer loopback fixtures, with fresh stores and test profiles. Each pair used the same synthetic assignment, operations and notes. Kotel handled project routing, task state and MCP delivery. Scripted agents supplied the worker and coordinator actions. Token counts use the same offline SmolLM2 tokenizer, excluding a beginning-of-sequence token.

## Looking up a note

The coordinator sends a correction with its task ID, operation ID and text. To read the recorded status it can now call `note_task({"op_id":"fixture-note"})`. The lookup reads the issuing project's local record. A link outage can delay the next recorded state. The old submission form continues to return the recorded state for an identical retry.

| Tool arguments for a status check | Before, bytes | After, bytes | Before, reference tokens | After, reference tokens |
|---|---:|---:|---:|---:|
| 147-byte note | 234 | 24 | 71 | 9 |
| 6,230-byte note | 6,417 | 24 | 1,945 | 9 |

Across eight paired scenarios, 25 lookup replies were byte-identical across versions, covering submitted, requested, queued, delivered, unconfirmed and undelivered states. The delivered response in both examples was 97 bytes or 27 reference tokens. The transport fixture also checked pagination, worker acknowledgment, follow-up, one logical delivery and one final report. Separate store and MCP tests exercised cross-project operation ID collisions, incoming remote task mirrors, owner notes, missing operations and invalid argument combinations. Repeated lookups made no database commits.

## Antigravity continuing a task

The project peer queued two distinct corrections, one during each of the first two runs. The third run finished the same task. The current request remained complete and matched across versions after substituting the fixture's generated task ID and folder. For each continuation we checked that the input had the relevant instructions, notes and reports and that the persistent journal retained the original briefs.

| Run | Actual MCP page bytes, before → after | Pages, before → after | Reference tokens, before → after, with matching identifiers |
|---|---:|---:|---:|
| Initial task | 2,183 → 2,183 | 1 → 1 | 520 → 520 |
| First continuation | 3,814 → 2,989 | 1 → 1 | 945 → 720 |
| Second continuation | 5,378 → 3,638 | 2 → 1 | 1,362 → 887 |

The second continuation previously contained three copies of the assignment and rules, and two copies of each held report. The shorter brief contained one copy of each, along with both corrections. The table counts the actual text of every MCP page including continuation instructions. With each fixture's own generated identifiers, the corresponding before/after counts were 520/518, 945/718 and 1,362/885. Unit checks also covered changed fields, incomplete turns and older unstructured history.

## Does the coordinator know how to use its own Antigravity?

The earlier startup guidance directed the coordinator to run the whole task on the computer with the CLI installed. A later sentence described the shared-CLI capability. We replaced this conflicting guidance with one example in the external coordinator's MCP initialization, the in-app coordinator's startup instructions, the project coordinator skill and the task tool descriptions.

The coordinator reads `list_agents`. A reachable personal-network project computer accepting tasks must advertise the project and `workspace_tools`. For its own shared Antigravity, the coordinator selects the computer ID in the `this=true` entry and a model listed in that agent's `workspace_models`. It submits `agent=antigravity`, the target project as `computer`, the CLI host as `agent_computer` and that exact model selector.

The paired test used the real coordinator MCP subprocess and a scripted native Antigravity CLI on the coordinator's computer. The project peer had **no configured CLI**. In each build the coordinator discovered the route, started one task, and received its final report through `wait`. The worker read the test file and wrote the result on the project peer. The file stayed there. Startup tests separately verified the routing instructions for both coordinator entry points. Autonomous model selection, live provider billing and deployment to working computers were outside this check.
