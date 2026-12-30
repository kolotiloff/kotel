package localagent

import (
	"bufio"
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/kolotiloff/agent-messenger/internal/datasize"
)

const (
	nativeImageSource = 16 << 20
	nativeImagePixels = 16 << 20
	nativeImageEdge   = 2048
	// The model proxy and MCP relay both have an 8 MiB limit. Leave room
	// for JSON framing and base64 at both stages of the paired exchange.
	nativeImageBytes = 1 << 20
)

// NativeImage stays separate from text, command events and task history.
// encoding/json handles base64 on each side of the transport.
type NativeImage struct {
	MIME string `json:"mimeType"`
	Data []byte `json:"data"`
}

func NativeImagePath(path string) bool {
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(path))) {
	case ".jpg", ".jpeg", ".png", ".webp":
		return true
	}
	return false
}

func imageMIME(mime string) bool {
	return mime == "image/jpeg" || mime == "image/png" || mime == "image/webp"
}

func isNativeImage(name string, header []byte) bool {
	return NativeImagePath(name) || imageMIME(http.DetectContentType(header))
}

// Valid checks the negotiated wire bounds without decoding the pixels again.
func (im *NativeImage) Valid() bool {
	if len(im.Data) > nativeImageBytes || !imageMIME(im.MIME) {
		return false
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(im.Data))
	return err == nil && im.MIME == "image/"+format && cfg.Width > 0 && cfg.Height > 0 && max(cfg.Width, cfg.Height) <= nativeImageEdge
}

// The caller has already checked the path with the normal read_file policy.
// Use the same handle for detection and reading, including extensionless files.
func readNativeFile(target string) ([]byte, *NativeImage, error) {
	f, err := os.Open(target)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	header, _ := r.Peek(16)
	if !isNativeImage(target, header) {
		data, err := io.ReadAll(r)
		return data, nil, err
	}
	if info, e := f.Stat(); e == nil && info.Size() > nativeImageSource {
		return nil, nil, errNativeImageSize
	}
	data, err := io.ReadAll(io.LimitReader(r, nativeImageSource+1))
	if err != nil {
		return nil, nil, err
	}
	im, err := nativePreview(data)
	return nil, im, err
}

var errNativeImageSize = errors.New("image exceeds " + datasize.MB(nativeImageSource) + ". Use a smaller copy")

func nativePreview(data []byte) (*NativeImage, error) {
	if len(data) > nativeImageSource {
		return nil, errNativeImageSize
	}
	invalid := errors.New("invalid or unsupported image. Use a static PNG, JPEG or WebP")
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || !imageMIME("image/"+format) {
		return nil, invalid
	}
	w, h := cfg.Width, cfg.Height
	if w < 1 || h < 1 || max(w, h) > 16384 || w*h > nativeImagePixels {
		return nil, errors.New("image dimensions exceed 16384 per side or 16777216 pixels. Use a smaller copy")
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, invalid
	}
	if max(w, h) <= nativeImageEdge && len(data) <= nativeImageBytes {
		return &NativeImage{MIME: "image/" + format, Data: data}, nil
	}
	// Preserve transparency and legible text in textures and screenshots.
	// Prefer JPEG for photos or when an opaque PNG exceeds the byte limit.
	for edge := min(max(w, h), nativeImageEdge); edge > 0; edge /= 2 {
		width, height := max(1, w*edge/max(w, h)), max(1, h*edge/max(w, h))
		dst := image.NewRGBA(image.Rect(0, 0, width, height))
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
		var buf bytes.Buffer
		if format != "jpeg" {
			enc := png.Encoder{CompressionLevel: png.BestSpeed}
			if err := enc.Encode(&buf, dst); err != nil {
				return nil, err
			}
			if buf.Len() <= nativeImageBytes {
				return &NativeImage{MIME: "image/png", Data: buf.Bytes()}, nil
			}
			if !dst.Opaque() {
				continue
			}
			buf.Reset()
		}
		if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 85}); err != nil {
			return nil, err
		}
		if buf.Len() <= nativeImageBytes {
			return &NativeImage{MIME: "image/jpeg", Data: buf.Bytes()}, nil
		}
	}
	return nil, errors.New("cannot fit image preview in " + datasize.MB(nativeImageBytes))
}
