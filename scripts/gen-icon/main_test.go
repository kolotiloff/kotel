package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	stddraw "image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The committed resource files are what this program writes now. The PNG
// encoder's bytes change between Go versions, so the embedded PNG is checked
// by its pixels and the rest of the file byte for byte.
func TestSysoUpToDate(t *testing.T) {
	defer func() { encodedPNG = nil }()
	for _, f := range []struct {
		name               string
		machine, relocType uint16
	}{{"rsrc_windows_amd64.syso", 0x8664, 0x0003}, {"rsrc_windows_arm64.syso", 0xAA64, 0x0002}} {
		committed, err := os.ReadFile(filepath.Join("..", "..", "cmd", "messenger", f.name))
		if err != nil {
			t.Fatal(err)
		}
		start := bytes.Index(committed, []byte("\x89PNG\r\n\x1a\n"))
		end := bytes.Index(committed, []byte("IEND"))
		if start < 0 || end < start {
			t.Fatalf("%s has no PNG", f.name)
		}
		embedded := committed[start : end+8]
		decoded, err := png.Decode(bytes.NewReader(embedded))
		if err != nil {
			t.Fatalf("%s: %v", f.name, err)
		}
		want := draw(256)
		got := image.NewNRGBA(want.Bounds())
		stddraw.Draw(got, got.Bounds(), decoded, image.Point{}, stddraw.Src)
		if !bytes.Equal(got.Pix, want.Pix) {
			t.Fatalf("%s: the PNG is stale; run go run ./scripts/gen-icon cmd/messenger", f.name)
		}
		encodedPNG = embedded
		if !bytes.Equal(committed, syso(f.machine, f.relocType)) {
			t.Fatalf("%s is stale; run go run ./scripts/gen-icon cmd/messenger", f.name)
		}
	}
}

// Every data entry points at its image: the first icon is the 256 px PNG,
// the group lists all sizes.
func TestResourceDirectory(t *testing.T) {
	section, relocs := resources()
	if len(relocs) != len(iconSizes)+2 {
		t.Fatalf("%d relocations", len(relocs))
	}
	first := binary.LittleEndian.Uint32(section[relocs[0]:])
	if !bytes.HasPrefix(section[first:], []byte("\x89PNG")) {
		t.Fatal("first icon is not the PNG")
	}
	group := binary.LittleEndian.Uint32(section[relocs[len(iconSizes)]:])
	if n := binary.LittleEndian.Uint16(section[group+4:]); int(n) != len(iconSizes) {
		t.Fatalf("group lists %d images", n)
	}
	version := binary.LittleEndian.Uint32(section[relocs[len(iconSizes)+1]:])
	if !bytes.Contains(section[version:], utf16Bytes("FileDescription")) || !bytes.Contains(section[version:], utf16Bytes("Kotel")) {
		t.Fatal("Windows file description is missing")
	}
	small := binary.LittleEndian.Uint32(section[relocs[len(iconSizes)-1]:])
	if h := binary.LittleEndian.Uint32(section[small+8:]); h != 32 {
		t.Fatalf("16 px bitmap height %d", h)
	}
}

// Linux installs this SVG in hicolor. It must contain the very same tile as
// the large Windows icon, including the transparent pixels in each corner.
func TestLinuxIcon(t *testing.T) {
	svg, err := os.ReadFile("../../internal/localui/assets/icon.svg")
	if err != nil {
		t.Fatal(err)
	}
	_, payload, ok := strings.Cut(string(svg), "data:image/png;base64,")
	if !ok {
		t.Fatal("missing Linux icon image")
	}
	payload, _, _ = strings.Cut(payload, `"`)
	img, err := png.Decode(base64.NewDecoder(base64.StdEncoding, strings.NewReader(payload)))
	if err != nil {
		t.Fatal(err)
	}
	want := draw(256)
	got := image.NewNRGBA(img.Bounds())
	stddraw.Draw(got, got.Bounds(), img, image.Point{}, stddraw.Src)
	if got.Bounds() != want.Bounds() || !bytes.Equal(got.Pix, want.Pix) {
		t.Fatal("stale Linux artwork, regenerate both platforms with gen-icon")
	}
}

func TestDesktopIconEdges(t *testing.T) {
	for _, n := range iconSizes {
		img := draw(n)
		for _, p := range []image.Point{{0, 0}, {n - 1, 0}, {0, n - 1}, {n - 1, n - 1}} {
			if img.NRGBAAt(p.X, p.Y).A != 0 {
				t.Errorf("%d px: opaque corner at %v", n, p)
			}
		}
		for _, p := range []image.Point{{0, n / 2}, {n - 1, n / 2}, {n / 2, 0}, {n / 2, n - 1}} {
			if img.NRGBAAt(p.X, p.Y).A < 128 {
				t.Errorf("%d px: empty margin at %v", n, p)
			}
		}
		if n == 256 {
			continue
		}
		dib := iconImage(n)
		mask := dib[40+n*n*4:]
		stride := (n + 31) / 32 * 4
		for i := 0; i < n*n; i++ {
			x, y := i%n, i/n
			transparent := mask[y*stride+x/8]&(0x80>>(x%8)) != 0
			if transparent != (dib[40+i*4+3] == 0) {
				t.Fatalf("%d px: mask and alpha disagree at bitmap pixel %d", n, i)
			}
		}
	}
}
