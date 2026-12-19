package localagent

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// Team tools are a closed set. Never run a shell or use the caller's file
// system, environment, absolute paths or extra read roots.
func TeamTools() []ToolDef {
	var out []ToolDef
	for _, def := range NewToolbox("", false, false, false, nil, time.Minute).Definitions() {
		switch def.Function.Name {
		case "list_files", "read_file", "write_file", "edit_file":
			out = append(out, def)
		}
	}
	return out
}

type TeamFiles struct{ read map[string][32]byte }

func (f *TeamFiles) Execute(folder string, call ToolCall) (string, error) {
	var in struct {
		Path, Target         string
		Replacement, Content *string
		Start                int `json:"start_line"`
		End                  int `json:"end_line"`
		Max                  int `json:"max_entries"`
	}
	denied := errors.New("Project file unavailable")
	if json.Unmarshal([]byte(call.Function.Arguments), &in) != nil {
		return "", denied
	}
	name := filepath.ToSlash(in.Path)
	if name == "" && call.Function.Name == "list_files" {
		name = "."
	}
	if !fs.ValidPath(name) || strings.ContainsAny(name, ":\\\x00") {
		return "", denied
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return "", denied
	}
	defer root.Close()
	for part := name; part != "."; part = filepath.Dir(part) {
		if strings.EqualFold(filepath.Base(part), ".git") {
			return "", denied
		}
		info, e := root.Lstat(part)
		if e != nil && !os.IsNotExist(e) || e == nil && info.Mode()&os.ModeSymlink != 0 {
			return "", denied
		}
	}
	if call.Function.Name == "list_files" {
		info, err := root.Lstat(name)
		if err != nil || !info.IsDir() {
			return "", denied
		}
		dir, err := root.Open(name)
		if err != nil {
			return "", denied
		}
		defer dir.Close()
		if in.Max <= 0 {
			in.Max = 200
		}
		entries, e := dir.ReadDir(min(in.Max, 500))
		if e != nil && e != io.EOF {
			return "", denied
		}
		var list []string
		for _, v := range entries {
			if v.Type()&os.ModeSymlink != 0 || strings.EqualFold(v.Name(), ".git") {
				continue
			}
			item := v.Name()
			if v.IsDir() {
				item += "/"
			}
			list = append(list, item)
		}
		return strings.Join(list, "\n"), nil
	}
	const limit = 2 << 20
	info, err := root.Lstat(name)
	exists := err == nil
	var data []byte
	perm := fs.FileMode(0644)
	if exists {
		if !info.Mode().IsRegular() || info.Size() > limit {
			return "", denied
		}
		perm = info.Mode().Perm()
		src, err := root.Open(name)
		if err != nil {
			return "", denied
		}
		data, err = io.ReadAll(io.LimitReader(src, limit+1))
		src.Close()
		if err != nil || len(data) > limit || !utf8.Valid(data) || strings.IndexByte(string(data), 0) >= 0 {
			return "", denied
		}
	} else if !os.IsNotExist(err) || call.Function.Name != "write_file" {
		return "", denied
	}
	digest := sha256.Sum256(data)
	if call.Function.Name == "read_file" {
		if f.read == nil {
			f.read = make(map[string][32]byte)
		}
		lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		start := max(1, in.Start)
		if start > len(lines) {
			return "", errors.New("Line outside file")
		}
		end := in.End
		if end < start {
			end = start + defaultReadLines - 1
		}
		var out strings.Builder
		for n := start; n <= min(end, len(lines), start+maxReadLines-1); n++ {
			fmt.Fprintf(&out, "%d: %s\n", n, lines[n-1])
			if out.Len() > 512<<10 {
				return "", errors.New("Read fewer lines")
			}
		}
		f.read[name] = digest
		return out.String(), nil
	}
	if exists && f.read[name] != digest {
		return "", errors.New("Read the current file before editing")
	}
	var next string
	switch call.Function.Name {
	case "edit_file":
		if in.Target == "" || in.Replacement == nil || strings.Count(string(data), in.Target) != 1 {
			return "", errors.New("Expected one exact match")
		}
		next = strings.Replace(string(data), in.Target, *in.Replacement, 1)
	case "write_file":
		if in.Content == nil {
			return "", denied
		}
		next = *in.Content
	default:
		return "", denied
	}
	if len(next) > limit || strings.IndexByte(next, 0) >= 0 {
		return "", denied
	}
	// Replace rather than truncate a file that might have another hard link.
	tmp := filepath.Join(filepath.Dir(name), ".kotel-"+rand.Text())
	if !exists && root.MkdirAll(filepath.Dir(name), 0755) != nil {
		return "", denied
	}
	dest, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return "", denied
	}
	defer root.Remove(tmp)
	_, err = dest.WriteString(next)
	if dest.Close() != nil || err != nil {
		return "", denied
	}
	if !exists {
		if root.Link(tmp, name) != nil {
			return "", denied
		}
	} else if root.Rename(tmp, name) != nil {
		return "", denied
	}
	delete(f.read, name)
	return "Updated " + name, nil
}
