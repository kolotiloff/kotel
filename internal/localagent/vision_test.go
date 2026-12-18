package localagent

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"strings"
	"testing"
)

type visionReader struct {
	LLMClient
	ignore bool
}

func (v visionReader) StreamChat(_ context.Context, in ChatRequest, _ StreamCallbacks) (ChatResult, error) {
	im, err := png.Decode(bytes.NewReader(in.Images[0]))
	if err != nil {
		return ChatResult{}, err
	}
	if v.ignore {
		return ChatResult{Text: "no picture"}, nil
	}
	var text string
	for i := 0; i < 4; i++ {
		r, g, b, _ := im.At(i*96+48, 48).RGBA()
		switch {
		case r > 0 && g > 0:
			text += "Y"
		case b > 0:
			text += "B"
		case r > 0:
			text += "R"
		case g > 0:
			text += "G"
		}
	}
	return ChatResult{Text: text}, nil
}

func TestBenchmarkVisionTransport(t *testing.T) {
	req := ChatRequest{Model: "model", Messages: []Message{{Role: "system", Content: "policy"}, {Role: "user", Content: "question"}, {Role: "assistant", Content: "answer"}}}
	normal, err := chatPayload(req)
	if err != nil {
		t.Fatal(err)
	}
	req.Images = [][]byte{[]byte("\x89PNG\r\n\x1a\n")}
	journal, err := json.Marshal(req)
	if err != nil || !bytes.Equal(normal, journal) {
		t.Fatal("image went into text history")
	}
	wire, err := chatPayload(req)
	if err != nil || !json.Valid(wire) || bytes.Count(wire, []byte("data:image/png;base64,")) != 1 || !strings.Contains(string(wire), `"text":"question"`) || !strings.Contains(string(wire), `"content":"policy"`) {
		t.Fatal(string(wire), err)
	}
	req.Messages = req.Messages[:1]
	if _, err := chatPayload(req); err == nil {
		t.Fatal("missing question")
	}
	for _, ignore := range []bool{false, true} {
		if CheckVision(context.Background(), visionReader{ignore: ignore}, "model") == ignore {
			t.Fatal("vision probe result", ignore)
		}
	}
}
