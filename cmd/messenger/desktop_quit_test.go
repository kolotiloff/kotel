package main

import (
	"strings"
	"testing"
)

func TestExplicitDesktopQuit(t *testing.T) {
	for _, v := range []string{"", "Q", "x"} {
		if desktopQuitRequested(strings.NewReader(v)) != (v == "Q") {
			t.Fatalf("pipe %q", v)
		}
	}
}
