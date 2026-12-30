package broker

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"image"
	"image/jpeg"
	_ "image/png"
	"slices"
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const MaxChatAttachmentBytes = 112 << 10

type ChatImage struct {
	MIME string `json:"mimeType"`
	Data []byte `json:"data"`
	Name string `json:"name,omitempty"`
}

func EqualChatImages(a, b []ChatImage) bool {
	return slices.EqualFunc(a, b, func(x, y ChatImage) bool { return x.MIME == y.MIME && x.Name == y.Name && bytes.Equal(x.Data, y.Data) })
}

func validChatFileName(name string) bool {
	return validDeviceName(name) && name != "." && name != ".." && !strings.ContainsAny(name, "/\\:")
}

// PrepareChatAttachment keeps ordinary files byte-for-byte and fits a picture
// into the chat's existing transport budget.
func PrepareChatAttachment(name string, data []byte, budget int) (ChatImage, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg" && format != "webp") {
		if !validChatFileName(name) || len(data) > budget {
			return ChatImage{}, errTeam
		}
		return ChatImage{MIME: "application/octet-stream", Data: data, Name: name}, nil
	}
	if cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 32000000 {
		return ChatImage{}, errTeam
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return ChatImage{}, err
	}
	edge := max(cfg.Width, cfg.Height)
	if len(data) <= budget && edge <= 2048 {
		return ChatImage{MIME: "image/" + format, Data: data}, nil
	}
	for side := min(edge, 2048); ; side = side * 3 / 4 {
		dst := image.NewRGBA(image.Rect(0, 0, max(1, cfg.Width*side/edge), max(1, cfg.Height*side/edge)))
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
		var out bytes.Buffer
		if err := jpeg.Encode(&out, dst, &jpeg.Options{Quality: 75}); err != nil {
			return ChatImage{}, err
		}
		if out.Len() <= budget {
			return ChatImage{MIME: "image/jpeg", Data: out.Bytes()}, nil
		}
		if side <= 32 {
			break
		}
	}
	return ChatImage{}, errTeam
}

// Keep the entire post under MaxMessageBody, including base64 and escaped text.
func validChatImages(images []ChatImage) bool {
	if len(images) > 4 {
		return false
	}
	remaining := MaxChatAttachmentBytes
	for _, p := range images {
		remaining -= len(p.Data)
		if remaining < 0 {
			return false
		}
		if p.Name != "" {
			if p.MIME != "application/octet-stream" || !validChatFileName(p.Name) {
				return false
			}
			continue
		}
		if p.MIME != "image/jpeg" && p.MIME != "image/png" && p.MIME != "image/webp" {
			return false
		}
		cfg, format, err := image.DecodeConfig(bytes.NewReader(p.Data))
		if err != nil || p.MIME != "image/"+format || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 2048 || cfg.Height > 2048 {
			return false
		}
		if _, _, err = image.Decode(bytes.NewReader(p.Data)); err != nil {
			return false
		}
	}
	return true
}

func storeChatImages(tx *sql.Tx, seq int64, images []ChatImage) error {
	if len(images) == 0 {
		return nil
	}
	raw, err := json.Marshal(images)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT INTO chat_images(seq,n,data) VALUES(?,?,?)", seq, len(images), raw)
	return err
}

// Only call after checking membership, including the coordinator binding.
func readChatImages(tx *sql.Tx, room string, since, seq int64) ([]ChatImage, error) {
	var raw []byte
	if err := tx.QueryRow("SELECT i.data FROM chat_images i JOIN chat_posts p ON p.seq=i.seq WHERE i.n>0 AND p.room=? AND p.seq>? AND p.seq=?", room, since, seq).Scan(&raw); err != nil {
		return nil, err
	}
	var images []ChatImage
	err := json.Unmarshal(raw, &images)
	return images, err
}
