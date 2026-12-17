package core

import (
	"fmt"
	"strings"

	"github.com/kolotiloff/agent-messenger/internal/reportfields"
)

// MaxReportFiles is the number of paths a worker can include.
const MaxReportFiles = reportfields.MaxFiles

// ReportParts is a worker's report with optional fields. It is stored and
// sent as one text with labelled lines, so it travels to other computers and
// shows in the window like any report.
type ReportParts struct {
	Text    string
	Changes string
	Tests   string
	Files   []string
}

// Compose checks the parts and joins them.
func (p ReportParts) Compose() (string, error) {
	text := strings.TrimSpace(p.Text)
	if text == "" {
		return "", fmt.Errorf("%w: report needs text", ErrRejected)
	}
	if err := reportfields.Validate(p.Changes, p.Tests, p.Files); err != nil {
		return "", fmt.Errorf("%w: %v", ErrRejected, err)
	}
	lines := []string{text}
	if v := strings.TrimSpace(p.Changes); v != "" {
		lines = append(lines, "Изменения: "+v)
	}
	if v := strings.TrimSpace(p.Tests); v != "" {
		lines = append(lines, "Тесты: "+v)
	}
	files := make([]string, 0, len(p.Files))
	for _, f := range p.Files {
		files = append(files, strings.TrimSpace(f))
	}
	if len(files) > 0 {
		lines = append(lines, "Файлы: "+strings.Join(files, ", "))
	}
	return strings.Join(lines, "\n"), nil
}
