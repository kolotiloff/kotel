package main

import (
	"strings"
	"testing"
)

func TestDesktopPageScript(t *testing.T) {
	p := windowPage{address: "http://127.0.0.1:23456/#private"}
	s := p.desktopScript("prepare();")
	if !strings.Contains(s, "window === window.top") || !strings.Contains(s, `location.href.split('#')[0] === "http://127.0.0.1:23456/"`) ||
		strings.Contains(s, "private") || !strings.Contains(s, "prepare();") {
		t.Fatal("missing desktop origin guard or key in script")
	}
	for _, addr := range []string{
		"", "file:///tmp/index.html", "http://127.0.0.1:0/", "http://127.0.0.1/", "http://127.0.0.1:65536/",
		"http://127.0.0.1:12@elsewhere/", "http://user@127.0.0.1:12/", "http://127.0.0.1:12/?preview",
		"http://127.0.0.1:12/html-preview", "http://127.0.0.1:12/task-pane",
	} {
		if script := (windowPage{address: addr}).desktopScript("prepare();"); script != "" {
			t.Errorf("desktop script outside the app at %q", addr)
		}
	}
}
