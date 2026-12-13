package benchmarks

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/google/safeopen"
)

// GraderVersion is independent of the application build. Changing the prompt
// contract or the scoring rules invalidates like-for-like comparisons.
// Version 3 scores an exhausted execution budget as a failed attempt.
const GraderVersion = 3

// Only inspect the requested artifact. A model can leave a symlink, pipe or
// very large file in the workspace. Never substitute prose for a missing file.
func artifact(dir, name string) ([]byte, error) {
	const limit = 256 << 10
	st, err := os.Lstat(filepath.Join(dir, name))
	if err != nil || !st.Mode().IsRegular() || st.Size() > limit {
		return nil, errors.New("invalid artifact")
	}
	f, err := safeopen.OpenAt(dir, name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(raw) > limit || !utf8.Valid(raw) {
		return nil, errors.New("unreadable artifact")
	}
	return raw, nil
}

func decodeArtifact(raw []byte, dst any) error {
	// Reject duplicate keys (including case variants), trailing objects and
	// explicit nulls before decoding into Go's zero-valued fields.
	d := json.NewDecoder(bytes.NewReader(raw))
	if err := checkValue(d, 0); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("trailing JSON")
	}
	d = json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	return d.Decode(dst)
}

func checkValue(d *json.Decoder, depth int) error {
	if depth > 16 {
		return errors.New("nested too deeply")
	}
	tok, err := d.Token()
	if err != nil {
		return err
	}
	if tok == nil {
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
			if err != nil || !ok || keys[name] || strings.ToLower(name) != name {
				return errors.New("invalid answer key")
			}
			keys[name] = true
		}
		if err := checkValue(d, depth+1); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}
