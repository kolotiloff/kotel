package benchmarks

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Access-controlled data lives only in the importing profile. Pin each
// revision in the suite ID so a replay cannot silently use another sample.
func privateSets(root string) []sampleSet {
	var sets []sampleSet
	for _, source := range []struct{ key, name, desc string }{
		{"gpqa-diamond", "GPQA Diamond", "Экспертные вопросы, локальный набор"},
		{"hle-mc", "HLE (Text MC)", "Текстовые задания с выбором ответа, локальный набор"},
	} {
		path := filepath.Join(root, "benchmark-data", source.key+".json")
		rows, hash := privateRows(path)
		if len(rows) == 0 || (source.key == "gpqa-diamond" && len(rows) != 198) {
			continue
		}
		id := fmt.Sprintf("%s~%d~%s", source.key, len(rows), hash)
		sets = append(sets, sampleSet{id, "knowledge", source.name, source.desc, len(rows), func() []sample { return rows }})
	}
	if all := readHLE(filepath.Join(root, "benchmark-data", packs[0].output)); len(all) > 0 {
		for _, opt := range []struct {
			key, name, detail string
			images, free      bool
		}{
			{"hle-mc", "HLE (Text MC)", "Текст с выбором ответа", false, false},
			{"hle-text", "HLE (Text)", "Все текстовые задания", false, true},
			{"hle-choice", "HLE (MC)", "Выбор ответа, включая изображения", true, false},
			{"hle-full", "HLE", "Все задания с изображениями и свободным ответом", true, true},
		} {
			var rows []sample
			for _, row := range all {
				if (opt.images || row.Image == "") && (opt.free || !row.Free) {
					rows = append(rows, row)
				}
			}
			var buf bytes.Buffer
			if writeRows(&buf, rows) != nil {
				continue
			}
			// Match the original Python importer. JSON encoders differ on
			// Unicode line separators. Leave literal escaped backslashes intact.
			canonical := strings.NewReplacer("\\\\", "\\\\", "\\u2028", "\u2028", "\\u2029", "\u2029").Replace(buf.String())
			id := fmt.Sprintf("%s~%d~%s", opt.key, len(rows), hashKey(canonical)[:16])
			duplicate := false
			for _, set := range sets {
				if set.id == id {
					duplicate = true
				}
			}
			if !duplicate {
				sets = append(sets, sampleSet{id, "knowledge", opt.name, opt.detail, len(rows), func() []sample { return rows }})
			}
		}
	}
	return sets
}

func privateRows(path string) ([]sample, string) {
	const limit = 16 << 20
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, ""
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, ""
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(data) > limit {
		return nil, ""
	}
	var rows []sample
	if json.Unmarshal(data, &rows) != nil || len(rows) > 3000 {
		return nil, ""
	}
	seen := map[string]bool{}
	for _, r := range rows {
		var answer string
		if r.Free || r.Image != "" || r.ID == "" || len(r.ID) > 96 || seen[r.ID] || strings.TrimSpace(r.Input) == "" || len(r.Input) > 128<<10 || json.Unmarshal(r.Answer, &answer) != nil || len(answer) != 1 || answer[0] < 'A' || answer[0] > 'Z' {
			return nil, ""
		}
		seen[r.ID] = true
	}
	digest := sha256.Sum256(data)
	return rows, fmt.Sprintf("%x", digest[:8])
}

// Counts are still meaningful in history after a private set is removed.
func suiteSize(id string) int {
	if s, ok := dataset(id); ok {
		return s.count
	}
	parts := strings.Split(id, "~")
	if len(parts) == 3 && (parts[0] == "gpqa-diamond" || parts[0] == "hle-mc" || parts[0] == "hle-full" || parts[0] == "hle-text" || parts[0] == "hle-choice") {
		if n, err := strconv.Atoi(parts[1]); err == nil && n > 0 && n <= 3000 {
			return n
		}
	}
	return 1
}

// Refresh after an atomic install/removal by the desktop process. A running
// comparison retains its own immutable selection.
func (s *Store) currentPrivate() []sampleSet {
	s.packMu.Lock()
	defer s.packMu.Unlock()
	root := filepath.Dir(s.path)
	var stamp string
	for _, name := range []string{packs[0].output, packs[1].output, "hle-mc.json"} {
		if st, err := os.Lstat(filepath.Join(root, "benchmark-data", name)); err == nil {
			stamp += fmt.Sprintf("%s/%d/%d", name, st.Size(), st.ModTime().UnixNano())
		}
	}
	if stamp != s.packStamp {
		s.private = privateSets(root)
		s.packStamp = stamp
	}
	return s.private
}
func (s *Store) dataset(id string) (sampleSet, bool) {
	for _, set := range s.currentPrivate() {
		if id == set.id {
			return set, true
		}
	}
	return dataset(id)
}

func (s *Store) Catalog() []SuiteDef {
	out := Catalog()
	for _, set := range s.currentPrivate() {
		out = append(out, set.definition())
	}
	return out
}
