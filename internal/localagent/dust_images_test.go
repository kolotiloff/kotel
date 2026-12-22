package localagent

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type dustPhotoSink struct {
	fakeSink
	files [][]byte
}

func (s *dustPhotoSink) ReadGenerationInput() (string, [][]byte, error) {
	return `{"task":"private metadata"}`, s.files, nil
}

func dustFixture(t *testing.T, w, h int, red uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{red, 0, 0, 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestDustPhotoWire(t *testing.T) {
	for n := 1; n <= 4; n++ {
		s := &dustPhotoSink{}
		for i := 0; i < n; i++ {
			s.files = append(s.files, dustFixture(t, 32, 32, uint8(i+1)))
		}
		c := &scriptedClient{turns: []ChatResult{{Text: "import sand3d"}}}
		path := filepath.Join(t.TempDir(), "journal")
		opts := RunOptions{Client: c, Snapshot: NewTaskSnapshot(AgentConfig{}, EndpointConfig{Model: dustTestID}), Sink: s, JournalPath: path}
		r, err := Run(t.Context(), opts)
		if err != nil || !r.Completed || len(c.calls) != 1 || r.FinalText != s.reported {
			t.Fatalf("photos %d: %+v, %v", n, r, err)
		}
		wire, err := chatPayload(c.calls[0])
		if err != nil {
			t.Fatal(err)
		}
		var payload struct {
			Messages []struct{ Content json.RawMessage }
			Tools    json.RawMessage
		}
		if err := json.Unmarshal(wire, &payload); err != nil || len(payload.Messages) != 2 || payload.Tools != nil || bytes.Contains(wire, []byte("private")) {
			t.Fatal("unexpected wire", err)
		}
		var parts []struct {
			Type, Text string
			Image      struct{ URL string } `json:"image_url"`
		}
		if err := json.Unmarshal(payload.Messages[1].Content, &parts); err != nil || len(parts) != 2*n {
			t.Fatal("wrong number of parts", err)
		}
		for i := 0; i < n; i++ {
			sep := "\n"
			if i == 0 {
				sep = `{"task":"generate","lang":"sand3d","version":"1.x.x","form":"parts","joints":false}` + "\n\n"
			}
			if parts[2*i].Type != "text" || parts[2*i].Text != sep || parts[2*i+1].Type != "image_url" {
				t.Fatal("unexpected sequence of parts")
			}
			data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(parts[2*i+1].Image.URL, "data:image/png;base64,"))
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if red, _, _, _ := img.At(0, 0).RGBA(); red != uint32(i+1)*257 {
				t.Fatal("wrong image order")
			}
			if r, g, b, a := img.At(31, 31).RGBA(); r != 65535 || g != r || b != r || a != r {
				t.Fatal("transparent pixels should be white")
			}
		}
		journal, err := os.ReadFile(path)
		if err != nil || bytes.Contains(journal, []byte("base64")) || bytes.Contains(journal, []byte("private")) || bytes.Contains(journal, []byte("iVBOR")) {
			t.Fatal("journal leaked input", err)
		}
	}
}

func TestDustComposerJPEG(t *testing.T) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 608, 416)), nil); err != nil {
		t.Fatal(err)
	}
	photo, err := dustPhoto(buf.Bytes())
	if err != nil || !bytes.Equal(photo, buf.Bytes()) {
		t.Fatalf("prepared JPEG should pass through without a second encoding: %v", err)
	}
	req := dustRequest(dustTestID, "")
	req.Images = [][]byte{photo}
	wire, err := chatPayload(req)
	if err != nil || !bytes.Contains(wire, []byte("data:image/jpeg;base64,")) {
		t.Fatalf("missing JPEG content part: %v", err)
	}
}

func TestDustPhotoLimits(t *testing.T) {
	for _, size := range [][2]int{{997, 791}, {1, 1100}, {500, 530}, {103, 99}} {
		b, err := dustPhoto(dustFixture(t, size[0], size[1], 1))
		if err != nil {
			t.Fatal(err)
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
		if err != nil || cfg.Width%32 != 0 || cfg.Height%32 != 0 || cfg.Width*cfg.Height > 512*512 {
			t.Fatalf("bad shape %+v %v", cfg, err)
		}
	}
	f := dustFixture(t, 32, 32, 1)
	for _, files := range [][][]byte{{f, f, f, f, f}, {f, []byte("not a photo")}, {f[:30]}} {
		c := &scriptedClient{}
		opts := RunOptions{Client: c, Snapshot: NewTaskSnapshot(AgentConfig{}, EndpointConfig{Model: dustTestID}), Sink: &dustPhotoSink{files: files}}
		if _, err := Run(t.Context(), opts); err == nil || len(c.calls) > 0 {
			t.Fatal("invalid photos must not cause inference")
		}
	}
}

func TestDustMissingProjector(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "image input is not supported - hint: provide the mmproj", 500)
	}))
	defer srv.Close()
	opts := RunOptions{Snapshot: NewTaskSnapshot(AgentConfig{}, EndpointConfig{Model: dustTestID, BaseURL: srv.URL}), Sink: &dustPhotoSink{files: [][]byte{dustFixture(t, 32, 32, 1)}}}
	if r, err := Run(t.Context(), opts); err == nil || !strings.Contains(err.Error(), "подключите совместимый mmproj") || r.Completed || r.Steps != 1 {
		t.Fatalf("missing projector %+v %v", r, err)
	}
}

type interruptedDustClient struct {
	scriptedClient
	cancel context.CancelFunc
}

func (c *interruptedDustClient) StreamChat(ctx context.Context, req ChatRequest, cb StreamCallbacks) (ChatResult, error) {
	turn, err := c.scriptedClient.StreamChat(ctx, req, cb)
	c.cancel()
	return turn, err
}

func TestDustInterruptedPhotoTurn(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	c := &interruptedDustClient{cancel: cancel}
	c.turns = []ChatResult{{Text: "partial program", Usage: UsageMetrics{PromptTokens: 75, CompletionTokens: 2}}}
	s := &dustPhotoSink{files: [][]byte{dustFixture(t, 32, 32, 1)}}
	opts := RunOptions{Client: c, Snapshot: NewTaskSnapshot(AgentConfig{}, EndpointConfig{Model: dustTestID}), Sink: s}
	r, err := Run(ctx, opts)
	if err == nil || r.Failure != "cancelled" || r.Completed || r.FinalText != "" || s.reported != "" || len(c.calls) != 1 || r.Usage.CompletionTokens != 2 {
		t.Fatalf("interrupted photo, calls=%d report=%q result=%+v err=%v", len(c.calls), s.reported, r, err)
	}
}

func TestDustOversizedPhoto(t *testing.T) {
	c := &scriptedClient{}
	s := &dustPhotoSink{files: [][]byte{dustFixture(t, 16385, 1, 1)}}
	r, err := Run(t.Context(), RunOptions{Client: c, Snapshot: NewTaskSnapshot(AgentConfig{}, EndpointConfig{Model: dustTestID}), Sink: s})
	if err == nil || !strings.Contains(err.Error(), "Слишком большое") || len(c.calls) != 0 || r.Completed || s.reported != "" {
		t.Fatalf("oversized photo, calls=%d result=%+v err=%v", len(c.calls), r, err)
	}
}
