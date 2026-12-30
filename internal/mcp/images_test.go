package mcp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

// T-175: the worker names a picture with its report; the coordinator sees
// it as an image.
func TestWorkerPictureReachesTheCoordinatorAsAnImage(t *testing.T) {
	testCoordinatorPictures(t, false)
}

func TestWorkerPicturesBoundedRPC(t *testing.T) {
	testCoordinatorPictures(t, true)
}

func testCoordinatorPictures(t *testing.T, large bool) {
	st := newCoordinatorStore(t)
	c := startCoordinator(t, st, "Game")
	c.send(0, "initialize", map[string]any{"protocolVersion": "2025-06-18"})
	c.expect(0, 2*time.Second)
	var started struct {
		TaskID string `json:"task_id"`
	}
	if text, ok := c.tool("start_task", map[string]any{"op_id": "o1", "agent": "claude", "text": "draw"}, &started); !ok {
		t.Fatal(text)
	}
	runs, err := st.NextTaskRunIntents(10)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs %v %v", runs, err)
	}
	run := runs[0]
	r, _ := st.TaskRun(run)
	if _, _, err := st.BeginTaskRun(run, "res"); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordTaskRunProcess(run, platform.Observation{PID: 9, PGID: 9, StartToken: "s", BootID: "b"}); err != nil {
		t.Fatal(err)
	}
	tk, _ := st.TaskByID(started.TaskID)
	if err := st.BindTaskSession(run, tk.SessionID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ReadTask(run, r.Receipt, false); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tk.Folder, "shots"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tk.Folder, "shots", "level.png"), buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tk.Folder, "notes.txt"), []byte("not a picture"), 0o600); err != nil {
		t.Fatal(err)
	}
	var tools taskToolSession
	bad := tools.call(st, run, r.Receipt, map[string]any{"name": "report", "arguments": map[string]any{"text": "done", "images": []any{"notes.txt"}}})
	if bad["isError"] != true {
		t.Fatalf("a text file was taken as a picture: %v", bad)
	}
	paths := []any{"shots/level.png"}
	if large {
		buf.Reset()
		encoder := png.Encoder{CompressionLevel: png.NoCompression}
		if err := encoder.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 1536, 768))); err != nil {
			t.Fatal(err)
		}
		if buf.Len() < 4500<<10 || buf.Len() > core.MaxTaskImage {
			t.Fatal("expected a 4.5 MiB PNG")
		}
		paths = nil
		for _, name := range []string{"a.png", "b.png", "c.png", "d.png"} {
			if err := os.WriteFile(filepath.Join(tk.Folder, name), buf.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			paths = append(paths, name)
		}
	}
	report := strings.Repeat("ф", coordinatorMessageText+1)
	good := tools.call(st, run, r.Receipt, map[string]any{"name": "report", "arguments": map[string]any{"text": report, "images": paths}})
	if good["isError"] != false {
		t.Fatalf("report with a picture refused: %v", good)
	}
	if _, err := st.FinishTaskRun(run, core.RunEvidence{ExitObserved: true, GroupEmpty: true, ProviderOK: true}); err != nil {
		t.Fatal(err)
	}
	c.next++
	c.send(c.next, "tools/call", map[string]any{"name": "task_images", "arguments": map[string]any{"task_id": started.TaskID}})
	resp, _ := c.expect(c.next, 60*time.Second)
	content, _ := resp["result"].(map[string]any)["content"].([]any)
	if len(content) < 2 {
		t.Fatalf("no image in %v", resp)
	}
	text, _ := content[0].(map[string]any)["text"].(string)
	img, _ := content[1].(map[string]any)
	data, _ := base64.StdEncoding.DecodeString(img["data"].(string))
	if large {
		raw, _ := json.Marshal(resp)
		if len(raw) >= 1<<20 {
			t.Fatalf("oversized MCP response: %d", len(raw))
		}
		n := 0
		for _, part := range content {
			item := part.(map[string]any)
			if item["type"] != "image" {
				continue
			}
			n++
			body, err := base64.StdEncoding.DecodeString(item["data"].(string))
			if err != nil || len(body) > 180<<10 || item["mimeType"] != "image/jpeg" {
				t.Fatal("invalid preview")
			}
			cfg, _, err := image.DecodeConfig(bytes.NewReader(body))
			if err != nil || cfg.Width != 1280 || cfg.Height != 640 {
				t.Fatal("incorrect dimensions")
			}
		}
		if n != 4 {
			t.Fatalf("received %d previews", n)
		}
		t.Logf("4 x %d bytes -> %d byte RPC response", buf.Len(), len(raw))
		c.next++
		c.send(c.next, "tools/call", map[string]any{"name": "task_images", "arguments": map[string]any{"task_id": started.TaskID, "index": 3}})
		single, _ := c.expect(c.next, 30*time.Second)
		parts := single["result"].(map[string]any)["content"].([]any)
		if len(parts) < 2 || !strings.Contains(parts[0].(map[string]any)["text"].(string), `"preview_indices":[3]`) || parts[1].(map[string]any)["type"] != "image" {
			t.Fatal("single preview missing")
		}
		if _, ok := c.tool("task_images", map[string]any{"task_id": started.TaskID, "index": 0}, nil); ok {
			t.Fatal("accepted invalid index")
		}
		if _, ok := c.tool("tasks", map[string]any{}, nil); !ok {
			t.Fatal("MCP connection lost")
		}
		originals, err := st.TaskImages(started.TaskID, 4)
		if err != nil || len(originals) != 4 || originals[0].Size != buf.Len() {
			t.Fatal("changed stored originals")
		}
		return
	}
	if img["type"] != "image" || img["mimeType"] != "image/png" || !bytes.Equal(data, buf.Bytes()) || !strings.Contains(text, "level.png") {
		t.Fatalf("image %v %q", img["mimeType"], text)
	}
	var history struct {
		Messages []coordinatorMessage `json:"messages"`
	}
	if raw, ok := c.tool("task_messages", map[string]any{"task_id": started.TaskID, "last": 1}, &history); !ok || len(history.Messages) != 1 {
		t.Fatalf("read history: %s", raw)
	}
	msg := history.Messages[0]
	if msg.Kind != "report" || msg.Text != strings.Repeat("ф", coordinatorMessageText-1)+"…" || msg.PictureCount != 1 || len(msg.Pictures) != 1 || msg.Pictures[0].Name != "level.png" || msg.Pictures[0].ID == "" {
		t.Fatal("clipped report lost its picture metadata")
	}
	c.next++
	c.send(c.next, "tools/call", map[string]any{"name": "task_images", "arguments": map[string]any{"task_id": started.TaskID, "image_id": msg.Pictures[0].ID}})
	selected, _ := c.expect(c.next, 5*time.Second)
	parts := selected["result"].(map[string]any)["content"].([]any)
	if len(parts) != 2 || parts[1].(map[string]any)["data"] != img["data"] {
		t.Fatal("the selected picture differs from the original preview")
	}
	for _, args := range []map[string]any{
		{"task_id": started.TaskID, "image_id": msg.Pictures[0].ID, "index": 1},
		{"task_id": started.TaskID, "image_id": "unavailable"},
		{"task_id": started.TaskID, "image_id": ""},
	} {
		if _, ok := c.tool("task_images", args, nil); ok {
			t.Fatalf("accepted invalid picture selector: %v", args)
		}
	}
}
