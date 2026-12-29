package broker

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"slices"

	_ "golang.org/x/image/webp"
)

type ChatImage struct {
	MIME string `json:"mimeType"`
	Data []byte `json:"data"`
}

func EqualChatImages(a, b []ChatImage) bool {
	return slices.EqualFunc(a, b, func(x, y ChatImage) bool { return x.MIME == y.MIME && bytes.Equal(x.Data, y.Data) })
}

// Keep the entire post under MaxMessageBody, including base64 and escaped text.
func validChatImages(images []ChatImage) bool {
	if len(images) > 4 {
		return false
	}
	remaining := 112 << 10
	for _, p := range images {
		remaining -= len(p.Data)
		if remaining < 0 || (p.MIME != "image/jpeg" && p.MIME != "image/png" && p.MIME != "image/webp") {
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
