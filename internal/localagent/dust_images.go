package localagent

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	"image/png"
	"math"

	"golang.org/x/image/draw"
)

// Photo inputs use a separate content part per view. Limit decoded memory
// independently of the size of the compressed task attachments.
func dustImages(files [][]byte) ([][]byte, error) {
	if len(files) > 4 {
		return nil, errors.New("Для Dust можно прикрепить до четырёх фотографий")
	}
	images := make([][]byte, 0, len(files))
	for _, data := range files {
		photo, err := dustPhoto(data)
		if err != nil {
			return nil, err
		}
		images = append(images, photo)
	}
	return images, nil
}

func dustPhoto(data []byte) ([]byte, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	invalid := errors.New("Для Dust нужны фотографии JPEG или PNG")
	if err != nil || (format != "png" && format != "jpeg") {
		return nil, invalid
	}
	w, h := cfg.Width, cfg.Height
	if w < 1 || h < 1 || w > 16384 || h > 16384 || w*h > 16<<20 {
		return nil, errors.New("Слишком большое изображение для Dust")
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, invalid
	}
	// Dust v1 expects sides on a 32-pixel grid and at most 512² pixels.
	width := max(1, int(math.RoundToEven(float64(w)/32)))
	height := max(1, int(math.RoundToEven(float64(h)/32)))
	if width*height > 256 {
		scale := math.Sqrt(256 / float64(w*h))
		width = min(256, max(1, int(float64(w)*scale)))
		height = min(256/width, max(1, int(float64(h)*scale)))
	}
	width *= 32
	height *= 32
	if format == "jpeg" && w == width && h == height {
		return data, nil
	}
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
