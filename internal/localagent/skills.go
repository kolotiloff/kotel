package localagent

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// SkillEntry describes one discovered SKILL.md available to the local agent.
type SkillEntry struct {
	Name        string
	Description string
	Path        string // absolute path to SKILL.md
	Dir         string // absolute path to the skill directory
}

// DefaultSkillRoots returns the standard skill directories in priority order:
// project-local skills first, then user-global skills (~/.agents/skills).
func DefaultSkillRoots(workspace string) []string {
	var roots []string
	if ws := strings.TrimSpace(workspace); ws != "" {
		if abs, err := filepath.Abs(ws); err == nil {
			roots = append(roots, filepath.Join(abs, ".agents", "skills"))
		}
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		roots = append(roots, filepath.Join(home, ".agents", "skills"))
	}
	return roots
}

// DiscoverSkills scans roots for `<skill>/SKILL.md` files, deduplicating by
// skill name (earlier roots win) and sorting deterministically by name so
// prompt prefix KV-caching remains stable across steps.
func DiscoverSkills(roots ...string) []SkillEntry {
	return discoverSkills(false, roots...)
}

func discoverSkills(projectOnly bool, roots ...string) []SkillEntry {
	seen := make(map[string]bool)
	var found []SkillEntry
	for _, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		absRoot, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		if projectOnly {
			if resolved, err := filepath.EvalSymlinks(absRoot); err != nil || resolved != absRoot {
				continue
			}
		}
		entries, err := os.ReadDir(absRoot)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if !ent.IsDir() && ent.Type()&os.ModeSymlink == 0 {
				continue
			}
			skillDir := filepath.Join(absRoot, ent.Name())
			skillFile := filepath.Join(skillDir, "SKILL.md")
			if projectOnly {
				if ent.Type()&os.ModeSymlink != 0 {
					continue
				}
				if info, err := os.Lstat(skillFile); err != nil || !info.Mode().IsRegular() {
					continue
				}
			}
			info, err := os.Stat(skillFile)
			if err != nil || info.IsDir() {
				continue
			}
			name, desc := parseSkillFrontmatter(skillFile, ent.Name())
			key := strings.ToLower(name)
			if seen[key] {
				continue
			}
			seen[key] = true
			found = append(found, SkillEntry{
				Name:        name,
				Description: desc,
				Path:        skillFile,
				Dir:         skillDir,
			})
		}
	}
	sort.Slice(found, func(i, j int) bool {
		return strings.ToLower(found[i].Name) < strings.ToLower(found[j].Name)
	})
	return found
}

// Describe only project files a runner can open directly. Do not alias
// directories linked to skills outside the workspace.
func projectSkillPrompt(workspace string) string {
	if workspace == "" {
		return ""
	}
	workspace, err := filepath.EvalSymlinks(workspace)
	if err != nil {
		return ""
	}
	root := filepath.Join(workspace, ".agents", "skills")
	var project []SkillEntry
	for _, skill := range discoverSkills(true, root) {
		rel, err := filepath.Rel(workspace, skill.Path)
		if err != nil || !filepath.IsLocal(rel) {
			continue
		}
		skill.Path = filepath.ToSlash(rel)
		project = append(project, skill)
	}
	return FormatSkillsPrompt(project)
}

// FormatSkillsPrompt renders discovered skills into a concise, deterministic
// section appended to the system prompt.
func FormatSkillsPrompt(skills []SkillEntry) string {
	if len(skills) == 0 {
		return ""
	}
	const maxSkills = 120
	if len(skills) > maxSkills {
		skills = skills[:maxSkills]
	}
	var b strings.Builder
	b.WriteString("Available skills (if a skill matches your task, read its SKILL.md via read_file before proceeding):\n")
	for _, s := range skills {
		b.WriteString("- ")
		b.WriteString(s.Name)
		b.WriteString(" (")
		b.WriteString(s.Path)
		b.WriteString(")")
		if s.Description != "" {
			b.WriteString(": ")
			b.WriteString(s.Description)
		}
		b.WriteString("\n")
	}
	if b.Len() <= 8192 {
		return strings.TrimRight(b.String(), "\n")
	}
	// A large catalog can dwarf the actual task. Share the root for
	// conventional directories. Keep exact paths for renamed skills.
	b.Reset()
	b.WriteString("Available skills. Read a matching SKILL.md with read_file before using it.\n")
	var root string
	for _, s := range skills {
		dir := filepath.Dir(s.Path)
		if filepath.Base(dir) != s.Name {
			b.WriteString("- " + s.Name + " (" + s.Path + ")\n")
			continue
		}
		if next := filepath.Dir(dir); next != root {
			root = next
			b.WriteString(filepath.ToSlash(root) + "/<name>/SKILL.md\n")
		}
		b.WriteString("- " + s.Name + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func parseSkillFrontmatter(path, fallbackName string) (string, string) {
	f, err := os.Open(path)
	if err != nil {
		return fallbackName, ""
	}
	defer f.Close()

	name := fallbackName
	desc := ""
	sc := bufio.NewScanner(f)
	inFrontmatter := false
	lineNum := 0
	for sc.Scan() && lineNum < 60 {
		line := strings.TrimSpace(sc.Text())
		lineNum++
		if lineNum == 1 {
			if line == "---" {
				inFrontmatter = true
				continue
			}
			break
		}
		if !inFrontmatter {
			break
		}
		if line == "---" {
			break
		}
		if k, v, ok := strings.Cut(line, ":"); ok {
			key := strings.ToLower(strings.TrimSpace(k))
			val := strings.Trim(strings.TrimSpace(v), `"'`)
			switch key {
			case "name":
				if val != "" {
					name = val
				}
			case "description":
				if val != "" {
					desc = val
				}
			}
		}
	}
	if len(desc) > 220 {
		desc = strings.TrimSpace(desc[:217]) + "..."
	}
	return name, desc
}
