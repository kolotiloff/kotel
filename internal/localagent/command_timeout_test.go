package localagent

import (
	"testing"
	"time"
)

func TestInteractiveCommandTimeout(t *testing.T) {
	box := Toolbox{StepTimeout: 120 * time.Second}
	if box.commandTimeout(300) != box.StepTimeout {
		t.Fatal("extended existing limit")
	}
	box.allowLongCommands = true
	for seconds, want := range map[int]int{0: 120, 5: 5, 300: 300, 600: 600, 601: 120} {
		if got := box.commandTimeout(seconds); got != time.Duration(want)*time.Second {
			t.Fatal(seconds, got)
		}
	}
}
