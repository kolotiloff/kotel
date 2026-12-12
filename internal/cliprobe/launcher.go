package cliprobe

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

// Launcher identifies the selected link and the program it launches.
// For a versioned runtime the entry script is part of that identity too.
type Launcher struct {
	provider, selected string
	Program            []string
	files              []os.FileInfo
}

func InspectLauncher(provider, selected string) (Launcher, bool) {
	if !filepath.IsAbs(selected) {
		return Launcher{}, false
	}
	resolved, err := filepath.EvalSymlinks(selected)
	if err != nil {
		return Launcher{}, false
	}
	l := Launcher{provider: provider, selected: selected, Program: []string{resolved}}
	if provider == "cursor" {
		l.Program = adapters.CursorProgram(resolved)
	}
	for _, path := range l.Program {
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			return Launcher{}, false
		}
		l.files = append(l.files, info)
	}
	return l, true
}

func (l Launcher) Executable() bool {
	return len(l.files) > 0 && platform.IsExecutable(l.Program[0], l.files[0])
}

func sameProgramFile(old, current os.FileInfo) bool {
	return os.SameFile(old, current) && old.Mode() == current.Mode() && old.Size() == current.Size() && old.ModTime().Equal(current.ModTime())
}

// Current checks the original selection again. The previous link target can
// remain on disk even though a different release is now active.
func (l Launcher) Current() bool {
	if len(l.files) == 0 {
		return false
	}
	if len(l.files) == 1 {
		info, err := os.Stat(l.selected)
		return err == nil && sameProgramFile(l.files[0], info)
	}
	next, ok := InspectLauncher(l.provider, l.selected)
	return ok && slices.Equal(l.Program, next.Program) && slices.EqualFunc(l.files, next.files, sameProgramFile)
}
