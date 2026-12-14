package benchmarks

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"unicode/utf8"

	"github.com/google/safeopen"
)

// GraderVersion is independent of the application build. Changing the prompt
// contract or the scoring rules invalidates like-for-like comparisons.
// Version 3 scores an exhausted execution budget as a failed attempt.
// Version 4 reports the fraction of fully solved attempts.
const GraderVersion = 4

var (
	errAnswerSize     = errors.New("result file too large")
	errAnswerType     = errors.New("result file not regular")
	errAnswerEncoding = errors.New("result file not UTF-8")
)

// Do not persist filesystem paths or raw OS error text in the report.
func artifactNote(err error) string {
	switch {
	case errors.Is(err, os.ErrNotExist):
		return "required result file missing"
	case err == errAnswerSize, err == errAnswerType, err == errAnswerEncoding:
		return err.Error()
	default:
		return "result file unreadable"
	}
}

// Only inspect the requested artifact. A model can leave a symlink, pipe or
// very large file in the workspace. Never substitute prose for a missing file.
func artifact(dir, name string) ([]byte, error) {
	const limit = 256 << 10
	st, err := os.Lstat(filepath.Join(dir, name))
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errAnswerType
	}
	if st.Size() > limit {
		return nil, errAnswerSize
	}
	f, err := safeopen.OpenAt(dir, name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > limit {
		return nil, errAnswerSize
	}
	if !utf8.Valid(raw) {
		return nil, errAnswerEncoding
	}
	return raw, nil
}

func checkValue(d *json.Decoder, depth int, source string) error {
	if depth > 16 {
		return errors.New("nested too deeply")
	}
	tok, err := d.Token()
	if err != nil {
		return err
	}
	if tok == nil && (depth < 2 || source != "crux" && source != "bfcl") {
		return errors.New("null answer")
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	keys := map[string]bool{}
	for d.More() {
		if delim == '{' {
			k, err := d.Token()
			name, ok := k.(string)
			if err != nil || !ok || keys[name] {
				return errors.New("invalid answer key")
			}
			keys[name] = true
		}
		if err := checkValue(d, depth+1, source); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}
