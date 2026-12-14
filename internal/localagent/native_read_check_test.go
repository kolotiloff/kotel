//go:build kotel_harness_check

package localagent

import (
	"context"
	"path/filepath"
	"testing"
)

func TestReadCheckScope(t *testing.T) {
	const command = `{"run":1,"task":"/harness-check qwen3 read"}`
	o := RunOptions{FullAccess: true, OwnerChat: true, JournalPath: filepath.Join(t.TempDir(), "session")}
	for _, tc := range []struct {
		brief   string
		handled bool
	}{
		{command, true},
		{`{"run":1,"task":"please /harness-check qwen3 read"}`, false},
		{`{"run":1,"task":"/harness-check qwen3 read extra"}`, false},
		{`{"run":1,"title":"/harness-check qwen3 read"}`, false},
		{`{"run":2,"task":"/harness-check qwen3 read"}`, true},
	} {
		_, handled, err := compareNativeReads(context.Background(), o, nil, "", "unrelated", tc.brief, nil)
		if handled != tc.handled || handled != (err != nil) {
			t.Fatal(tc.brief, handled, err)
		}
	}
}
