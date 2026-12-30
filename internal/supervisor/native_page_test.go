package supervisor

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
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
		text, _, _, _, failed := w.call(t.Context(), "read_task", []byte(fmt.Sprintf("{\"offset\":%d}", len(joined))))
		page, _, _ := strings.Cut(text, "\n[Continue with")
		if failed || len(page) == 0 || len(text) > 6200 || !utf8.ValidString(page) {
			t.Fatalf("bad page of length %d", len(text))
		}
		joined += page
	}
	if joined != w.brief {
		t.Fatal("lost content")
	}
	if _, _, _, _, bad := w.call(t.Context(), "read_task", []byte("{\"offset\":3}")); !bad {
		t.Fatal("split UTF-8")
	}
}

func TestNativeBriefPagingBoundsEncodedReply(t *testing.T) {
	note := strings.Repeat("ё\"\\\n", 4000) + "конец"
	brief, err := json.Marshal(struct {
		Run      int    `json:"run"`
		FollowUp string `json:"follow_up"`
	}{2, note})
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, brief string
		multi       bool
	}{
		{name: "short", brief: "One brief with <&> and 🙂."},
		{name: "escaped clarification", brief: string(brief), multi: true},
		{name: "raw history", brief: strings.Repeat("<&>🙂", 3500), multi: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := nativeSession{ctx: t.Context(), brief: tt.brief}
			var joined strings.Builder
			var pages int
			for joined.Len() < len(tt.brief) {
				offset := joined.Len()
				req := httptest.NewRequest(http.MethodPost, "/fixture", strings.NewReader(fmt.Sprintf(
					`{"jsonrpc":"2.0","id":"10000000-0000-4000-8000-000000000001","method":"tools/call","params":{"name":"read_task","arguments":{"offset":%d}}}`, offset)))
				response := httptest.NewRecorder()
				w.serve("/fixture", response, req)
				if response.Code != http.StatusOK || response.Body.Len() > 5000 {
					t.Fatalf("read_task returned HTTP %d and %d serialized bytes at offset %d", response.Code, response.Body.Len(), offset)
				}
				var reply struct {
					Result struct {
						Content []struct{ Type, Text string }
						IsError bool `json:"isError"`
					}
				}
				if err := json.Unmarshal(response.Body.Bytes(), &reply); err != nil ||
					reply.Result.IsError || len(reply.Result.Content) != 1 || reply.Result.Content[0].Type != "text" {
					t.Fatalf("invalid MCP response: %v", err)
				}
				page, hint, more := strings.Cut(reply.Result.Content[0].Text, "\n[Continue with read_task(")
				if page == "" || !utf8.ValidString(page) {
					t.Fatal("empty page or a split UTF-8 character")
				}
				joined.WriteString(page)
				pages++
				if more != (joined.Len() < len(tt.brief)) || more && hint != fmt.Sprintf(`{"offset":%d})]`, joined.Len()) {
					t.Fatalf("incorrect continuation hint at byte %d", joined.Len())
				}
			}
			if joined.String() != tt.brief || (pages > 1) != tt.multi {
				t.Fatalf("incorrect brief after reading %d pages", pages)
			}
		})
	}
}

func TestNativeImageOlderProject(t *testing.T) {
	w := nativeSession{ctx: t.Context(), tools: localagent.NewToolbox("", true, false, false, nil, 0).Definitions(), replies: make(chan localagent.NativeReply, 1)}
	w.read.Store(true)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	text, im, _, _, failed := w.call(ctx, "read_file", []byte(`{"path":"old.JPG"}`))
	if !failed || im != nil || !strings.Contains(text, "updated") || len(w.replies) > 0 {
		t.Fatal("image requested from older project computer")
	}
}
