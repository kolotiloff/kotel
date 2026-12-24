package core

import (
	"fmt"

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
	text, err := reportfields.Compose(p.Text, p.Changes, p.Tests, p.Files)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrRejected, err)
	}
	return text, nil
}
