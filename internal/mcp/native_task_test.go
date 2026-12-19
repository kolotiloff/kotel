package mcp

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNativeToolRelay(t *testing.T) {
	for _, addr := range []string{"https://example.invalid:80/secret", "http://127.0.0.1:4321", "http://127.0.0.1:4321/key?token=secret", "http://user@127.0.0.1:4321/key"} {
		if relayNativeTask(addr, strings.NewReader(""), &bytes.Buffer{}) == nil {
			t.Fatal("invalid address accepted")
		}
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/should-not-run", 307)
			return
		}
		if r.URL.Path != "/cap" || r.Method != "POST" {
			t.Error("unexpected request")
			return
		}
		fmt.Fprintln(w, `{"jsonrpc":"2.0","result":{},"id":1}`)
	}))
	defer s.Close()
	var out bytes.Buffer
	const input = "{\"method\":\"ping\",\"id\":1}\n"
	if err := relayNativeTask(s.URL+"/cap", strings.NewReader(input), &out); err != nil || out.String() != "{\"jsonrpc\":\"2.0\",\"result\":{},\"id\":1}\n" {
		t.Fatal(err, out.String())
	}
	if relayNativeTask(s.URL+"/redirect", strings.NewReader(input), &out) == nil {
		t.Fatal("redirect followed")
	}
}
