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
	MaxImageBytes      = 5 << 20
	MaxFiles           = 200
	MaxDispositionText = 20000
	MaxText            = 500
	MaxPath            = 300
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

// Compose validates the complete draft before attempting delivery. Both
// the worker and the receipt store enforce the same message budget.
func Compose(text, changes, tests string, paths []string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", errors.New("report needs text")
	}
	if err := Validate(changes, tests, paths); err != nil {
		return "", err
	}
	lines := []string{text}
	if v := strings.TrimSpace(changes); v != "" {
		lines = append(lines, "Изменения: "+v)
	}
	if v := strings.TrimSpace(tests); v != "" {
		lines = append(lines, "Тесты: "+v)
	}
	files := make([]string, 0, len(paths))
	for _, f := range paths {
		files = append(files, strings.TrimSpace(f))
	}
	if len(files) > 0 {
		lines = append(lines, "Файлы: "+strings.Join(files, ", "))
	}
	body := strings.Join(lines, "\n")
	if utf8.RuneCountInString(body) > MaxDispositionText {
		return "", fmt.Errorf("report exceeds %d characters including metadata. Shorten text or omit optional paths", MaxDispositionText)
	}
	return body, nil
}
