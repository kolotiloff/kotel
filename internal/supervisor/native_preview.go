package supervisor

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"sync"

	"golang.org/x/image/draw"
)

// Larger MCP responses can be replaced by a file reference on the CLI
// computer. Keep previews inline and zoom from the original in memory.
const inlinePictureBytes = 3000

type nativeImagePreview struct {
	mu     sync.Mutex
	id     string
	source image.Image
}

func previewTool() map[string]any {
	coordinate := map[string]any{"type": "integer", "minimum": 0, "maximum": 2047}
	size := map[string]any{"type": "integer", "minimum": 1, "maximum": 2048}
	return map[string]any{
		"name":        "inspect_image",
		"description": "Open the project picture with read_file first, or fetch a chat attachment with project_chat(action=images) when available. If the preview returns an image_id, pass that ID and an in-bounds rectangle in original pixels to zoom.",
		"inputSchema": map[string]any{"type": "object", "additionalProperties": false,
			"required":   []string{"image_id", "x", "y", "width", "height"},
			"properties": map[string]any{"image_id": map[string]string{"type": "string"}, "x": coordinate, "y": coordinate, "width": size, "height": size}},
	}
}

func previewError() ([]map[string]any, bool) {
	return []map[string]any{{"type": "text", "text": "Image unavailable or invalid region. Reopen the picture with read_file(path) or its chat message with project_chat(action=images, seq, index). Use the latest returned image_id and a rectangle inside the displayed dimensions."}}, true
}

func (p *nativeImagePreview) open(data []byte) ([]map[string]any, bool) {
	source, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return previewError()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.source, p.id = source, apiID()
	return p.render(source.Bounds())
}

func (p *nativeImagePreview) inspect(args json.RawMessage) map[string]any {
	var q struct {
		ID                  string `json:"image_id"`
		X, Y, Width, Height int
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	content, failed := previewError()
	if json.Unmarshal(args, &q) == nil && p.source != nil && p.id == q.ID {
		bounds := p.source.Bounds()
		if q.X >= 0 && q.Y >= 0 && q.Width > 0 && q.Height > 0 && q.Width <= bounds.Dx()-q.X && q.Height <= bounds.Dy()-q.Y {
			content, failed = p.render(image.Rect(q.X, q.Y, q.X+q.Width, q.Y+q.Height))
		}
	}
	return map[string]any{"content": content, "isError": failed}
}

func (p *nativeImagePreview) render(region image.Rectangle) ([]map[string]any, bool) {
	width, height := region.Dx(), region.Dy()
	long := max(width, height)
	for side := min(long, 1024); side > 0; side = side * 3 / 4 {
		dst := image.NewRGBA(image.Rect(0, 0, max(1, width*side/long), max(1, height*side/long)))
		draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), p.source, region, draw.Over, nil)
		var data bytes.Buffer
		if jpeg.Encode(&data, dst, &jpeg.Options{Quality: 80}) != nil {
			return previewError()
		}
		if data.Len() <= inlinePictureBytes {
			bounds := p.source.Bounds()
			hint := fmt.Sprintf("Original %dx%d. For details call inspect_image with image_id %s and a rectangle in original pixels.", bounds.Dx(), bounds.Dy(), p.id)
			return []map[string]any{{"type": "image", "mimeType": "image/jpeg", "data": data.Bytes()}, {"type": "text", "text": hint}}, false
		}
	}
	return previewError()
}
