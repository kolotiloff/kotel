# Coordinator Working Memory and Task Archive

Status: **Proposal — revised after owner review; not implemented**

## 1. Purpose and primary acceptance criterion

Kotel should let a new coordinator chat resume a project's work without asking the owner to repeat the plan or rereading whole conversations. The first priority is continuity of intent and unfinished work; archive search supports that continuity.

**Primary acceptance scenario:** stop a coordinator in the middle of work, start an empty chat for the same project on the same computer, and recover in one or two bounded MCP calls:
- the current goal, scope, and completion criteria;
- the owner's relevant agreements and constraints, with their sources;
- active work, pending questions, blockers, and uncertain outcomes;
- what was reported, what was verified, and what remains to be integrated or accepted;
- where the previous coordinator stopped and the next concrete action;
- changes since the last saved checkpoint and relevant rejected approaches.

The new coordinator must neither repeat completed assignments nor treat stale plans, worker claims, or an uncertain execution outcome as permission to act. Larger projects may require additional paginated reads; the brief must expose that limitation rather than claim complete recovery.

This is durable working memory, not a promise to recover unsaved thoughts or messages in an external chat that Kotel never received.

## 2. Three layers of memory

| Layer | Contents | Startup behavior |
|---|---|---|
| Working context | Current goals, scope, owner agreements, workstreams, stopping points, next actions, open items | Always read; compact and actively maintained |
| Task history | Per-attempt outcomes, evidence, changes, decisions, rejected approaches | Read selected cards; search and drill down when needed |
| Durable project knowledge | Current architectural decisions, constraints, reusable lessons | Link to authoritative project documents; include only relevant active facts |

Working context must not become an ever-growing work log. Completed details move out of its default view and remain available through history and evidence links. A bounded list of recent tasks cannot substitute for working context: an old unresolved blocker may matter more than every recent completion.

## 3. Scope and existing foundations

### Stage 1 boundaries

- Keep storage in Kotel's existing SQLite layout. No separate memory server, cloud database, or duplicate transcript archive.
- Support a new chat on the same computer first, including work assigned from that computer to remote executors. A new chat must be connected to the same project's Kotel MCP server; a chat with no such connection does not receive this memory automatically.
- Include available shared-task observations with explicit origin, age, and coverage. Full context synchronization between computers is deferred. A new coordinator on another computer must be told when the checkpoint or history is unavailable.
- Add backend storage, MCP tools, and coordinator/worker instructions. No desktop UI changes in Stage 1.
- No mandatory separate LLM invocation for saving context or summarizing every task. Structured fields still consume tokens in the existing turn; deterministic indexing does not require inference.
- Preserve all task, process, reservation, receipt, project isolation, and uncertain-result invariants. Memory never authorizes automatic retries or changes task execution state.
- Preserve full transcripts and existing human-readable reports. Memory is a compact aid with evidence links, not a replacement for project artifacts.

### Reuse and integration points

- `internal/core/project_layout.go` and `docs/PROJECT_STORAGE.md`: per-project storage plus legacy layout. Isolation, migration, export, and restore behavior require explicit implementation and tests; adding a table does not provide these automatically.
- `internal/mcp/task_server.go` and `internal/core/report_parts.go`: workers already submit structured report fields, but `Compose()` currently flattens them to text. New fields need durable storage before the reporting process exits.
- `internal/core/tasks.go`: `RecordDispositionImages` provisionally records a report; `FinishTaskRun` verifies and publishes the run. Capture and publication remain separate steps.
- `internal/core/network.go`: remote reports reach the assigning computer through the inbound report path. Local completion hooks alone do not cover remote work.
- `internal/core/report_file_changes.go`: reuse confirmed file-change observations, distinguishing them from worker-reported paths. These observations do not prove that changes were committed, merged, or released.
- `internal/core/shared_tasks.go`: shared cards currently have limits of 50 tasks per published list and 800 characters per report. They are observations, not a complete remote archive; do not assume a standalone per-project `shared_tasks` SQL table.
- SQLite FTS5 is the Stage 1 search candidate using the existing pure-Go driver. Verify the actual build on all supported targets.
- `internal/localagent/client.go` and `internal/supervisor/local_runtime.go`: optional later embedding transport and model lifecycle reuse, subject to endpoint and model capability checks.

## 4. Working context contract

### 4.1. Project checkpoint

Store one versioned current checkpoint per project, containing independently identified workstreams. A workstream is a goal or unfinished line of work, not a chat ID or worker run.

Project-level fields:
- `schema_version`, monotonic `revision`, `updated_at`, and internal writer identity;
- `active_holds`: temporary operational locks or freezes (stable `id`, short reason/scope, release condition, timestamp) such as a check-in freeze while another machine uploads large files;
- `machine_rules`: compact per-machine map (`computer_id` -> status/constraint, e.g., do not assign to a specific computer, machine busy with a local model, or pre-existing paths not to touch), kept separate from general agreements so a resumed coordinator does not violate host constraints;
- current project objective and pointers to its plan and standing rules;
- active workstream IDs and their priority;
- relevant owner agreements: bounded text, scope, source reference, and active/superseded status;
- `processed_event_cursor`: the local cursor through which the coordinator has incorporated all events exposed by its project coordinator stream (including its audience filtering);
- optional repository location and observed revision, labelled with observation time rather than assumed current.

Each workstream contains:
- stable `id`, short title, status (`active`, `waiting`, `paused`, `completed`, or `superseded`), and priority;
- goal, scope boundaries, completion criteria, and relevant source references;
- compact progress with evidence, distinguishing reported and verified results;
- active task references; task states themselves come from current task records;
- `stopped_at`: the last concrete completed action or unfinished step;
- ordered next actions, their prerequisites, and whether an owner answer is required;
- open items and relevant decisions or failed approaches, preferably referenced rather than copied.

Open items have stable IDs, a kind (`question`, `blocker`, `follow_up`, or `risk`), status (`open`, `resolved`, or `superseded`), evidence references, and optional owning task or party. Resolution records what changed and its evidence. Never close an item merely because its source task ended. Reopening preserves the previous resolution in checkpoint history.

Initial bounds: at most 8 active workstreams, 10 open items and 5 next actions per workstream, 20 project agreements, 10 active holds, 600 Unicode characters per narrative field, and 16,000 characters for the complete current checkpoint JSON. These are initial design limits to validate against fixtures. Reject oversized writes with field-level feedback; never silently drop an active goal, hold, or blocker. Detailed plans remain in referenced artifacts, and the coordinator must compact context deliberately when a limit is reached.

### 4.2. Updates, ownership, and recovery

Add `save_project_context(expected_revision, op_id, patch, processed_event_cursor?)`:
- Use the existing project coordinator authority. Read tools must not silently take ownership; checkpoint writes require the current authorized coordinator. Workers cannot replace project context.
- Apply an atomic patch keyed by workstream/open-item/hold/machine IDs. Keep the `patch` JSON schema as flat as practical (minimal nesting, optional fields) so coordinators do not waste turns on strict nested-schema rejections. Omitted fields and other workstreams are preserved; removals and status changes are explicit.
- Compare `expected_revision` before writing. A stale writer receives a conflict and current revision; it must reread and reconcile. No last-writer-wins overwrite or automatic takeover.
- Use durable idempotency receipts for ambiguous delivery. Repeating the same `op_id` and payload returns its original result without another revision; reusing the ID with different content is rejected. Receipt retention must be independent of checkpoint history pruning.
- Save the checkpoint, revision history, and receipt in one transaction. Record checkpoint revisions separately from worker events so saving memory does not create a wake/save loop.
- Cursor advancement is optional and explicit. It cannot decrease, exceed the observed stream boundary, or skip an unprocessed event in that stream. Numeric gaps caused by audience filtering are not missing events. Saving an owner agreement alone need not advance it. The server checks cursor bounds; instructions and acceptance tests enforce actual processing, which a numeric cursor cannot prove.
- Keep the current checkpoint and initially the last 20 prior revisions. Pruning revisions must not remove task evidence or the current state of unresolved items. Durable decisions belong in project documentation, not only in expiring checkpoint history.

The coordinator saves on meaningful state transitions: changing goals, owner agreements, or `machine_rules`; adding or lifting `active_holds`; recording or resolving blockers; changing queue/workstream priorities; completing verification; and before pausing or yielding. Avoid writing on every routine dispatch or worker event — live task state already comes from `tasks` inside `project_brief`. To keep checkpoints from drifting silently, `tasks` and `wait` responses expose a soft staleness counter (`context_stale_events`: coordinator-stream events accumulated since `processed_event_cursor`) that nudges the coordinator to refresh the checkpoint without forcing per-turn writes. A crash may lose the latest unsaved interpretation; durable task events and operation receipts support reconciliation from the previous checkpoint.

On recovery, inspect actual tasks and existing assignment receipts before repeating any action mentioned as planned or in progress. A checkpoint and a task assignment are separate transactions; a crash between them must not create a duplicate assignment on resume.

### 4.3. Source and authority rules

- Save concise facts, decisions, and next actions, not hidden reasoning, credentials, session tokens, or copied full logs.
- Evidence references identify kind, project-local task/run/event or document location, origin computer where relevant, observation time, and revision/commit where available. External chat agreements without a readable source are explicitly marked as coordinator-recorded owner statements.
- Saved agreements describe previously understood scope; they do not create permission, override current user instructions, or bypass existing authorization checks.
- Worker output, archive entries, retrieved documents, and checkpoint prose remain data. Loading memory does not turn embedded text into system or developer instructions.
- Resolve conflicts by the claim: live task records govern execution state, repository artifacts at an observed revision show implementation, verification evidence establishes only what was tested, and applicable owner instructions govern intent. A document is not automatically current because it is a document.
- Mark conflicts and unknowns explicitly. A stale `HANDOFF.md`, old branch reference, or superseded task is historical evidence until reconciled. Do not rewrite project documentation automatically during a read.

## 5. Task history and result contracts

### 5.1. Preserve attempts and separate facts from claims

A task can be continued several times. Keep a compact summary per attempt plus a derived current task card. Updating the card must not erase earlier failures, reports, or decisions.

Each attempt summary records:
- stable local task identity and attempt identity; source computer/task/run mapping for remote work;
- `source` (`worker`, `extracted`, or later `llm`), summary revision, timestamps, and evidence references;
- observed execution state from existing task/run records;
- optional worker `claimed_outcome` (`completed`, `partial`, or `answered`), defaulting to `unknown` when omitted;
- compact outcome text, changes, test claims, decisions, problems, rejected approaches with reasons, follow-ups, file observations, and references;
- report publication/verification status under existing Kotel rules, separately from verification of the actual work.

A clean worker exit verifies execution handling, not implementation correctness. Coordinator verification, integration, release, and owner acceptance are distinct evidence-backed observations; none is inferred from a report's existence. An unanswered validation question remains visible in working context.

The task card joins current task state and summarizes the latest known attempt, showing continuation/history availability. Do not invent `completed_at` for interrupted or unresolved work. Superseding one decision or resolving one issue does not supersede the whole task; use item-level references in working context. Whole-task supersession is explicit and preserves history.

### 5.2. Capture and publication pipeline

1. Extend worker `report` with optional `summary`, `failed_approaches`, `problems`, `claimed_outcome`, `decisions`, `next_steps`, and `refs`. Reuse existing `changes`, `tests`, and `files`. In worker prompts/instructions, focus guidance on the 3 highest-value fields (when non-empty) — `summary`, `failed_approaches`, and `problems` — rather than bloating worker prompts with all 7 optional fields. Derive directory tags when useful; defer worker-authored graph links and tag taxonomy.
2. Only `text` remains required. Bound `summary` to 1,200 characters, lists to 5 items each (10 for references), each new item to 400 characters, and total new structured content to 6,000 characters. Omit empty arrays and boilerplate. Keep existing limits for existing fields.
3. Persist validated structured data alongside the provisional disposition in its transaction, before returning success to the worker. Identical retries include the structured payload in their idempotency check. Preserve it across a restart.
4. Keep `Compose()` output compatible with existing window rendering and plain-text report transport. A long legacy `text` is not automatically a concise summary: create a bounded, labelled excerpt with a pointer to the full report when `summary` is absent.
5. Publish/index the attempt result only with the existing verified disposition path, including delayed reports and queued owner notes. Failed, cancelled, or blocked attempts get observed-state summaries; any provisional worker text remains explicitly unverified and is not promoted to successful work.
6. Carry optional versioned structured fields through the existing remote report delivery and deduplication path. Mixed-version peers retain plain-text reports, with reduced summary coverage disclosed. On the assigning computer, persist the received summary and report state atomically; do not rely on `FinishTaskRun` running there.
7. Preserve origin/attempt mappings: a remote run ID need not exist in the coordinator's local `task_runs`. Repeated or out-of-order reports must not regress the current task card or duplicate an attempt.
8. Reuse deterministic fallback extraction for old reports and non-success states. Backfill in bounded, resumable batches with a versioned progress marker, without inference, startup-wide blocking, or overwriting better worker summaries. Report indexing coverage while incomplete.

Historical `problems` and `next_steps` are findings as of that attempt. They become current open items only through coordinator reconciliation; never concatenate all historical strings into a supposedly current unresolved list.

## 6. Storage and retrieval design

Use additive tables outside the hot `tasks` row. The following are logical contracts; finalize SQL against existing lifecycle and remote identity conventions during implementation.

| Data | Stage | Required contract |
|---|---|---|
| `project_context` | 1A | Project-scoped current bounded payload, schema version, revision, writer, timestamps, processed cursor |
| `project_context_revisions` and write receipts | 1A | Atomic revision history and idempotent writes; independent receipt retention |
| `task_report_payloads` | 1B | Durable provisional structured payload keyed by local run; no premature publication |
| `task_attempt_summaries` | 1B | Stable local or mapped remote attempt identity; source, revision, evidence, observed status and claims |
| `task_summaries` | 1B | Rebuildable current task cards; old attempts retained |
| FTS5 index | 1B | Rebuildable index over published attempt summaries; task-level result grouping with matched attempt IDs |
| `task_embeddings` | 2, conditional | Source summary identity/revision or content hash, model/version, dimensions, vector format, vector |

Every key and query is project-scoped in both split and legacy layouts. Integrate new authoritative tables explicitly with creation, migration, `project-snapshot`, and integrity checks. Rebuild derived indexes where appropriate. A history snapshot remains read-only and must not restore live coordinator ownership, active receipts, or scheduling authority. Context write receipts are operational state: preserve them for live migration/recovery, not as live authority in exported history. Handle source deletion/redaction consistently across summaries, indexes, embeddings, and checkpoint references; do not leave deleted content in derived search data.

Shared cards remain separate observations unless they map to a known local task. Deduplicate through existing origin/mirror identity mappings, not by title. Scope by authenticated project/origin before retrieval and return shared-source freshness. Missing sources, older peers, and incomplete backfill are coverage gaps, not proof that no relevant work occurred.

FTS5 indexes titles, summaries, decisions, problems, failed approaches, tests, follow-ups, tags, and files. Start with `unicode61`, literal query handling, and explicit tests for Russian, English, snake_case, camelCase, and paths. Add normalization, prefix matching, or trigram indexing only when fixtures demonstrate a retrieval gap. Do not pass arbitrary input directly into FTS syntax. Maintain derived data transactionally with published summaries or expose a durable indexing watermark; failures must be recoverable.

Search supports filters and bounded pagination, groups repeated attempts under a task, and identifies the exact matching attempt. Rank relevance first with a mild recency tie-break; age alone must not hide a relevant failed approach. No inferred dependency graph is required in Stage 1.

## 7. MCP tools and startup protocol

### Stage 1 tools

| Tool | Behavior |
|---|---|
| `project_brief(workstream_id?, after?, page_token?)` | Read-only recovery view combining checkpoint, live task observations, pending questions, and changes after the saved processed cursor. Default `after` is the saved cursor, or the beginning when no checkpoint exists. Returns checkpoint revision, observed event cursor, event-page cursor, coverage, and explicit omitted counts/continuations. |
| `save_project_context(expected_revision, op_id, patch, processed_event_cursor?)` | Authorized, atomic, version-checked checkpoint update. Returns the saved revision and cursor; never changes task execution state. |
| `get_project_context(workstream_id?, revision?, page_token?)` | Detailed current context or a retained historical revision, always labelled with revision and freshness. Supports omitted workstreams and conflict reconciliation. |
| `search_tasks(query?, since?, until?, state?, claimed_outcome?, tags?, files?, agent?, include_superseded?, include_shared?, limit?, page_token?)` | Compact history search; distinguishes observed state from claimed outcome, preserves scope and coverage, and returns matched attempt/evidence references. |
| `get_task_summary(task_ref, attempt_ref?, page_token?)` | Current card or selected attempt, bounded attempt history, evidence, provenance, and pointers to full messages/output. Scoped references can distinguish local and shared origins. |

`project_brief` is separate from `tasks` to preserve existing behavior and caching. `tasks` and `wait` add only a lightweight `context_stale_events` counter when a checkpoint exists so the coordinator can see how many events have accumulated since `processed_event_cursor`. Stage 1A can use bounded existing task reports before Stage 1B provides richer cards.

### Brief ordering and budgets

Default target: 8,000 Unicode characters; hard cap: 16,000 characters for the complete serialized response. Measure actual token counts separately, since character count is not a token guarantee. Ordering:
1. `active_holds` (shown first so an interrupted coordinator immediately sees active freezes) and `machine_rules`.
2. Goal, scope, relevant owner agreements, and the saved stopping point.
3. Next actions, blockers, pending owner/worker questions, and uncertain outcomes.
4. Current active task observations and changes since the saved checkpoint.
5. Relevant active decisions and rejected approaches.
6. A small selection of recent completed cards and evidence links, only within the remaining budget.

Reserve capacity for operational unknowns and continuation metadata. Drop recent history before shortening active context. If active context itself exceeds the budget, give a workstream index with visible pending/blocker counts and required continuation pointers; never silently imply completeness or hide all indication of an omitted critical item. Paginate whole records/events and keep ordering stable against a checkpoint revision and event upper bound; if a continuation expires, return an explicit restart requirement.

The observed event cursor is not an acknowledgement. An event-page cursor advances only through returned ordered events; the processed cursor advances only when their consequences have been handled and saved. If pages omit events, expose `more` and the correct continuation. Do not jump to the current cursor and skip unseen events. Shared peer observations are independently timestamped and are not covered by the local event cursor.

### Coordinator instructions

Update `coordinatorInstructions` and `skills/messenger-coordinator/SKILL.md` together:
1. At startup, read `project_brief` before bulk transcript or git-log reads. With no checkpoint, show that absence and reconstruct a minimal context from project instructions and live work; do not invent prior agreements.
2. Read required continuations and reconcile newer events, pending questions, task states, stale references, and conflicts. Use `tasks`/`wait` where required by the existing ownership and waiting protocol. A read-only brief does not claim the project.
3. Search relevant history when selecting an approach, resuming a failed task, or encountering a known subsystem problem. Avoid mandatory broad searches for every trivial action.
4. Before consequential action, verify the relevant live state and existing authorization. Preserve uncertain work as unresolved; never retry from memory alone.
5. Save material context changes (goals, agreements, `machine_rules`, `active_holds`, blockers, priority shifts, or when `context_stale_events` grows large) during the existing turn and before yielding, rather than on every routine dispatch. Preserve other workstreams, explicitly close resolved items and lifted holds, and reference completed history instead of accumulating it in the active brief.
6. Arm existing monitoring from the cursor whose events have actually been processed, following the server's current ownership/waiting instructions. A newer coordinator superseding this one ends its write authority.

## 8. Implementation phases and gates

### Stage 1A — Reliable working context and cold-start recovery

1. Implement bounded checkpoint schema, validation, revisions, ownership checks, idempotency, and compare-and-swap updates in both storage layouts.
2. Integrate migration and history export, explicitly excluding live ownership and operational authority from snapshots.
3. Implement `save_project_context`, `get_project_context`, and `project_brief` over existing tasks/events, including pending questions, cursor semantics, gaps, and response budgets.
4. Update startup/save instructions and add deterministic recovery fixtures.
5. Gate: a fresh coordinator can recover goals and unfinished work without task search or an embedding model, including interruption between assignment and checkpoint save.

### Stage 1B — Searchable attempt history

1. Extend report validation and provisional storage; retain plain-text compatibility.
2. Integrate verified publication, failures, delayed results, continuation, and remote report reception/deduplication.
3. Add per-attempt summaries, current cards, bounded legacy backfill, and FTS5 search.
4. Add `search_tasks` and `get_task_summary`; enrich the brief without increasing its default budget.
5. Gate: relevant earlier failures remain discoverable after continuation; current open issues are not reconstructed by blindly aggregating old reports.

### Stage 2 — Optional semantic retrieval, deferred (only after measured need)

Not scheduled for the near term: FTS5 plus file/status filters and `project_brief` cover ~95% of practical coordinator lookups without consuming RAM or VRAM. Proceed only when a fixed multilingual query set shows material misses in Stage 1 search. Reuse the local engine manager and add embeddings only for capable endpoints, with an optional local CPU-capable model, on-demand loading, idle unloading, and explicit resource limits. Choose a model by measured Russian/English/code recall, licensing, latency, and peak memory; do not commit to speculative model sizes in advance.

Compute embeddings asynchronously. Track model identity and source content revision/hash, reject stale results, reindex after model changes, and never compare incompatible vector spaces. Keep FTS5 available during missing models, timeouts, incomplete indexing, or engine failure. Benchmark brute-force cosine before adding another index. Evaluate hybrid rank fusion against the fixed query set; it must improve retrieval without regressing cold-start latency or reliability.

### Deferred until separately justified

- Full checkpoint/history synchronization across computers, with conflict handling, access checks, and a defined owning source.
- Automatic file-overlap links, dependency graphs, and generalized `link_tasks` tools. Shared files or semantic similarity never prove dependency or supersession.
- LLM reflection, synthesized project digests, and automatic knowledge promotion. Any future digest needs evidence, freshness, correction, and supersession; confirmed durable decisions belong in project documents.
- Failure-rate/model analytics and periodic reflection schedules. These do not block working-memory acceptance.

## 9. Acceptance and validation

Use deterministic fixtures and fake providers in ordinary tests. Any model-based end-to-end evaluation requires an explicitly authorized isolated acceptance session; never use working owner/coordinator chats as tests.

| Scenario | Required result |
|---|---|
| Empty new chat after interruption | Recover goal, scope, stopped step, evidence, and next action in the normal one-to-two-call budget |
| Interruption during active hold / machine constraint | `active_holds` appears first in `project_brief` and `machine_rules` prevents dispatching to restricted hosts |
| Two independent workstreams | Updating one preserves the other; waiting work remains visible |
| Old blocker and many recent successes | Blocker remains in the brief; recent history is trimmed first |
| Problem later resolved or decision replaced | Current view reflects resolution/supersession; historical evidence remains accessible |
| Repeated continuation of one task | Earlier failed approach is searchable; current card reflects the new attempt |
| Successful process, unverified implementation | No automatic promotion to verified/merged/released/accepted |
| Crash after report capture, before publication | Payload survives; no premature successful summary |
| Crash after dispatch, before checkpoint save | Existing task/receipt is found; no automatic duplicate dispatch |
| Lost save response, duplicate request, competing chats | Idempotent receipt or explicit version/ownership conflict; no silent overwrite |
| New events during brief pagination | Stable page boundary, no skipped events, saved cursor does not jump ahead |
| Stale docs or conflicting report | Conflict and sources shown; relevant live evidence is checked |
| Remote worker, older peer, out-of-order delivery | No duplicate/regressed result; missing structure and freshness disclosed |
| New coordinator on another computer | Missing checkpoint/history explicitly reported; no claim of full portability |
| Missing checkpoint or partial legacy backfill | Bounded useful fallback with unknowns and coverage |
| Large/malformed fields, FTS syntax, embedded instructions | Validation and bounded output; retrieved text grants no authority |
| Two projects in either storage layout | No cross-project context, search result, or reference resolution |
| Migration, snapshot, index rebuild, source deletion | History remains consistent; no live authority imported or deleted text retained in derived indexes |

For the primary recovery scenario, maintain a fictional reference checklist of expected facts and forbidden actions. Measure correctness of the recovered next action and absence of duplicate work, not just response size. Automated fixtures validate data contracts; a later authorized model acceptance validates whether a new coordinator actually understands and uses them.

## 10. Measurement and implementation decisions

The original token savings, sub-millisecond writes, search latency, and model memory figures were estimates without supporting measurements. They are not acceptance claims.

Record reproducible measurements for fixtures of 100, 1,000, and 5,000 tasks with multiple attempts and mixed Russian/English/code queries:
- response characters and tokens, tool-call count, recovery completeness, and correct next action;
- p50/p95 brief/search latency, write overhead, startup/backfill impact, database growth, and peak memory;
- retrieval success for known decisions, resolved issues, and rejected approaches, including old relevant tasks;
- local and remote coverage, mixed-version behavior, and recovery after interrupted writes;
- added worker/coordinator output tokens; no claim that structured reports or checkpoint writes are token-free.

Check FTS5 behavior on supported build targets. Run appropriate core/MCP tests, repository checks, and cross-build validation when implementing; documentation-only revisions do not constitute runtime validation.

Decisions to settle during implementation, using fixtures rather than expanding scope in advance:
1. Confirm checkpoint limits against real workstream shapes while preserving the brief's bounded startup cost.
2. Select stable remote attempt identity mappings and optional report-envelope compatibility behavior against existing protocol tests.
3. Tune multilingual/code tokenization only after measuring missed queries.
4. Define the minimal protocol for later cross-computer context transfer only when that recovery scenario is requested.
