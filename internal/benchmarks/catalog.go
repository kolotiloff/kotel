package benchmarks

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
)

// Categories identify the skill tested by each public evaluation.
func Categories() []Category {
	return []Category{{"all", "Все"}, {"crux", "Понимание кода"}, {"bfcl", "Вызов функций"}, {"bbh", "Логика и язык"}, {"arc2", "Визуальные закономерности"},
		{"instructions", "Следование инструкциям"}, {"math", "Математика"}, {"knowledge", "Знания и точность"}, {"science", "Естественные науки"}, {"reading", "Понимание текста"}}
}

// Catalog lists datasets. A specific case is resolved only at launch.
func Catalog() []SuiteDef {
	out := make([]SuiteDef, 0, len(publicSets))
	for _, set := range publicSets {
		out = append(out, set.definition())
	}
	return out
}

type suiteSpec struct {
	verifyVision, rejectVision bool
	item                       *sample
	judge                      *Participant
	caseID                     string
	def                        SuiteDef
	prepare                    func(dir string) (string, error)
	verify                     func(dir, reply string) (score float64, passed bool, note, response string)
}

func dataset(id string) (sampleSet, bool) {
	for _, set := range publicSets {
		if set.id == id {
			return set, true
		}
	}
	return sampleSet{}, false
}

func writeFiles(dir string, files map[string]string) error {
	for rel, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func newID(prefix string) string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return prefix + "-" + hex.EncodeToString(b[:])
}
