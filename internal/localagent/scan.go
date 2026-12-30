package localagent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

const maxScanTime = 30 * time.Second
const maxGrepFileBytes = 2 << 20

type scanCounts struct{ files, hits atomic.Int64 }

// A filesystem call can block even after cancellation. Keep the walk read-only,
// detach its result at the deadline and never let it emit events on its own.
func (t *Toolbox) scan(parent context.Context, name, raw string) ToolOutcome {
	ctx, cancel := context.WithTimeout(parent, min(t.StepTimeout, maxScanTime))
	defer cancel()
	done := make(chan ToolOutcome, 1)
	var counts scanCounts
	go func() {
		if name == "grep" {
			done <- t.execGrep(ctx, raw, &counts)
		} else {
			done <- t.execListFiles(ctx, raw)
		}
	}()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	return t.waitScan(ctx, name, &counts, done, tick.C)
}

func (t *Toolbox) waitScan(ctx context.Context, name string, counts *scanCounts, done <-chan ToolOutcome, ticks <-chan time.Time) ToolOutcome {
	for seconds := 0; ; {
		select {
		case out := <-done:
			if ctx.Err() == nil {
				return out
			}
		case <-ctx.Done():
		case <-ticks:
			seconds++
			if t.steerPending != nil && t.steerPending() {
				return ToolOutcome{Output: "Scan stopped for a new user instruction. Do not assume the search was complete.", Detail: "local:interrupted"}
			}
			if name == "grep" && t.onProgress != nil && (seconds == 2 || seconds%5 == 0) {
				t.onProgress(fmt.Sprintf("local:scan:%d:%d", counts.files.Load(), counts.hits.Load()))
			}
			continue
		}
		if ctx.Err() == context.Canceled {
			return ToolOutcome{Output: "Scan cancelled.", IsError: true, Detail: "local:stopped"}
		}
		return ToolOutcome{Output: "File scan stopped before completion. Do not repeat this broad request. Narrow the path or use another source.", IsError: true, Detail: fmt.Sprintf("local:timeout:%d", counts.files.Load())}
	}
}

func skipScanDir(name string) bool {
	switch name {
	case ".git", ".svn", ".hg", ".plastic", "node_modules", "Library", "Temp", "obj", ".gradle", ".idea", ".vs", "DerivedData":
		return true
	}
	return false
}

func (t *Toolbox) execListFiles(ctx context.Context, raw string) ToolOutcome {
	var in struct {
		Path       string `json:"path"`
		MaxEntries int    `json:"max_entries"`
	}
	_ = json.Unmarshal([]byte(raw), &in)
	target, err := t.resolveReadPath(in.Path)
	if err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	limit := in.MaxEntries
	if limit <= 0 || limit > maxListEntries {
		limit = maxListEntries
	}
	var entries []string
	folders := 0
	truncated := false
	err = filepath.WalkDir(target, func(p string, d fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			if p == target {
				return walkErr
			}
			return nil
		}
		if p == target {
			if !d.IsDir() {
				return fmt.Errorf("expected a directory. Use read_file for a file")
			}
			return nil
		}
		name := d.Name()
		if d.IsDir() && skipScanDir(name) {
			return filepath.SkipDir
		}
		rel, _ := filepath.Rel(target, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			rel += "/"
		}
		if len(entries) >= limit {
			truncated = true
			return fs.SkipAll
		}
		if d.IsDir() {
			folders++
		}
		entries = append(entries, rel)
		return nil
	})
	if path := strings.TrimSpace(in.Path); os.IsNotExist(err) && filepath.IsLocal(path) && filepath.Clean(path) != "." {
		return ToolOutcome{Output: "Directory not found. Paths are relative to the current project. Omit path in list_files to see the project root.", IsError: true}
	}
	if err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	sort.Strings(entries)
	out := strings.Join(entries, "\n")
	if truncated {
		out += fmt.Sprintf("\n... (truncated at %d entries; pass a narrower path)", limit)
	}
	if out == "" {
		out = "(empty directory)"
	}
	return ToolOutcome{Output: out, Summary: fmt.Sprintf("list_files %s", in.Path), Detail: fmt.Sprintf("local:list:%d:%d:%t", len(entries)-folders, folders, truncated)}
}

func (t *Toolbox) execGrep(ctx context.Context, raw string, counts *scanCounts) ToolOutcome {
	var in struct {
		Pattern    string `json:"pattern"`
		Include    string `json:"include"`
		Literal    bool   `json:"literal"`
		Path       string `json:"path"`
		MaxMatches int    `json:"max_matches"`
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil || strings.TrimSpace(in.Pattern) == "" {
		return ToolOutcome{Output: "pattern is required", IsError: true}
	}
	if in.Include != "" {
		if _, err := filepath.Match(in.Include, ""); err != nil || strings.ContainsAny(in.Include, `/\`) {
			return ToolOutcome{Output: "include must be a filename glob like *.go; use path for directories", IsError: true}
		}
	}
	pattern := in.Pattern
	if in.Literal {
		pattern = regexp.QuoteMeta(pattern)
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return ToolOutcome{Output: "invalid regex: " + err.Error(), IsError: true}
	}
	target, err := t.resolveReadPath(in.Path)
	if err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	limit := in.MaxMatches
	if limit <= 0 || limit > maxGrepMatches {
		limit = maxGrepMatches
	}
	root, _ := filepath.Abs(t.Workspace)
	var matches []string
	truncated := false

	matchedFiles := 0
	err = filepath.WalkDir(target, func(p string, d fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			if p == target {
				return walkErr
			}
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if p != target && skipScanDir(name) {
				return filepath.SkipDir
			}
			return nil
		}
		if in.Include != "" {
			if ok, _ := filepath.Match(in.Include, d.Name()); !ok {
				return nil
			}
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > maxGrepFileBytes {
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return nil
		}
		defer f.Close()
		reader := bufio.NewReader(f)
		header, _ := reader.Peek(4096)
		if bytes.IndexByte(header, 0) >= 0 {
			return nil
		}
		counts.files.Add(1)
		var rel string
		sc := bufio.NewScanner(reader)
		sc.Buffer(nil, maxGrepFileBytes+1)
		lineNo := 0
		for sc.Scan() {
			lineNo++
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if hit := re.FindIndex(sc.Bytes()); hit != nil {
				if rel == "" {
					rel, _ = filepath.Rel(root, p)
					if rel == "" {
						rel = p
					}
					rel = filepath.ToSlash(rel)
					matchedFiles++
				}
				counts.hits.Add(1)
				line := matchPreview(sc.Bytes(), hit[0])
				matches = append(matches, fmt.Sprintf("%s:%d: %s", rel, lineNo, line))
				if len(matches) >= limit {
					truncated = true
					return fs.SkipAll
				}
			}
		}
		return sc.Err()
	})

	if err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	out := strings.Join(matches, "\n")
	if len(matches) == 0 {
		out = "(no matches)"
		if in.Literal && pattern != in.Pattern {
			out += "\nSearched for literal text. For a regular expression, set literal to false."
		}
	}
	if truncated {
		out += fmt.Sprintf("\n... (truncated at %d matches)", limit)
	}
	return ToolOutcome{Output: out, Summary: "grep " + in.Pattern, Detail: fmt.Sprintf("local:grep:%d:%d:%d:%t", len(matches), matchedFiles, counts.files.Load(), truncated)}
}

// Keep the match visible on a long line, even after a multibyte prefix.
func matchPreview(line []byte, offset int) string {
	const width = 240
	if len(line) <= width {
		return string(line)
	}
	start := max(0, min(offset-60, len(line)-width))
	end := start + width
	for start > 0 && !utf8.RuneStart(line[start]) {
		start--
	}
	for end < len(line) && !utf8.RuneStart(line[end]) {
		end++
	}
	s := string(line[start:end])
	if start > 0 {
		s = "…" + s
	}
	if end < len(line) {
		s += "…"
	}
	return s
}
