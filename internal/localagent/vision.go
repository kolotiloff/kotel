package localagent

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"strings"
)

// Only the transport sees the attachment. Do not copy it into the chat journal,
// tool arguments, or context summarization requests.
func chatPayload(req ChatRequest) ([]byte, error) {
	if len(req.Images) == 0 {
		return json.Marshal(req)
	}
	messages := make([]any, len(req.Messages))
	attached := false
	for i, m := range req.Messages {
		messages[i] = m
		if !attached && m.Role == "user" {
			parts := []any{map[string]string{"type": "text", "text": m.Content}}
			for index, photo := range req.Images {
				if index > 0 {
					parts = append(parts, map[string]string{"type": "text", "text": "\n"})
				}
				url := "data:" + http.DetectContentType(photo) + ";base64," + base64.StdEncoding.EncodeToString(photo)
				parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]string{"url": url}})
			}
			messages[i] = map[string]any{"role": m.Role, "content": parts}
			attached = true
		}
	}
	if !attached {
		return nil, errors.New("отсутствует вопрос к изображению")
	}
	type wire ChatRequest
	return json.Marshal(struct {
		wire
		Messages []any `json:"messages"`
	}{wire(req), messages})
}

// A server can accept an image_url part but silently drop it. Verify the path
// once per local participant with an unscored, random four-color sequence.
func CheckVision(ctx context.Context, c LLMClient, model string) bool {
	var order [4]byte
	if _, err := rand.Read(order[:]); err != nil {
		return false
	}
	colors := []color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {255, 255, 0, 255}}
	picture := image.NewRGBA(image.Rect(0, 0, 384, 96))
	var expected string
	for n, v := range order {
		k := int(v % 4)
		expected += string("RGBY"[k])
		for y := 0; y < 96; y++ {
			for x := 96 * n; x < 96*n+96; x++ {
				if x%96 != 0 {
					picture.SetRGBA(x, y, colors[k])
				}
			}
		}
	}
	var buf bytes.Buffer
	if png.Encode(&buf, picture) != nil {
		return false
	}
	result, err := c.StreamChat(ctx, ChatRequest{Model: model, Images: [][]byte{buf.Bytes()}, Messages: []Message{{Role: "user", Content: "Read the four squares from left to right. Reply with four letters only. Use R for red, G for green, B for blue, Y for yellow. Repeats are allowed."}}}, StreamCallbacks{})
	return err == nil && strings.Join(strings.Fields(strings.ToUpper(result.Text)), "") == expected
}
