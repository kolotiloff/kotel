package supervisor

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestInspectGGUF(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteString("GGUF")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(3)) // version
	_ = binary.Write(&buf, binary.LittleEndian, uint64(0)) // tensors
	_ = binary.Write(&buf, binary.LittleEndian, uint64(3)) // kv count

	writeStr := func(s string) {
		_ = binary.Write(&buf, binary.LittleEndian, uint64(len(s)))
		buf.WriteString(s)
	}
	// 1. general.architecture = "qwen3"
	writeStr("general.architecture")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(ggufTypeString))
	writeStr("qwen3")
	// 2. general.name = "Qwen3 4B Instruct"
	writeStr("general.name")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(ggufTypeString))
	writeStr("Qwen3 4B Instruct")
	// 3. qwen3.context_length = 40960
	writeStr("qwen3.context_length")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(ggufTypeUint32))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(40960))

	p := filepath.Join(t.TempDir(), "test.gguf")
	if err := os.WriteFile(p, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	info, err := InspectGGUF(p)
	if err != nil {
		t.Fatalf("InspectGGUF failed: %v", err)
	}
	if info.Name != "Qwen3 4B Instruct" {
		t.Fatalf("got name %q, want %q", info.Name, "Qwen3 4B Instruct")
	}
	if info.Architecture != "qwen3" {
		t.Fatalf("got arch %q, want qwen3", info.Architecture)
	}
	if info.ContextLength != 40960 {
		t.Fatalf("got context_length %d, want 40960", info.ContextLength)
	}
}
