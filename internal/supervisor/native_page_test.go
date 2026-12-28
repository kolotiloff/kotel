package supervisor

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

func TestNativeBriefPaging(t *testing.T) {
	w := nativeSession{brief: "xy" + strings.Repeat("件", 7500)}
	var joined string
	for len(joined) < len(w.brief) {
		text, _, _, failed := w.call(t.Context(), "read_task", []byte(fmt.Sprintf("{\"offset\":%d}", len(joined))))
		page, _, _ := strings.Cut(text, "\n[Continue with")
		if failed || len(page) == 0 || len(text) > 6200 || !utf8.ValidString(page) {
			t.Fatalf("bad page of length %d", len(text))
		}
		joined += page
	}
	if joined != w.brief {
		t.Fatal("lost content")
	}
	if _, _, _, bad := w.call(t.Context(), "read_task", []byte("{\"offset\":3}")); !bad {
		t.Fatal("split UTF-8")
	}
}

func TestNativeImageOlderProject(t *testing.T) {
	w := nativeSession{ctx: t.Context(), tools: localagent.NewToolbox("", true, false, false, nil, 0).Definitions(), replies: make(chan localagent.NativeReply, 1)}
	w.read.Store(true)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	text, im, _, failed := w.call(ctx, "read_file", []byte(`{"path":"old.JPG"}`))
	if !failed || im != nil || !strings.Contains(text, "updated") || len(w.replies) > 0 {
		t.Fatal("image requested from older project computer")
	}
}
