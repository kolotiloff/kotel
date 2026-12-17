package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/modelcatalog"
)

// SetComputerAgent registers an agent program on this computer. profile is
// "worker" (normal tools, D-023) or "messenger-only" (automated tests).
func (s *Store) SetComputerAgent(provider, cli, environment, profile string) error {
	return s.setComputerAgent(provider, cli, environment, profile, nil)
}

// RegisterComputerAgent uses the installation default only for a new
// registration. Discovery of a new executable preserves a saved agent's settings.
func (s *Store) RegisterComputerAgent(provider, cli string, defaultEnvironment func() (string, error)) error {
	return s.setComputerAgent(provider, cli, "", "worker", defaultEnvironment)
}

func (s *Store) setComputerAgent(provider, cli, environment, profile string, defaultEnvironment func() (string, error)) error {
	if !TaskProviders[provider] {
		return fmt.Errorf("%w: unsupported agent", ErrRejected)
	}
	if provider == "antigravity" {
		if environment != "" || profile != "worker" {
			return fmt.Errorf("%w: Antigravity requires its standard CLI profile", ErrRejected)
		}
	}
	if profile != "worker" && profile != "messenger-only" {
		return fmt.Errorf("%w: unknown profile", ErrRejected)
	}
	if _, err := canonicalCLI(cli); err != nil {
		return fmt.Errorf("%w: the agent program must be an absolute path to an executable", ErrRejected)
	}
	// Keep the installer command link when available: an agent's own update
	// moves its link to a new release, and the next task must follow it.
	// The resolved file stayed on the old release (T-207).
	cli = grokBuildCLI(provider, filepath.Clean(cli))
	if environment != "" {
		var err error
		if environment, err = CanonicalEnvironment(environment); err != nil {
			return err
		}
	}
	return s.tx(func(tx *sql.Tx) error {
		computer, err := localComputer(tx)
		if err != nil {
			return err
		}
		if defaultEnvironment != nil {
			res, err := tx.Exec(`UPDATE computer_agents SET cli_path=?, updated_at=? WHERE computer=? AND provider=?`, cli, now(), computer, provider)
			if err != nil {
				return err
			}
			n, err := res.RowsAffected()
			if err != nil || n != 0 {
				return err
			}
			environment, err = defaultEnvironment()
			if err != nil {
				return err
			}
		}
		// A newly connected worker agent may run any command (owner, D-067);
		// saving it again keeps the owner's later choice.
		full := 0
		if profile == "worker" && provider != "antigravity" {
			full = 1
		}
		// Starting model lists, so the coordinator sees them from the start
		// (T-061, T-098). A list the owner saved is never replaced here.
		models, err := coordinatorModelList(tx, computer, provider)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO computer_agents(computer,provider,cli_path,environment,profile,updated_at,full_access,models) VALUES (?,?,?,?,?,?,?,?) ON CONFLICT(computer,provider) DO UPDATE SET cli_path=excluded.cli_path,environment=excluded.environment,profile=excluded.profile,updated_at=excluded.updated_at`,
			computer, provider, cli, environment, profile, now(), full, models)
		return err
	})
}

// ComputerAgents lists the agents registered on this computer.
func (s *Store) ComputerAgents() ([]ComputerAgent, error) {
	var out []ComputerAgent
	err := s.tx(func(tx *sql.Tx) error {
		computer, err := localComputer(tx)
		if err != nil {
			return err
		}
		rows, err := tx.Query(`SELECT computer,provider,cli_path,environment,profile,models,paused FROM computer_agents WHERE computer=? ORDER BY provider`, computer)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var a ComputerAgent
			var models string
			if err := rows.Scan(&a.Computer, &a.Provider, &a.CLI, &a.Environment, &a.Profile, &models, &a.Paused); err != nil {
				return err
			}
			a.CLI = grokBuildCLI(a.Provider, a.CLI)
			a.Models = splitModels(models)
			out = append(out, a)
		}
		return rows.Err()
	})
	return out, err
}

// refreshDefaultModels upgrades only unchanged old starter lists, once.
// Customized and intentionally empty lists, and recorded tasks, remain untouched.
func refreshDefaultModels(db *sql.Tx) error {
	if err := migrateModelDefaults(db, "default_models_t171", map[string]string{
		"claude": "opus\nsonnet\nhaiku",
		"codex":  "gpt-6-luna\ngpt-6.1-terra\ngpt-6.1-sol\ngpt-6-astra",
		"cursor": "composer-2.5-fast\ngrok-4.7-high-fast\nclaude-opus-5-thinking-high",
	}); err != nil {
		return err
	}
	if err := migrateModelDefaults(db, "default_models_t195", map[string]string{"codex": previousCodexDefaults}); err != nil {
		return err
	}
	return migrateModelDefaults(db, "default_models_astra_63", map[string]string{"codex": previousCodex62Defaults})
}

func migrateModelDefaults(tx *sql.Tx, key string, old map[string]string) error {
	var done string
	err := tx.QueryRow(`SELECT value FROM meta WHERE key=?`, key).Scan(&done)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	for provider, previous := range old {
		if _, err := tx.Exec(`UPDATE computer_agents SET models=? WHERE provider=? AND models=?`, strings.Join(modelcatalog.Defaults(provider), "\n"), provider, previous); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`INSERT INTO meta(key,value) VALUES (?,'1')`, key); err != nil {
		return err
	}
	return nil
}

// fillDefaultModels gives agents that were set up before T-098 with an
// empty model list the starting list once (T-109, owner's request). A list
// the owner empties later stays empty: the meta key marks it done.
func fillDefaultModels(tx *sql.Tx) error {
	var done string
	err := tx.QueryRow(`SELECT value FROM meta WHERE key='default_models_filled'`).Scan(&done)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	for provider, models := range map[string][]string{"claude": DefaultClaudeModels, "codex": DefaultCodexModels, "cursor": DefaultCursorModels} {
		if _, err := tx.Exec(`UPDATE computer_agents SET models=? WHERE provider=? AND models=''`, strings.Join(models, "\n"), provider); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`INSERT INTO meta(key,value) VALUES ('default_models_filled','1')`); err != nil {
		return err
	}
	return nil
}

// errAgentPaused refuses work for an agent the owner turned off on its card.
func errAgentPaused(provider string) error {
	return fmt.Errorf("%w: agent %s is turned off on this computer by its owner", ErrRejected, adapters.ProviderTitle(provider))
}

// SetAgentPaused turns an agent of this computer off or on from its card
// (T-061). A turned-off agent keeps its settings, takes no new tasks or
// follow-ups and is hidden from the coordinator and the other computers;
// tasks already running go on.
func (s *Store) SetAgentPaused(provider string, paused bool) error {
	v := 0
	if paused {
		v = 1
	}
	return s.tx(func(tx *sql.Tx) error {
		computer, err := localComputer(tx)
		if err != nil {
			return err
		}
		res, err := tx.Exec(`UPDATE computer_agents SET paused=?,updated_at=? WHERE computer=? AND provider=?`, v, now(), computer, provider)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("%w: agent %s is not set up on this computer", ErrRejected, adapters.ProviderTitle(provider))
		}
		return nil
	})
}

// SetAgentFullAccess turns «Разрешить любые команды» on or off for an agent
// of this computer (T-054, D-065). New tasks of the agent take it; started
// tasks keep what they started with.
func (s *Store) SetAgentFullAccess(provider string, on bool) error {
	v := 0
	if on {
		v = 1
	}
	return s.tx(func(tx *sql.Tx) error {
		computer, err := localComputer(tx)
		if err != nil {
			return err
		}
		res, err := tx.Exec(`UPDATE computer_agents SET full_access=?,updated_at=? WHERE computer=? AND provider=?`, v, now(), computer, provider)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("%w: agent %s is not set up on this computer", ErrRejected, adapters.ProviderTitle(provider))
		}
		return nil
	})
}

// SetAllAgentsFullAccess turns «Любые команды» on or off for every agent set
// up on this computer at once (T-056). Other computers keep their own setting:
// each computer decides for itself.
func (s *Store) SetAllAgentsFullAccess(on bool) error {
	v := 0
	if on {
		v = 1
	}
	return s.tx(func(tx *sql.Tx) error {
		computer, err := localComputer(tx)
		if err != nil {
			return err
		}
		res, err := tx.Exec(`UPDATE computer_agents SET full_access=?,updated_at=? WHERE computer=?`, v, now(), computer)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("%w: no agents are set up on this computer", ErrRejected)
		}
		return nil
	})
}

// MaxAgentModels bounds the model names the owner lists for one agent.
const MaxAgentModels = 12

// SetAgentModels records the model names the owner listed for an agent of
// this computer (T-043). Blank and repeated names are dropped; an empty list
// clears it.
func (s *Store) SetAgentModels(provider string, models []string) error {
	clean, err := normalizeAgentModels(provider, models)
	if err != nil {
		return err
	}
	return s.tx(func(tx *sql.Tx) error { return setAgentModels(tx, provider, clean) })
}

func normalizeAgentModels(provider string, models []string) (string, error) {
	if !TaskProviders[provider] {
		return "", fmt.Errorf("%w: unknown agent %q", ErrRejected, provider)
	}
	clean := []string{}
	seen := map[string]bool{}
	for _, m := range models {
		m = strings.TrimSpace(m)
		if m == "" || seen[m] {
			continue
		}
		if _, _, err := modelcatalog.Resolve(provider, m); err != nil {
			return "", fmt.Errorf("%w: %q is not a valid model selection", ErrRejected, m)
		}
		seen[m] = true
		clean = append(clean, m)
	}
	if len(clean) > MaxAgentModels {
		return "", fmt.Errorf("%w: at most %d models per agent", ErrRejected, MaxAgentModels)
	}
	return strings.Join(clean, "\n"), nil
}

func setAgentModels(tx *sql.Tx, provider, models string) error {
	computer, err := localComputer(tx)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE computer_agents SET models=?,updated_at=? WHERE computer=? AND provider=?`,
		models, now(), computer, provider); err != nil {
		return err
	}
	return setMeta(tx, "coordinator_models:"+provider, models)
}

// An agent can be configured for coordination even when its CLI is only
// installed on other computers. Existing local agent lists take precedence.
func coordinatorModelList(tx *sql.Tx, computer, provider string) (string, error) {
	var models string
	err := tx.QueryRow(`SELECT COALESCE(
		(SELECT models FROM computer_agents WHERE computer=? AND provider=?),
		(SELECT value FROM meta WHERE key=?), ?)`,
		computer, provider, "coordinator_models:"+provider, strings.Join(modelcatalog.Defaults(provider), "\n")).Scan(&models)
	return models, err
}

func coordinatorModelLists(tx *sql.Tx, computer string) (map[string][]string, error) {
	lists := make(map[string][]string, len(TaskProviders))
	for provider := range TaskProviders {
		models, err := coordinatorModelList(tx, computer, provider)
		if err != nil {
			return nil, err
		}
		lists[provider] = splitModels(models)
	}
	return lists, nil
}

func splitModels(s string) []string {
	out := []string{}
	for _, m := range strings.Split(s, "\n") {
		if m = strings.TrimSpace(m); m != "" {
			out = append(out, m)
		}
	}
	return out
}

// modelAllowed checks a start_task model against the owner's list. Claude
// takes its own names (opus, sonnet, haiku) and full model names; Codex and
// Cursor take only a listed name, because an unknown one fails the run.
func modelAllowed(provider, model string, listed []string) error {
	if _, _, err := modelcatalog.Resolve(provider, model); err != nil {
		return fmt.Errorf("%w: %v", ErrRejected, err)
	}
	if model == "" || provider == "claude" {
		return nil
	}
	for _, m := range listed {
		if m == model {
			return nil
		}
	}
	if len(listed) == 0 {
		return fmt.Errorf("%w: the owner listed no models for %s on this computer; leave model out to use its default", ErrRejected, provider)
	}
	if near := nearModel(model, listed); near != "" {
		// Coordinator feedback 2026-11-12: the owner's list had a typo of the
		// right name, and the task was refused with no hint.
		return fmt.Errorf("%w: model %q is not in the owner's list for %s, but the list has %q, which differs by a letter or two: if that is a typo in the list, ask the owner to fix it on the agent's card; otherwise use one of: %s, or leave model out", ErrRejected, model, provider, near, strings.Join(listed, ", "))
	}
	return fmt.Errorf("%w: model %q is not in the owner's list for %s: %s; use one of these or leave model out", ErrRejected, model, provider, strings.Join(listed, ", "))
}

// nearModel finds a listed name at most two letters away from model, the
// closest first: a likely typo on one side or the other.
func nearModel(model string, listed []string) string {
	best, bestD := "", 3
	for _, m := range listed {
		if d := editDistance(strings.ToLower(model), strings.ToLower(m), bestD); d < bestD {
			best, bestD = m, d
		}
	}
	return best
}

// editDistance counts single-letter edits between a and b, giving up at
// limit.
func editDistance(a, b string, limit int) int {
	ra, rb := []rune(a), []rune(b)
	if d := len(ra) - len(rb); d >= limit || -d >= limit {
		return limit
	}
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		low := cur[0]
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			low = min(low, cur[j])
		}
		if low >= limit {
			return limit
		}
		prev, cur = cur, prev
	}
	return min(prev[len(rb)], limit)
}

// RemoveComputerAgent disconnects an agent of this computer from the window
// (T-046). Its tasks keep their own copy of the program and profile; an
// agent with a running or waiting task is not removed.
func (s *Store) RemoveComputerAgent(provider string) error {
	return s.tx(func(tx *sql.Tx) error {
		computer, err := localComputer(tx)
		if err != nil {
			return err
		}
		busy, err := s.unfinishedAgentTasks(tx, computer, provider)
		if err != nil {
			return err
		}
		if busy > 0 {
			return fmt.Errorf("%w: agent %s has %d unfinished tasks; stop or finish them first", ErrRejected, adapters.ProviderTitle(provider), busy)
		}
		res, err := tx.Exec(`DELETE FROM computer_agents WHERE computer=? AND provider=?`, computer, provider)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("%w: agent %s is not set up on this computer", ErrRejected, adapters.ProviderTitle(provider))
		}
		return nil
	})
}

// Keep the catalog writer reserved while checking every project, including
// those hidden from the sidebar. Any unreadable project blocks removal.
func (s *Store) unfinishedAgentTasks(tx *sql.Tx, computer, provider string) (int, error) {
	const count = `SELECT COUNT(*) FROM tasks WHERE computer=? AND provider=? AND state IN ('running','waiting_coordinator','waiting_owner')`
	var total int
	if s.split == nil {
		err := tx.QueryRow(count, computer, provider).Scan(&total)
		return total, err
	}
	ctx := context.Background()
	files, err := splitProjectFiles(ctx, tx)
	if err != nil {
		return 0, err
	}
	for _, file := range files {
		db, err := s.split.open(file)
		if err != nil {
			return 0, err
		}
		var n int
		if err := db.QueryRowContext(ctx, count, computer, provider).Scan(&n); err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}
