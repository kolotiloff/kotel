//go:build !windows

package localagent

import "os"

// Only the owning process can read the open file. The OS recovers its space
// when the last descriptor closes, including after an interrupted worker.
func openCommandSpill(dir string) (*os.File, error) {
	f, err := os.CreateTemp(dir, ".kotel-output-")
	if err != nil {
		return nil, err
	}
	if err := os.Remove(f.Name()); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
