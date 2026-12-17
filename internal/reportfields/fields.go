// Package reportfields defines the optional metadata accepted on a worker report.
package reportfields

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxFiles = 20
	MaxText  = 500
	MaxPath  = 300
)

// Validate checks metadata without changing the report or sending anything.
func Validate(changes, tests string, files []string) error {
	oneLine := func(name, value string, max int) error {
		v := strings.TrimSpace(value)
		if utf8.RuneCountInString(v) > max || strings.IndexFunc(v, unicode.IsControl) >= 0 {
			return fmt.Errorf("%s is one line of up to %d characters", name, max)
		}
		return nil
	}
	if err := oneLine("changes", changes, MaxText); err != nil {
		return err
	}
	if err := oneLine("tests", tests, MaxText); err != nil {
		return err
	}
	if len(files) > MaxFiles {
		return fmt.Errorf("at most %d files; put a longer list in a file", MaxFiles)
	}
	for _, f := range files {
		if err := oneLine("a file path", f, MaxPath); err != nil {
			return err
		}
		if strings.TrimSpace(f) == "" {
			return errors.New("empty file path")
		}
	}
	return nil
}
