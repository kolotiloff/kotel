package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ValidProjectName accepts short human names: letters, digits, spaces, dots,
// dashes and underscores.
func ValidProjectName(name string) bool {
	return name != "" && strings.TrimSpace(name) == name && utf8.RuneCountInString(name) <= maxProjectName && projectNamePattern.MatchString(name)
}

// CanonicalFolder resolves a project folder: an existing absolute directory,
// not a temporary one.
func CanonicalFolder(folder string) (string, error) {
	if !filepath.IsAbs(folder) {
		return "", fmt.Errorf("%w: the folder must be an absolute path", ErrRejected)
	}
	resolved, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return "", fmt.Errorf("%w: the folder does not exist", ErrRejected)
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("%w: not a folder", ErrRejected)
	}
	if TemporaryFolder(resolved) {
		return "", fmt.Errorf("%w: temporary folders are emptied on reboot; choose another folder", ErrRejected)
	}
	if resolved == "/" {
		return "", fmt.Errorf("%w: choose a project folder, not the disk root", ErrRejected)
	}
	return resolved, nil
}

// CreateProject creates a project with its folder on this computer. Creating
// an existing project with the same folder is a no-op.
func (s *Store) CreateProject(name, folder string) error {
	if !ValidProjectName(name) {
		return fmt.Errorf("%w: invalid project name", ErrRejected)
	}
	folder, err := CanonicalFolder(folder)
	if err != nil {
		return err
	}
	return s.tx(func(tx *sql.Tx) error {
		computer, err := localComputer(tx)
		if err != nil {
			return err
		}
		var existing int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM projects WHERE name=? AND removed_at IS NULL`, name).Scan(&existing); err != nil {
			return err
		}
		// A new project may not take a name another project shows (T-065).
		var shown int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM projects WHERE name<>? AND removed_at IS NULL AND title<>'' AND lower(title)=lower(?)`, name, name).Scan(&shown); err != nil {
			return err
		}
		if shown != 0 {
			return fmt.Errorf("%w: проект с таким названием уже есть", ErrRejected)
		}
		if existing != 0 {
			var old string
			err := tx.QueryRow(`SELECT folder FROM project_folders WHERE project=? AND computer=?`, name, computer).Scan(&old)
			if err == nil && old == folder {
				if s.split != nil {
					return s.ensureSplitProject(tx, name, folder, computer)
				}
				return nil
			}
			return fmt.Errorf("%w: a project with this name already exists", ErrRejected)
		}
		at := now()
		// A removed project of the same name comes back with its history.
		res, err := tx.Exec(`UPDATE projects SET removed_at=NULL WHERE name=? AND removed_at IS NOT NULL`, name)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			if _, err := tx.Exec(`INSERT INTO projects(name,created_at) VALUES (?,?)`, name, at); err != nil {
				return err
			}
		}
		_, err = tx.Exec(`INSERT INTO project_folders(project,computer,folder,updated_at) VALUES (?,?,?,?)`, name, computer, folder, at)
		if err == nil && s.split != nil {
			return s.ensureSplitProject(tx, name, folder, computer)
		}
		return err
	})
}

// RemoveProject takes a project out of the window (T-055, D-066). It refuses
// while any task of the project is unfinished or has a run that is not
// closed, so nothing that may still run or wait is hidden. The tasks and
// their runs stay in the database; only the project's folders and its
// coordinator mark are dropped. Creating the project again brings it back.
func (s *Store) RemoveProject(name string) error {
	return s.tx(func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM projects WHERE name=? AND removed_at IS NULL`, name).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("%w: unknown project", ErrRejected)
		}
		var open int
		ctx := context.Background()
		var source projectRouteQuerier = tx
		if s.split != nil {
			file, err := splitTaskProjectFile(ctx, tx, name)
			if err != nil {
				return err
			}
			source, err = s.split.open(file)
			if err != nil {
				return err
			}
		}
		if err := source.QueryRowContext(ctx, `SELECT COUNT(*) FROM tasks t WHERE t.project=? AND (`+activeWorkWhere+`)`, name).Scan(&open); err != nil {
			return err
		}
		if open != 0 {
			return fmt.Errorf("%w: у проекта есть незавершённые задачи (%d); отмените их или дождитесь конца", ErrRejected, open)
		}
		if _, err := tx.Exec(`UPDATE projects SET removed_at=? WHERE name=?`, now(), name); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM project_folders WHERE project=?`, name); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM meta WHERE key IN (?,?)`, chatProjectPrefix+name, chatBindingPrefix+name); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM coordinator_chats WHERE project=?`, name); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM coordinator_connections WHERE project=?`, name)
		return err
	})
}

// SetProjectFolder changes the project's folder on this computer. Only new
// tasks use it; each task keeps the folder it recorded (D-025).
func (s *Store) SetProjectFolder(name, folder string) error {
	folder, err := CanonicalFolder(folder)
	if err != nil {
		return err
	}
	return s.tx(func(tx *sql.Tx) error {
		computer, err := localComputer(tx)
		if err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM projects WHERE name=? AND removed_at IS NULL`, name).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("%w: unknown project", ErrRejected)
		}
		_, err = tx.Exec(`INSERT INTO project_folders(project,computer,folder,updated_at) VALUES (?,?,?,?) ON CONFLICT(project,computer) DO UPDATE SET folder=excluded.folder,updated_at=excluded.updated_at`, name, computer, folder, now())
		return err
	})
}

// SetProjectTitle renames a project in the window (T-065). Only the shown
// name changes: tasks, the coordinator chat and other computers keep the name
// the project was created with, so nothing linked to it breaks. A title may
// not repeat another project's name or title; the project's own name clears
// the rename.
func (s *Store) SetProjectTitle(name, title string) error {
	title = strings.TrimSpace(title)
	if title == "" || utf8.RuneCountInString(title) > maxProjectName || !utf8.ValidString(title) || strings.IndexFunc(title, unicode.IsControl) >= 0 {
		return fmt.Errorf("%w: название проекта — от 1 до %d символов, в одну строку", ErrRejected, maxProjectName)
	}
	return s.tx(func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM projects WHERE name=? AND removed_at IS NULL`, name).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("%w: unknown project", ErrRejected)
		}
		rows, err := tx.Query(`SELECT name,title FROM projects WHERE name<>? AND removed_at IS NULL`, name)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var other, otherTitle string
			if err := rows.Scan(&other, &otherTitle); err != nil {
				return err
			}
			if strings.EqualFold(other, title) || strings.EqualFold(otherTitle, title) {
				return fmt.Errorf("%w: проект с таким названием уже есть", ErrRejected)
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if title == name {
			title = ""
		}
		_, err = tx.Exec(`UPDATE projects SET title=? WHERE name=?`, title, name)
		return err
	})
}

// MaxWorkerRules bounds the owner's rules for a project's workers: they are
// read on every run, so they stay short.
const MaxWorkerRules = 2000

// SetProjectWorkerRules stores the owner's rules for the project's workers
// (T-050). Tasks started afterwards carry them; an empty text removes them.
func (s *Store) SetProjectWorkerRules(name, rules string) error {
	rules = strings.TrimSpace(rules)
	if utf8.RuneCountInString(rules) > MaxWorkerRules || strings.ContainsRune(rules, 0) || !utf8.ValidString(rules) {
		return fmt.Errorf("%w: указания исполнителям — до %d символов", ErrRejected, MaxWorkerRules)
	}
	return s.tx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`UPDATE projects SET worker_rules=? WHERE name=?`, rules, name)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("%w: unknown project", ErrRejected)
		}
		return nil
	})
}

// ProjectWorkerRules returns the project's worker rules.
func (s *Store) ProjectWorkerRules(name string) (string, error) {
	var rules string
	err := s.db.QueryRow(`SELECT worker_rules FROM projects WHERE name=?`, name).Scan(&rules)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("%w: unknown project", ErrRejected)
	}
	return rules, err
}

// Project is a project with its folder on this computer.
type Project struct {
	Name string `json:"name"`
	// Title is the name shown in the window: the owner's rename, or Name.
	Title  string `json:"title"`
	Folder string `json:"folder"`
}

// Projects lists the projects and their folders on this computer.
func (s *Store) Projects() ([]Project, error) {
	computer, err := s.ComputerID()
	if err != nil {
		return nil, err
	}
	var out []Project
	rows, err := s.db.Query(`SELECT p.name,CASE WHEN p.title='' THEN p.name ELSE p.title END,COALESCE(f.folder,'') FROM projects p LEFT JOIN project_folders f ON f.project=p.name AND f.computer=? WHERE p.removed_at IS NULL ORDER BY p.created_at,p.name`, computer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.Name, &p.Title, &p.Folder); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
