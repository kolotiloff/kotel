package localagent

import (
	"strings"
	"testing"
)

func TestWindowsShellQuotes(t *testing.T) {
	const query = `find changesets "order by changesetid desc limit 10" --format="{changesetid}"`
	out, err := shellCommand("echo " + query).CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != query {
		t.Fatalf("%q %v", out, err)
	}
}
