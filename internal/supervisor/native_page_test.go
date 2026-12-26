package supervisor

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestNativeBriefPaging(t *testing.T) {
	w := nativeSession{brief: "xy" + strings.Repeat("件", 7500)}
	var joined string
	for len(joined) < len(w.brief) {
		text, failed := w.call(t.Context(), "read_task", []byte(fmt.Sprintf("{\"offset\":%d}", len(joined))))
		page, _, _ := strings.Cut(text, "\n[Continue with")
		if failed || len(page) == 0 || len(text) > 6200 || !utf8.ValidString(page) {
			t.Fatalf("bad page of length %d", len(text))
		}
		joined += page
	}
	if joined != w.brief {
		t.Fatal("lost content")
	}
	if _, bad := w.call(t.Context(), "read_task", []byte("{\"offset\":3}")); !bad {
		t.Fatal("split UTF-8")
	}
}
