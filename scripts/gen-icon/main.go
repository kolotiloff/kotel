// Command gen-icon scales the shared Kotel artwork and writes
// it as Windows program resources: cmd/messenger/rsrc_windows_<arch>.syso,
// which the Go linker puts into messenger.exe. Explorer, the taskbar and the
// window then show it. Only the standard library is used; edges are
// smoothed by averaging source pixels.
//
//	go run ./scripts/gen-icon cmd/messenger internal/localui/assets/icon.svg
package main

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"unicode/utf16"
)

// The approved 1024 px master is shared with the Mac package.
//
//go:embed kotel.png
var masterPNG []byte

var master = func() image.Image {
	icon, err := png.Decode(bytes.NewReader(masterPNG))
	if err != nil {
		panic(err)
	}
	return icon
}()

// Average premultiplied samples inside each destination pixel. Transparent
// corners stay transparent on both the Windows taskbar and the Start menu.
func draw(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	// The approved tile spans [100, 924) in the 1024 px master. Desktop
	// shells supply their own spacing around it, even in a 16 px tray.
	source := master.Bounds().Inset(100)
	side := source.Dx()
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			x0, x1 := x*side/size, (x+1)*side/size
			y0, y1 := y*side/size, (y+1)*side/size
			count := uint64((x1 - x0) * (y1 - y0))
			var red, green, blue, alpha uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					r, g, b, a := master.At(source.Min.X+sx, source.Min.Y+sy).RGBA()
					red += uint64(r)
					green += uint64(g)
					blue += uint64(b)
					alpha += uint64(a)
				}
			}
			if alpha != 0 {
				img.SetNRGBA(x, y, color.NRGBA{R: uint8(red * 255 / alpha), G: uint8(green * 255 / alpha), B: uint8(blue * 255 / alpha), A: uint8(alpha / count / 257)})
			}
		}
	}
	return img
}

// iconSizes are the images of the icon; 256 is stored as PNG, the others as
// 32-bit bitmaps, as Windows expects.
var iconSizes = []int{256, 128, 96, 64, 48, 40, 32, 28, 24, 20, 16}

// IconID is the resource ID of the icon group; the window loads it by this
// number (window_windows.go).
const IconID = 1

// encodedPNG, when set, is used as the 256 px PNG. The PNG encoder's output
// differs between Go versions, so the test checks the committed files with
// their own PNG after comparing its pixels.
var encodedPNG []byte

func iconImage(size int) []byte {
	img := draw(size)
	if size == 256 && encodedPNG != nil {
		return encodedPNG
	}
	if size == 256 {
		var buf bytes.Buffer
		_ = png.Encode(&buf, img)
		return buf.Bytes()
	}
	var buf bytes.Buffer
	le := func(v any) { _ = binary.Write(&buf, binary.LittleEndian, v) }
	// BITMAPINFOHEADER; the height counts the colour and the mask rows.
	le(uint32(40))
	le(int32(size))
	le(int32(size * 2))
	le(uint16(1))
	le(uint16(32))
	le(uint32(0))
	le(uint32(size * size * 4))
	le(int32(0))
	le(int32(0))
	le(uint32(0))
	le(uint32(0))
	for y := size - 1; y >= 0; y-- {
		for x := 0; x < size; x++ {
			c := img.NRGBAAt(x, y)
			buf.Write([]byte{c.B, c.G, c.R, c.A})
		}
	}
	// Older shell surfaces may also consult the 1-bit transparency mask.
	// Its rows follow the same bottom-up order, padded to 4 bytes.
	stride := (size + 31) / 32 * 4
	mask := make([]byte, stride*size)
	for row := 0; row < size; row++ {
		for x := 0; x < size; x++ {
			if img.NRGBAAt(x, size-1-row).A == 0 {
				mask[row*stride+x/8] |= 0x80 >> (x % 8)
			}
		}
	}
	buf.Write(mask)
	return buf.Bytes()
}

// resources builds the .rsrc section with the icon group and version information. It returns the section and the offsets of the
// data entries' address fields, which need ADDR32NB relocations.
func resources() ([]byte, []uint32) {
	images := make([][]byte, len(iconSizes))
	for i, size := range iconSizes {
		images[i] = iconImage(size)
	}
	var group bytes.Buffer
	_ = binary.Write(&group, binary.LittleEndian, []uint16{0, 1, uint16(len(images))})
	for i, size := range iconSizes {
		w := byte(size)
		if size == 256 {
			w = 0
		}
		group.Write([]byte{w, w, 0, 0})
		_ = binary.Write(&group, binary.LittleEndian, uint16(1))
		_ = binary.Write(&group, binary.LittleEndian, uint16(32))
		_ = binary.Write(&group, binary.LittleEndian, uint32(len(images[i])))
		_ = binary.Write(&group, binary.LittleEndian, uint16(i+1))
	}
	type leaf struct {
		typ, id uint16
		data    []byte
	}
	var leaves []leaf
	for i, data := range images {
		leaves = append(leaves, leaf{3, uint16(i + 1), data})
	}
	leaves = append(leaves, leaf{14, IconID, group.Bytes()}, leaf{16, 1, versionInfo()})

	const lang = 0x0409
	dirSize := func(entries int) int { return 16 + 8*entries }
	// Layout: root, type directories, name directories (one per leaf),
	// data entries, then the data.
	root := 0
	typeDirs := map[uint16]int{}
	types := []struct {
		id    uint16
		count int
	}{{3, len(images)}, {14, 1}, {16, 1}}
	off := dirSize(len(types))
	for _, typ := range types {
		typeDirs[typ.id] = off
		off += dirSize(typ.count)
	}
	nameDirs := make([]int, len(leaves))
	for i := range leaves {
		nameDirs[i] = off
		off += dirSize(1)
	}
	dataEntries := make([]int, len(leaves))
	for i := range leaves {
		dataEntries[i] = off
		off += 16
	}
	dataAt := make([]int, len(leaves))
	for i, l := range leaves {
		off = (off + 7) &^ 7
		dataAt[i] = off
		off += len(l.data)
	}
	out := make([]byte, (off+7)&^7)
	put16 := func(at int, v uint16) { binary.LittleEndian.PutUint16(out[at:], v) }
	put32 := func(at int, v uint32) { binary.LittleEndian.PutUint32(out[at:], v) }
	dir := func(at, ids int) { put16(at+14, uint16(ids)) }
	entry := func(at, i int, id uint32, target int, sub bool) {
		e := at + 16 + 8*i
		put32(e, id)
		v := uint32(target)
		if sub {
			v |= 0x80000000
		}
		put32(e+4, v)
	}
	dir(root, len(types))
	for i, typ := range types {
		entry(root, i, uint32(typ.id), typeDirs[typ.id], true)
		dir(typeDirs[typ.id], typ.count)
	}
	var relocs []uint32
	index := map[uint16]int{}
	for i, l := range leaves {
		entry(typeDirs[l.typ], index[l.typ], uint32(l.id), nameDirs[i], true)
		index[l.typ]++
		dir(nameDirs[i], 1)
		entry(nameDirs[i], 0, lang, dataEntries[i], false)
		put32(dataEntries[i], uint32(dataAt[i])) // RVA once relocated
		put32(dataEntries[i]+4, uint32(len(l.data)))
		relocs = append(relocs, uint32(dataEntries[i]))
		copy(out[dataAt[i]:], l.data)
	}
	return out, relocs
}

// versionInfo provides the product and process description displayed by Windows.
// The executable paths remain stable across upgrades.
func versionInfo() []byte {
	fixed := make([]byte, 13*4)
	binary.LittleEndian.PutUint32(fixed[0:], 0xfeef04bd)  // signature
	binary.LittleEndian.PutUint32(fixed[4:], 0x00010000)  // structure version
	binary.LittleEndian.PutUint32(fixed[32:], 0x00040004) // Win32
	binary.LittleEndian.PutUint32(fixed[36:], 1)          // application
	description := utf16Bytes("Kotel")
	names := versionBlock("040904B0", nil, true,
		versionBlock("FileDescription", description, true),
		versionBlock("ProductName", description, true))
	translation := []byte{0x09, 0x04, 0xb0, 0x04} // en-US, Unicode
	return versionBlock("VS_VERSION_INFO", fixed, false,
		versionBlock("StringFileInfo", nil, true, names),
		versionBlock("VarFileInfo", nil, true, versionBlock("Translation", translation, false)))
}

func utf16Bytes(value string) []byte {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.LittleEndian, utf16.Encode([]rune(value+"\x00")))
	return b.Bytes()
}

func versionBlock(key string, value []byte, text bool, children ...[]byte) []byte {
	data := append(make([]byte, 6), utf16Bytes(key)...)
	pad := func() { data = append(data, make([]byte, -len(data)&3)...) }
	pad()
	data = append(data, value...)
	for _, child := range children {
		pad()
		data = append(data, child...)
	}
	binary.LittleEndian.PutUint16(data[0:], uint16(len(data)))
	length := len(value)
	if text {
		binary.LittleEndian.PutUint16(data[4:], 1)
		length /= 2
	}
	binary.LittleEndian.PutUint16(data[2:], uint16(length))
	return data
}

// syso wraps the section in a COFF object with one section symbol.
func syso(machine uint16, relocType uint16) []byte {
	section, relocs := resources()
	var b bytes.Buffer
	le := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	const headers = 20 + 40
	relocAt := headers + len(section)
	symAt := relocAt + 10*len(relocs)
	le(machine)
	le(uint16(1))
	le(uint32(0))
	le(uint32(symAt))
	le(uint32(1))
	le(uint16(0))
	le(uint16(0))
	b.WriteString(".rsrc\x00\x00\x00")
	le(uint32(0))
	le(uint32(0))
	le(uint32(len(section)))
	le(uint32(headers))
	le(uint32(relocAt))
	le(uint32(0))
	le(uint16(len(relocs)))
	le(uint16(0))
	le(uint32(0x40000040)) // initialized data, readable
	b.Write(section)
	for _, r := range relocs {
		le(r)
		le(uint32(0))
		le(relocType)
	}
	b.WriteString(".rsrc\x00\x00\x00")
	le(uint32(0))
	le(int16(1))
	le(uint16(0))
	b.WriteByte(3) // static
	b.WriteByte(0)
	le(uint32(4)) // empty string table
	return b.Bytes()
}

func main() {
	if len(os.Args) < 2 || len(os.Args) > 3 {
		fmt.Fprintln(os.Stderr, "usage: gen-icon <dir> [linux.svg]")
		os.Exit(2)
	}
	for name, data := range map[string][]byte{
		"rsrc_windows_amd64.syso": syso(0x8664, 0x0003), // IMAGE_REL_AMD64_ADDR32NB
		"rsrc_windows_arm64.syso": syso(0xAA64, 0x0002), // IMAGE_REL_ARM64_ADDR32NB
	} {
		if err := os.WriteFile(filepath.Join(os.Args[1], name), data, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if len(os.Args) == 3 {
		data := &bytes.Buffer{}
		fmt.Fprintf(data, `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="256" height="256" viewBox="0 0 256 256">
  <title>Kotel</title>
  <image width="256" height="256" xlink:href="data:image/png;base64,%s"/>
</svg>
`, base64.StdEncoding.EncodeToString(iconImage(256)))
		if err := os.WriteFile(os.Args[2], data.Bytes(), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}
