package localagent

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNativeImageRead(t *testing.T) {
	dir := t.TempDir()
	box := NewToolbox(dir, true, false, false, nil, time.Minute)
	box.splitWorkspace, box.nativeFiles = true, true
	var pngData, jpegData bytes.Buffer
	src := image.NewRGBA(image.Rect(0, 0, 20, 10))
	if err := png.Encode(&pngData, src); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&jpegData, src, nil); err != nil {
		t.Fatal(err)
	}
	webp, err := base64.StdEncoding.DecodeString("UklGRiIAAABXRUJQVlA4IBYAAAAwAQCdASoBAAEADsD+JaQAA3AAAAAA")
	if err != nil {
		t.Fatal(err)
	}
	read := func(name string, data []byte) ToolOutcome {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
		args, _ := json.Marshal(map[string]any{"path": name, "start_line": 1, "end_line": 1})
		return box.Execute(t.Context(), ToolCall{Function: ToolFunction{Name: "read_file", Arguments: string(args)}})
	}
	for _, tc := range []struct {
		name, mime string
		data       []byte
	}{
		{"a.png", "image/png", pngData.Bytes()},
		{"b.JPG", "image/jpeg", jpegData.Bytes()},
		{"c.jpeg", "image/jpeg", jpegData.Bytes()},
		{"d.WebP", "image/webp", webp},
		{"renamed.png", "image/jpeg", jpegData.Bytes()},
		{"texture", "image/png", pngData.Bytes()},
	} {
		got := read(tc.name, tc.data)
		if got.IsError || got.Output != "" || got.image == nil || !got.image.Valid() || got.image.MIME != tc.mime || !bytes.Equal(got.image.Data, tc.data) {
			t.Fatalf("bad preview %s: %q", tc.name, got.Output)
		}
	}
	for _, data := range [][]byte{[]byte("no image"), pngData.Bytes()[:40]} {
		if got := read("bad.png", data); !got.IsError || got.image != nil || strings.Contains(got.Output, "Showing lines") {
			t.Fatal("invalid image treated as text")
		}
	}
	if got := read("notes.txt", []byte("line one\nline two")); got.IsError || got.image != nil || !strings.Contains(got.Output, "1: line one") || strings.Contains(got.Output, "line two") {
		t.Fatal("text range changed")
	}
}

func TestNativeImageLimit(t *testing.T) {
	var data bytes.Buffer
	src := image.NewRGBA(image.Rect(0, 0, 4096, 128))
	if err := png.Encode(&data, src); err != nil {
		t.Fatal(err)
	}
	im, err := nativePreview(data.Bytes())
	if err != nil || !im.Valid() {
		t.Fatal(err)
	}
	pic, err := png.Decode(bytes.NewReader(im.Data))
	if err != nil || pic.Bounds().Dx() != 2048 || pic.Bounds().Dy() != 64 {
		t.Fatal("wrong preview dimensions")
	}
	if _, _, _, a := pic.At(0, 0).RGBA(); a != 0 {
		t.Fatal("lost transparency")
	}
	im.MIME = "image/jpeg"
	if im.Valid() {
		t.Fatal("wrong MIME accepted")
	}
	data.Reset()
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 16385, 1))); err != nil {
		t.Fatal(err)
	}
	if _, err := nativePreview(data.Bytes()); err == nil {
		t.Fatal("dimension limit")
	}
	path := filepath.Join(t.TempDir(), "huge.jpeg")
	if err := os.WriteFile(path, []byte{0xff, 0xd8, 0xff}, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, nativeImageSource+1); err != nil {
		t.Fatal(err)
	}
	if _, _, err := readNativeFile(path); err == nil || !strings.Contains(err.Error(), "16.777216 MB") {
		t.Fatal("source byte limit")
	}
}

func TestNativeImageByteBudget(t *testing.T) {
	// A small but incompressible translucent image hits the byte cap first.
	src := image.NewNRGBA(image.Rect(0, 0, 640, 480))
	rng := rand.NewChaCha8([32]byte{})
	if _, err := rng.Read(src.Pix); err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	if err := png.Encode(&data, src); err != nil || data.Len() <= nativeImageBytes {
		t.Fatal("bad fixture", err)
	}
	im, err := nativePreview(data.Bytes())
	if err != nil || !im.Valid() || im.MIME != "image/png" {
		t.Fatal("over-budget preview", err)
	}
}

func TestNativeImageOlderAgent(t *testing.T) {
	dir := t.TempDir()
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.png"), data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q NativeExchange
		if json.NewDecoder(r.Body).Decode(&q) != nil {
			t.Error("bad request")
			return
		}
		switch {
		case q.Stop:
			json.NewEncoder(w).Encode(NativeReply{})
		case q.Sequence == 1:
			json.NewEncoder(w).Encode(NativeReply{Sequence: 1, Call: &ToolCall{ID: "read", Function: ToolFunction{Name: "read_file", Arguments: `{"path":"a.png"}`}}})
		default:
			if q.Image != nil || !q.Failed || !strings.Contains(q.Output, "Update Kotel") || q.ResultID != "read" {
				t.Error("unsafe fallback")
			}
			json.NewEncoder(w).Encode(NativeReply{Sequence: 2, Final: "done"})
		}
	}))
	defer srv.Close()
	j, err := OpenJournal(filepath.Join(t.TempDir(), "test.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	opts := RunOptions{OwnerChat: true, InitialUser: "inspect", Workspace: dir, Snapshot: TaskSnapshot{Endpoint: EndpointConfig{BaseURL: srv.URL, APIKey: "private"}}}
	result, err := runNativeWorkspace(t.Context(), opts, j, nil, "inspect", "model", func(Event) {})
	if err != nil || !result.Completed || result.Steps != 1 {
		t.Fatal(err, result)
	}
}
