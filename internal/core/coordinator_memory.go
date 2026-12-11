package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// Coordinator memory (Stage 1A) and machine holds (Group B).
//
// project_context stores a compact 1-screen project brief keyed by project,
// with strict caps so it never bloats.
// task_archive_meta + task_archive_fts store compact structured summaries of
// finished/archived tasks searchable via FTS5.
// machine_holds stores per-computer dispatch holds ("none", "after_current",
// "paused") and tags on the computer-level database.

const projectContextSchema = `
CREATE TABLE IF NOT EXISTS project_context (
    project TEXT PRIMARY KEY,
    payload TEXT NOT NULL DEFAULT '{}',
    version INTEGER NOT NULL DEFAULT 0,
    events_since_update INTEGER NOT NULL DEFAULT 0,
    updated_at TEXT NOT NULL DEFAULT ''
);
`

const taskArchiveSchema = `
CREATE TABLE IF NOT EXISTS task_archive_meta (
    task_id TEXT PRIMARY KEY,
    project TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    computer TEXT NOT NULL DEFAULT '',
    agent TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT '',
    summary TEXT NOT NULL DEFAULT '',
    failed_approaches TEXT NOT NULL DEFAULT '',
    problems TEXT NOT NULL DEFAULT '',
    files TEXT NOT NULL DEFAULT '',
    commit_ref TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS task_archive_meta_project ON task_archive_meta(project, updated_at DESC);
CREATE VIRTUAL TABLE IF NOT EXISTS task_archive_fts USING fts5(
    task_id UNINDEXED,
    project UNINDEXED,
    title,
    summary,
    failed_approaches,
    problems,
    files,
    commit_ref
);
`

const machineHoldsSchema = `
CREATE TABLE IF NOT EXISTS machine_holds (
    computer TEXT PRIMARY KEY,
    hold TEXT NOT NULL DEFAULT 'none',
    reason TEXT NOT NULL DEFAULT '',
    tags TEXT NOT NULL DEFAULT '[]',
    updated_at TEXT NOT NULL DEFAULT ''
);
`

const (
	MaxProjectContextText     = 500
	MaxProjectContextListItem = 200
	MaxOwnerAgreements        = 20
	MaxMachineRules           = 30
	MaxMachineRuleKey         = 80
	MaxActiveHolds            = 10
	MaxBlockers               = 10
	MaxNextSteps              = 10

	MaxMachineReason = 300
	MaxMachineTags   = 15
	MaxMachineTagLen = 50

	MachineHoldNone         = "none"
	MachineHoldAfterCurrent = "after_current"
	MachineHoldPaused       = "paused"

	DefaultArchiveSearchLimit = 10
	MaxArchiveSearchLimit     = 50
)

// ProjectContext is a bounded, 1-screen memory record for a project.
type ProjectContext struct {
	Project           string            `json:"project"`
	Goal              string            `json:"goal,omitempty"`
	CurrentFocus      string            `json:"current_focus,omitempty"`
	OwnerAgreements   []string          `json:"owner_agreements,omitempty"`
	MachineRules      map[string]string `json:"machine_rules,omitempty"`
	ActiveHolds       []string          `json:"active_holds,omitempty"`
	Blockers          []string          `json:"blockers,omitempty"`
	NextSteps         []string          `json:"next_steps,omitempty"`
	UpdatedAt         string            `json:"updated_at,omitempty"`
	Version           int64             `json:"version"`
	EventsSinceUpdate int64             `json:"context_stale_events,omitempty"`
}

// ProjectContextPatch updates selected fields of ProjectContext.
// Nil fields are preserved; non-nil empty strings or empty slices clear them.
// For MachineRules: nil preserves existing rules; an empty non-nil map clears
// all rules; a non-empty map merges keys (empty value deletes that key).
type ProjectContextPatch struct {
	Goal            *string           `json:"goal,omitempty"`
	CurrentFocus    *string           `json:"current_focus,omitempty"`
	OwnerAgreements *[]string         `json:"owner_agreements,omitempty"`
	MachineRules    map[string]string `json:"machine_rules,omitempty"`
	ActiveHolds     *[]string         `json:"active_holds,omitempty"`
	Blockers        *[]string         `json:"blockers,omitempty"`
	NextSteps       *[]string         `json:"next_steps,omitempty"`
}

type projectContextPayload struct {
	Goal            string            `json:"goal,omitempty"`
	CurrentFocus    string            `json:"current_focus,omitempty"`
	OwnerAgreements []string          `json:"owner_agreements,omitempty"`
	MachineRules    map[string]string `json:"machine_rules,omitempty"`
	ActiveHolds     []string          `json:"active_holds,omitempty"`
	Blockers        []string          `json:"blockers,omitempty"`
	NextSteps       []string          `json:"next_steps,omitempty"`
}

// TaskArchiveEntry is a compact indexed summary of a finished/archived task.
type TaskArchiveEntry struct {
	TaskID           string `json:"task_id"`
	Project          string `json:"project"`
	Title            string `json:"title"`
	Computer         string `json:"computer,omitempty"`
	Agent            string `json:"agent,omitempty"`
	Status           string `json:"status"`
	Summary          string `json:"summary,omitempty"`
	FailedApproaches string `json:"failed_approaches,omitempty"`
	Problems         string `json:"problems,omitempty"`
	Files            string `json:"files,omitempty"`
	CommitRef        string `json:"commit_ref,omitempty"`
	UpdatedAt        string `json:"updated_at,omitempty"`
}

// MachineState holds a computer's dispatch hold policy and descriptive tags.
type MachineState struct {
	Computer  string   `json:"computer"`
	Hold      string   `json:"hold"`
	Reason    string   `json:"reason,omitempty"`
	Tags      []string `json:"tags,omitempty"`
	UpdatedAt string   `json:"updated_at,omitempty"`
}

func (s *Store) machineDB() *sql.DB {
	if s.machine != nil {
		return s.machine
	}
	return s.db
}

func ensureTaskBudgetColumns(db *sql.DB) error {
	for _, col := range [][2]string{
		{"soft_budget_min", "INTEGER NOT NULL DEFAULT 0"},
		{"soft_budget_tokens", "INTEGER NOT NULL DEFAULT 0"},
		{"hard_budget_min", "INTEGER NOT NULL DEFAULT 0"},
		{"hard_budget_tokens", "INTEGER NOT NULL DEFAULT 0"},
	} {
		if err := ensureColumn(db, "tasks", col[0], col[1]); err != nil {
			return err
		}
	}
	return nil
}

func capStringList(items []string, maxItems, maxRunes int) []string {
	if len(items) == 0 {
		return nil
	}
	out := make([]string, 0, min(len(items), maxItems))
	seen := make(map[string]bool, min(len(items), maxItems))
	for _, raw := range items {
		v := clip(strings.TrimSpace(raw), maxRunes)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
		if len(out) >= maxItems {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func capStringMap(m map[string]string, maxEntries, maxKeyRunes, maxValRunes int) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, min(len(m), maxEntries))
	for k, v := range m {
		ck := clip(strings.TrimSpace(k), maxKeyRunes)
		cv := clip(strings.TrimSpace(v), maxValRunes)
		if ck == "" || cv == "" {
			continue
		}
		out[ck] = cv
		if len(out) >= maxEntries {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func sqliteTableExists(q interface{ QueryRow(string, ...any) *sql.Row }, name string) bool {
	var exists bool
	return q.QueryRow(`SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name=?)`, name).Scan(&exists) == nil && exists
}

func readProjectContextTx(q interface{ QueryRow(string, ...any) *sql.Row }, project string) (ProjectContext, error) {
	ctx := ProjectContext{Project: project}
	if !sqliteTableExists(q, "project_context") {
		return ctx, nil
	}
	var raw, updatedAt string
	var version, stale int64
	err := q.QueryRow(`SELECT payload, version, events_since_update, updated_at FROM project_context WHERE project=?`, project).
		Scan(&raw, &version, &stale, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ctx, nil
	}
	if err != nil {
		return ProjectContext{}, err
	}
	var p projectContextPayload
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &p)
	}
	ctx.Goal = p.Goal
	ctx.CurrentFocus = p.CurrentFocus
	ctx.OwnerAgreements = p.OwnerAgreements
	ctx.MachineRules = p.MachineRules
	ctx.ActiveHolds = p.ActiveHolds
	ctx.Blockers = p.Blockers
	ctx.NextSteps = p.NextSteps
	ctx.Version = version
	ctx.EventsSinceUpdate = stale
	ctx.UpdatedAt = updatedAt
	return ctx, nil
}

// GetProjectContext returns the stored project brief (or an empty brief if not saved yet).
func (s *Store) GetProjectContext(project string) (ProjectContext, error) {
	project = strings.TrimSpace(project)
	if project == "" {
		return ProjectContext{}, fmt.Errorf("%w: project is required", ErrRejected)
	}
	if s.split != nil {
		scoped, err := s.projectStore(project)
		if err != nil {
			return ProjectContext{}, err
		}
		return scoped.GetProjectContext(project)
	}
	return readProjectContextTx(s.db, project)
}

// SaveProjectContext applies a flat merge/replace patch, enforces size/item caps,
// increments version, and resets events_since_update to 0.
func (s *Store) SaveProjectContext(project string, patch ProjectContextPatch) (ProjectContext, error) {
	project = strings.TrimSpace(project)
	if project == "" {
		return ProjectContext{}, fmt.Errorf("%w: project is required", ErrRejected)
	}
	if s.split != nil {
		scoped, err := s.projectStore(project)
		if err != nil {
			return ProjectContext{}, err
		}
		return scoped.SaveProjectContext(project, patch)
	}
	var out ProjectContext
	err := s.tx(func(tx *sql.Tx) error {
		cur, err := readProjectContextTx(tx, project)
		if err != nil {
			return err
		}
		p := projectContextPayload{
			Goal:            cur.Goal,
			CurrentFocus:    cur.CurrentFocus,
			OwnerAgreements: cur.OwnerAgreements,
			MachineRules:    cur.MachineRules,
			ActiveHolds:     cur.ActiveHolds,
			Blockers:        cur.Blockers,
			NextSteps:       cur.NextSteps,
		}
		if patch.Goal != nil {
			p.Goal = clip(strings.TrimSpace(*patch.Goal), MaxProjectContextText)
		}
		if patch.CurrentFocus != nil {
			p.CurrentFocus = clip(strings.TrimSpace(*patch.CurrentFocus), MaxProjectContextText)
		}
		if patch.OwnerAgreements != nil {
			p.OwnerAgreements = capStringList(*patch.OwnerAgreements, MaxOwnerAgreements, MaxProjectContextListItem)
		}
		if patch.ActiveHolds != nil {
			p.ActiveHolds = capStringList(*patch.ActiveHolds, MaxActiveHolds, MaxProjectContextListItem)
		}
		if patch.Blockers != nil {
			p.Blockers = capStringList(*patch.Blockers, MaxBlockers, MaxProjectContextListItem)
		}
		if patch.NextSteps != nil {
			p.NextSteps = capStringList(*patch.NextSteps, MaxNextSteps, MaxProjectContextListItem)
		}
		if patch.MachineRules != nil {
			if len(patch.MachineRules) == 0 {
				p.MachineRules = nil
			} else {
				merged := make(map[string]string, len(p.MachineRules)+len(patch.MachineRules))
				for k, v := range p.MachineRules {
					merged[k] = v
				}
				for k, v := range patch.MachineRules {
					ck := clip(strings.TrimSpace(k), MaxMachineRuleKey)
					if ck == "" {
						continue
					}
					cv := clip(strings.TrimSpace(v), MaxProjectContextListItem)
					if cv == "" {
						delete(merged, ck)
					} else {
						merged[ck] = cv
					}
				}
				p.MachineRules = capStringMap(merged, MaxMachineRules, MaxMachineRuleKey, MaxProjectContextListItem)
			}
		}
		encoded, err := json.Marshal(p)
		if err != nil {
			return err
		}
		ts := now()
		nextVersion := cur.Version + 1
		if _, err := tx.Exec(`INSERT INTO project_context(project, payload, version, events_since_update, updated_at)
 VALUES (?, ?, ?, 0, ?)
 ON CONFLICT(project) DO UPDATE SET payload=excluded.payload, version=excluded.version, events_since_update=0, updated_at=excluded.updated_at`,
			project, string(encoded), nextVersion, ts); err != nil {
			return err
		}
		out = ProjectContext{
			Project:           project,
			Goal:              p.Goal,
			CurrentFocus:      p.CurrentFocus,
			OwnerAgreements:   p.OwnerAgreements,
			MachineRules:      p.MachineRules,
			ActiveHolds:       p.ActiveHolds,
			Blockers:          p.Blockers,
			NextSteps:         p.NextSteps,
			UpdatedAt:         ts,
			Version:           nextVersion,
			EventsSinceUpdate: 0,
		}
		return nil
	})
	return out, err
}

func incrementProjectContextStaleTx(tx *sql.Tx, project string) error {
	if project == "" || !sqliteTableExists(tx, "project_context") {
		return nil
	}
	_, err := tx.Exec(`INSERT INTO project_context(project, payload, version, events_since_update, updated_at)
 VALUES (?, '{}', 0, 1, '')
 ON CONFLICT(project) DO UPDATE SET events_since_update = events_since_update + 1`, project)
	return err
}

// extractArchiveFields parses concise structured fields from a worker report or
// failure text while staying 100% compatible with plain freeform reports.
func extractArchiveFields(text string, changes []ReportFileChange) (summary, commitRef, files string) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var bodyLines []string
	var fileParts []string
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		// Strip Kotel's appended telemetry/attachment footers from summary.
		if strings.HasPrefix(line, "[Messenger]") || strings.HasPrefix(line, "«[") || strings.HasPrefix(line, "[") && strings.Contains(line, "picture(s) attached") {
			continue
		}
		lower := strings.ToLower(line)
		switch {
		case strings.HasPrefix(line, "Изменения:") || strings.HasPrefix(lower, "changes:"):
			if idx := strings.Index(line, ":"); idx >= 0 {
				v := strings.TrimSpace(line[idx+1:])
				if v != "" && commitRef == "" {
					commitRef = clip(v, 200)
				}
			}
			continue
		case strings.HasPrefix(line, "Файлы:") || strings.HasPrefix(lower, "files:"):
			if idx := strings.Index(line, ":"); idx >= 0 {
				v := strings.TrimSpace(line[idx+1:])
				if v != "" {
					fileParts = append(fileParts, v)
				}
			}
			continue
		}
		bodyLines = append(bodyLines, line)
	}
	for _, ch := range changes {
		if p := strings.TrimSpace(ch.Path); p != "" {
			fileParts = append(fileParts, p)
		}
	}
	summary = clip(strings.Join(bodyLines, " "), 800)
	if len(fileParts) > 0 {
		files = clip(strings.Join(fileParts, ", "), 600)
	}
	return summary, commitRef, files
}

func upsertTaskArchiveTx(tx *sql.Tx, e TaskArchiveEntry) error {
	if e.TaskID == "" || e.Project == "" || !sqliteTableExists(tx, "task_archive_meta") || !sqliteTableExists(tx, "task_archive_fts") {
		return nil
	}
	if e.UpdatedAt == "" {
		e.UpdatedAt = now()
	}
	if _, err := tx.Exec(`INSERT INTO task_archive_meta(task_id, project, title, computer, agent, status, summary, failed_approaches, problems, files, commit_ref, updated_at)
 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
 ON CONFLICT(task_id) DO UPDATE SET
  title=CASE WHEN excluded.title<>'' THEN excluded.title ELSE task_archive_meta.title END,
  computer=CASE WHEN excluded.computer<>'' THEN excluded.computer ELSE task_archive_meta.computer END,
  agent=CASE WHEN excluded.agent<>'' THEN excluded.agent ELSE task_archive_meta.agent END,
  status=CASE WHEN excluded.status<>'' THEN excluded.status ELSE task_archive_meta.status END,
  summary=CASE WHEN excluded.summary<>'' THEN excluded.summary ELSE task_archive_meta.summary END,
  failed_approaches=CASE WHEN excluded.failed_approaches<>'' THEN excluded.failed_approaches ELSE task_archive_meta.failed_approaches END,
  problems=CASE WHEN excluded.problems<>'' THEN excluded.problems ELSE task_archive_meta.problems END,
  files=CASE WHEN excluded.files<>'' THEN excluded.files ELSE task_archive_meta.files END,
  commit_ref=CASE WHEN excluded.commit_ref<>'' THEN excluded.commit_ref ELSE task_archive_meta.commit_ref END,
  updated_at=excluded.updated_at`,
		e.TaskID, e.Project, e.Title, e.Computer, e.Agent, e.Status, e.Summary, e.FailedApproaches, e.Problems, e.Files, e.CommitRef, e.UpdatedAt); err != nil {
		return err
	}
	// Read back the merged row so FTS5 stays in exact sync with task_archive_meta.
	var m TaskArchiveEntry
	if err := tx.QueryRow(`SELECT task_id, project, title, summary, failed_approaches, problems, files, commit_ref FROM task_archive_meta WHERE task_id=?`, e.TaskID).
		Scan(&m.TaskID, &m.Project, &m.Title, &m.Summary, &m.FailedApproaches, &m.Problems, &m.Files, &m.CommitRef); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM task_archive_fts WHERE task_id=?`, e.TaskID); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT INTO task_archive_fts(task_id, project, title, summary, failed_approaches, problems, files, commit_ref) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		m.TaskID, m.Project, m.Title, m.Summary, m.FailedApproaches, m.Problems, m.Files, m.CommitRef)
	return err
}

func indexTaskEventForArchiveTx(tx *sql.Tx, project, taskID, kind, text string, changes []ReportFileChange) error {
	if taskID == "" || project == "" {
		return nil
	}
	var title, computer, agent, state string
	err := tx.QueryRow(`SELECT title, computer, provider, state FROM tasks WHERE id=?`, taskID).Scan(&title, &computer, &agent, &state)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	status := state
	if kind == "failed" {
		status = "failed"
	} else if kind == "report" || kind == "completed" {
		if status == "" || status == "running" {
			status = "done"
		}
	}
	summary, commitRef, files := extractArchiveFields(text, changes)
	var problems string
	if kind == "failed" {
		problems = summary
	}
	return upsertTaskArchiveTx(tx, TaskArchiveEntry{
		TaskID:    taskID,
		Project:   project,
		Title:     title,
		Computer:  computer,
		Agent:     agent,
		Status:    status,
		Summary:   summary,
		Problems:  problems,
		Files:     files,
		CommitRef: commitRef,
		UpdatedAt: now(),
	})
}

func indexArchivedTaskTx(tx *sql.Tx, project, taskID string) error {
	var title, computer, agent, state, detail string
	err := tx.QueryRow(`SELECT title, computer, provider, state, COALESCE(detail,'') FROM tasks WHERE id=?`, taskID).
		Scan(&title, &computer, &agent, &state, &detail)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var lastText, lastKind string
	_ = tx.QueryRow(`SELECT kind, text FROM task_events WHERE project=? AND task_id=? AND kind IN ('report','failed','completed') ORDER BY seq DESC LIMIT 1`,
		project, taskID).Scan(&lastKind, &lastText)
	if lastText == "" {
		lastText = detail
	}
	summary, commitRef, files := extractArchiveFields(lastText, nil)
	var problems string
	if state == "failed" || lastKind == "failed" {
		problems = summary
	}
	return upsertTaskArchiveTx(tx, TaskArchiveEntry{
		TaskID:    taskID,
		Project:   project,
		Title:     title,
		Computer:  computer,
		Agent:     agent,
		Status:    state,
		Summary:   summary,
		Problems:  problems,
		Files:     files,
		CommitRef: commitRef,
		UpdatedAt: now(),
	})
}

// buildSafeFTS5Query converts arbitrary user/agent search text into a safe
// SQLite FTS5 MATCH expression so punctuation, hyphens, quotes, or boolean
// keywords never trigger FTS5 syntax errors.
func buildSafeFTS5Query(raw string) string {
	var tokens []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() == 0 {
			return
		}
		tok := cur.String()
		cur.Reset()
		// Quote every token so FTS5 operators (AND/OR/NOT/NEAR) and symbols are treated literally.
		escaped := strings.ReplaceAll(tok, `"`, `""`)
		tokens = append(tokens, `"`+escaped+`"`)
	}
	for _, r := range raw {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return strings.Join(tokens, " ")
}

// SearchTaskArchive searches indexed finished/archived tasks in a project using
// FTS5 MATCH (with safe query escaping) and optional status/file filters,
// falling back to LIKE when the query is empty or has no indexable tokens.
func (s *Store) SearchTaskArchive(project, query, statusFilter, fileFilter string, limit int) ([]TaskArchiveEntry, error) {
	project = strings.TrimSpace(project)
	if project == "" {
		return nil, fmt.Errorf("%w: project is required", ErrRejected)
	}
	if s.split != nil {
		scoped, err := s.projectStore(project)
		if err != nil {
			return nil, err
		}
		return scoped.SearchTaskArchive(project, query, statusFilter, fileFilter, limit)
	}
	if limit <= 0 {
		limit = DefaultArchiveSearchLimit
	}
	if limit > MaxArchiveSearchLimit {
		limit = MaxArchiveSearchLimit
	}
	query = strings.TrimSpace(query)
	statusFilter = strings.TrimSpace(statusFilter)
	fileFilter = strings.TrimSpace(fileFilter)
	ftsQuery := buildSafeFTS5Query(query)

	var rows *sql.Rows
	var err error
	if ftsQuery != "" {
		var args []any
		var where []string
		where = append(where, "f.project = ?", "task_archive_fts MATCH ?")
		args = append(args, project, ftsQuery)
		if statusFilter != "" {
			where = append(where, "m.status = ?")
			args = append(args, statusFilter)
		}
		if fileFilter != "" {
			where = append(where, "lower(m.files) LIKE ?")
			args = append(args, "%"+strings.ToLower(fileFilter)+"%")
		}
		args = append(args, limit)
		q := `SELECT m.task_id, m.project, m.title, m.computer, m.agent, m.status, m.summary, m.failed_approaches, m.problems, m.files, m.commit_ref, m.updated_at
 FROM task_archive_fts f
 JOIN task_archive_meta m ON m.task_id = f.task_id
 WHERE ` + strings.Join(where, " AND ") + `
 ORDER BY bm25(task_archive_fts), m.updated_at DESC
 LIMIT ?`
		rows, err = s.db.Query(q, args...)
	} else {
		var args []any
		var where []string
		where = append(where, "project = ?")
		args = append(args, project)
		if query != "" {
			pat := "%" + strings.ToLower(query) + "%"
			where = append(where, "(lower(title) LIKE ? OR lower(summary) LIKE ? OR lower(problems) LIKE ? OR lower(files) LIKE ? OR lower(commit_ref) LIKE ?)")
			args = append(args, pat, pat, pat, pat, pat)
		}
		if statusFilter != "" {
			where = append(where, "status = ?")
			args = append(args, statusFilter)
		}
		if fileFilter != "" {
			where = append(where, "lower(files) LIKE ?")
			args = append(args, "%"+strings.ToLower(fileFilter)+"%")
		}
		args = append(args, limit)
		q := `SELECT task_id, project, title, computer, agent, status, summary, failed_approaches, problems, files, commit_ref, updated_at
 FROM task_archive_meta
 WHERE ` + strings.Join(where, " AND ") + `
 ORDER BY updated_at DESC
 LIMIT ?`
		rows, err = s.db.Query(q, args...)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TaskArchiveEntry{}
	for rows.Next() {
		var e TaskArchiveEntry
		if err := rows.Scan(&e.TaskID, &e.Project, &e.Title, &e.Computer, &e.Agent, &e.Status, &e.Summary, &e.FailedApproaches, &e.Problems, &e.Files, &e.CommitRef, &e.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ValidMachineHold reports whether hold is one of none, after_current, paused.
func ValidMachineHold(hold string) bool {
	return hold == MachineHoldNone || hold == MachineHoldAfterCurrent || hold == MachineHoldPaused
}

// GetMachineState returns the hold/tags state for a computer (defaults to hold="none").
func (s *Store) GetMachineState(computer string) (MachineState, error) {
	computer = strings.TrimSpace(computer)
	if computer == "" {
		id, err := s.ComputerID()
		if err != nil {
			return MachineState{}, err
		}
		computer = id
	}
	ms := MachineState{Computer: computer, Hold: MachineHoldNone}
	var tagsJSON string
	err := s.machineDB().QueryRow(`SELECT hold, reason, tags, updated_at FROM machine_holds WHERE computer=?`, computer).
		Scan(&ms.Hold, &ms.Reason, &tagsJSON, &ms.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ms, nil
	}
	if err != nil {
		return MachineState{}, err
	}
	if strings.TrimSpace(tagsJSON) != "" {
		_ = json.Unmarshal([]byte(tagsJSON), &ms.Tags)
	}
	if !ValidMachineHold(ms.Hold) {
		ms.Hold = MachineHoldNone
	}
	return ms, nil
}

// ListMachineStates returns all configured machine hold/tag states.
func (s *Store) ListMachineStates() ([]MachineState, error) {
	rows, err := s.machineDB().Query(`SELECT computer, hold, reason, tags, updated_at FROM machine_holds ORDER BY computer`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MachineState{}
	for rows.Next() {
		var ms MachineState
		var tagsJSON string
		if err := rows.Scan(&ms.Computer, &ms.Hold, &ms.Reason, &tagsJSON, &ms.UpdatedAt); err != nil {
			return nil, err
		}
		if strings.TrimSpace(tagsJSON) != "" {
			_ = json.Unmarshal([]byte(tagsJSON), &ms.Tags)
		}
		if !ValidMachineHold(ms.Hold) {
			ms.Hold = MachineHoldNone
		}
		out = append(out, ms)
	}
	return out, rows.Err()
}

// SetMachineState updates a computer's dispatch hold, reason, and tags.
// When tags is nil, existing tags are preserved; an empty non-nil slice clears tags.
func (s *Store) SetMachineState(computer, hold, reason string, tags []string) (MachineState, error) {
	computer = strings.TrimSpace(computer)
	if computer == "" {
		id, err := s.ComputerID()
		if err != nil {
			return MachineState{}, err
		}
		computer = id
	}
	hold = strings.TrimSpace(hold)
	if hold == "" {
		hold = MachineHoldNone
	}
	if !ValidMachineHold(hold) {
		return MachineState{}, fmt.Errorf("%w: hold must be one of none, after_current, paused", ErrRejected)
	}
	reason = clip(strings.TrimSpace(reason), MaxMachineReason)
	db := s.machineDB()
	cur, err := s.GetMachineState(computer)
	if err != nil {
		return MachineState{}, err
	}
	finalTags := cur.Tags
	if tags != nil {
		finalTags = capStringList(tags, MaxMachineTags, MaxMachineTagLen)
	}
	encodedTags := "[]"
	if len(finalTags) > 0 {
		b, err := json.Marshal(finalTags)
		if err != nil {
			return MachineState{}, err
		}
		encodedTags = string(b)
	}
	ts := now()
	if _, err := db.Exec(`INSERT INTO machine_holds(computer, hold, reason, tags, updated_at)
 VALUES (?, ?, ?, ?, ?)
 ON CONFLICT(computer) DO UPDATE SET hold=excluded.hold, reason=excluded.reason, tags=excluded.tags, updated_at=excluded.updated_at`,
		computer, hold, reason, encodedTags, ts); err != nil {
		return MachineState{}, err
	}
	return MachineState{
		Computer:  computer,
		Hold:      hold,
		Reason:    reason,
		Tags:      finalTags,
		UpdatedAt: ts,
	}, nil
}

// ActiveTaskOnComputer returns the most recent open (running/waiting) task ID
// in project on computer, or "" if none is active.
func (s *Store) ActiveTaskOnComputer(project, computer string) (string, error) {
	project = strings.TrimSpace(project)
	computer = strings.TrimSpace(computer)
	if project == "" {
		return "", nil
	}
	if computer == "" {
		id, err := s.ComputerID()
		if err != nil {
			return "", err
		}
		computer = id
	}
	if s.split != nil {
		scoped, err := s.projectStore(project)
		if err != nil {
			return "", err
		}
		return scoped.ActiveTaskOnComputer(project, computer)
	}
	var id string
	err := s.db.QueryRow(`SELECT id FROM tasks
 WHERE project=? AND computer=? AND origin_peer IS NULL AND state='running'
 ORDER BY created_at DESC, rowid DESC LIMIT 1`, project, computer).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// SetTaskBudgets persists optional soft/hard time and token budgets on a task.
func (s *Store) SetTaskBudgets(taskID string, softMin int, softTokens int64, hardMin int, hardTokens int64) error {
	if taskID == "" || (softMin <= 0 && softTokens <= 0 && hardMin <= 0 && hardTokens <= 0) {
		return nil
	}
	if s.split != nil {
		scoped, err := s.storeForTask(taskID)
		if err != nil {
			return err
		}
		return scoped.SetTaskBudgets(taskID, softMin, softTokens, hardMin, hardTokens)
	}
	_, err := s.db.Exec(`UPDATE tasks SET soft_budget_min=?, soft_budget_tokens=?, hard_budget_min=?, hard_budget_tokens=? WHERE id=?`,
		max(0, softMin), max(int64(0), softTokens), max(0, hardMin), max(int64(0), hardTokens), taskID)
	return err
}

// RunningTaskBudgetRow holds read-only live metrics and budgets for a running task.
type RunningTaskBudgetRow struct {
	TaskID           string
	Title            string
	Computer         string
	CreatedAt        string
	StartedAt        string
	LiveTokens       int64
	SoftBudgetMin    int
	SoftBudgetTokens int64
	HardBudgetMin    int
	HardBudgetTokens int64
}

// RunningTasksForBudgetCheck reads running tasks and their live metrics/budgets
// with a single read-only SELECT (never BEGIN IMMEDIATE) so wait() never blocks
// behind a concurrent writer.
func (s *Store) RunningTasksForBudgetCheck(project string) ([]RunningTaskBudgetRow, error) {
	if s.split != nil {
		scoped, err := s.projectStore(project)
		if err != nil {
			return nil, err
		}
		return scoped.RunningTasksForBudgetCheck(project)
	}
	rows, err := s.db.Query(`SELECT t.id, t.title, t.computer, t.created_at,
 COALESCE((SELECT MIN(NULLIF(r.launched_at, '')) FROM task_runs r WHERE r.task_id=t.id), ''),
 MAX(
  t.usage_input+t.usage_output+t.usage_cached+t.usage_cache_write,
  COALESCE(t.remote_live_tokens, 0),
  COALESCE((SELECT r.live_tokens FROM task_runs r WHERE r.task_id=t.id AND r.state='running' ORDER BY r.ordinal DESC LIMIT 1), 0)
 ),
 COALESCE(t.soft_budget_min, 0),
 COALESCE(t.soft_budget_tokens, 0),
 COALESCE(t.hard_budget_min, 0),
 COALESCE(t.hard_budget_tokens, 0)
 FROM tasks t
 WHERE t.project=? AND t.origin_peer IS NULL AND t.state='running'`, project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RunningTaskBudgetRow
	for rows.Next() {
		var r RunningTaskBudgetRow
		if err := rows.Scan(&r.TaskID, &r.Title, &r.Computer, &r.CreatedAt, &r.StartedAt, &r.LiveTokens, &r.SoftBudgetMin, &r.SoftBudgetTokens, &r.HardBudgetMin, &r.HardBudgetTokens); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
