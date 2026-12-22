package supervisor

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
)

func TestModelLoopbackPreservesReadFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := io.MultiReader(strings.NewReader("prefix"), iotest.ErrReader(io.ErrUnexpectedEOF))
		writeModelProxyResponse(w, &http.Response{StatusCode: 200, Body: io.NopCloser(body)}, nil)
	}))
	defer server.Close()
	resp, err := server.Client().Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if string(data) != "prefix" || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated stream returned %q, %v", data, err)
	}
}
