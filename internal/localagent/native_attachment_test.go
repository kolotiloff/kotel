package localagent

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type nativeAttachmentFixture map[string][]byte

func (nativeAttachmentFixture) ReadNativeTask() (string, []string, error) {
	return "", nil, nil
}

func (files nativeAttachmentFixture) ReadNativeAttachment(ref string) ([]byte, error) {
	data, ok := files[ref]
	if !ok {
		return nil, errors.New("unlisted attachment")
	}
	return data, nil
}

func readAttachmentRange(t *testing.T, box *Toolbox, ref string, start, end int) ToolOutcome {
	t.Helper()
	args, err := json.Marshal(readFileInput{Path: ref, StartLine: start, EndLine: end})
	if err != nil {
		t.Fatal(err)
	}
	return box.Execute(t.Context(), ToolCall{Function: ToolFunction{Name: "read_file", Arguments: string(args)}})
}

func TestNativeAttachmentReads(t *testing.T) {
	const prefix = NativeAttachmentPrefix + "2/"
	const ref = prefix + "notes.txt"
	project := t.TempDir()
	box := NewToolbox(project, false, true, false, nil, 0)
	box.splitWorkspace, box.nativeFiles = true, true
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 3, 5))); err != nil {
		t.Fatal(err)
	}
	box.attachments = nativeAttachmentFixture{
		ref:              []byte("first\nПривет, мир\nlast"),
		prefix + "photo": picture.Bytes(),
		prefix + "empty": nil,
		prefix + "a.PNG": []byte("broken image"),
	}
	if err := os.WriteFile(filepath.Join(project, "notes.txt"), []byte("checkout"), 0600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		// POSIX permits a project directory spelled like the virtual namespace.
		dir := filepath.Join(project, NativeAttachmentPrefix+"2")
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"notes.txt", "missing"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte("lookalike"), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	got := readAttachmentRange(t, box, ref, 2, 2)
	if got.IsError || !strings.Contains(got.Output, "2: Привет, мир\n") || strings.Contains(got.Output, "first") ||
		strings.Contains(got.Output, "last") || got.Detail != "local:read:2:2:3" || len(box.readFiles) != 0 {
		t.Fatalf("unexpected ranged read: %+v", got)
	}
	if got := readAttachmentRange(t, box, prefix+"empty", 0, 0); got.IsError || got.Detail != "local:read:0:0:0" {
		t.Fatalf("empty attachment: %+v", got)
	}
	for _, path := range []string{prefix + "directory/", prefix + "missing", prefix + "../2/notes.txt", ref + " "} {
		if got := readAttachmentRange(t, box, path, 0, 0); !got.IsError || got.Output != "unlisted attachment" {
			t.Fatalf("unexpected lookup for %q: %+v", path, got)
		}
	}
	for _, name := range []string{"edit_file", "write_file", "grep", "list_files"} {
		args, err := json.Marshal(map[string]string{"path": ref, "pattern": "lookalike", "target": "lookalike", "replacement": "changed", "content": "changed"})
		if err != nil {
			t.Fatal(err)
		}
		out := box.Execute(t.Context(), ToolCall{Function: ToolFunction{Name: name, Arguments: string(args)}})
		if !out.IsError || !strings.Contains(out.Output, "attachment references") {
			t.Errorf("%s reached project path: %+v", name, out)
		}
	}
	if got := readAttachmentRange(t, box, "notes.txt", 0, 0); got.IsError || !strings.Contains(got.Output, "1: checkout\n") {
		t.Fatalf("workspace namesake: %+v", got)
	}
	if got := readAttachmentRange(t, box, prefix+"photo", 0, 0); got.IsError || got.Output != "" || got.image == nil ||
		!got.image.Valid() || !bytes.Equal(got.image.Data, picture.Bytes()) {
		t.Fatal("extensionless attachment lost its native preview")
	}
	if got := readAttachmentRange(t, box, prefix+"a.PNG", 0, 0); !got.IsError || !strings.Contains(got.Output, "invalid or unsupported image") {
		t.Fatal("broken picture was exposed as text")
	}
	if runtime.GOOS != "windows" {
		box.attachments = nil
		if got := readAttachmentRange(t, box, ref, 0, 0); got.IsError || !strings.Contains(got.Output, "1: lookalike\n") {
			t.Fatal("project-only toolbox lost its ordinary workspace path")
		}
	}
}

func TestNativeAttachmentBinaryPages(t *testing.T) {
	const ref = NativeAttachmentPrefix + "1/input.bin"
	box := NewToolbox(t.TempDir(), true, false, false, nil, 0)
	box.splitWorkspace, box.nativeFiles = true, true
	for _, unit := range [][]byte{{0xff, 0xfe, 0x80}, {'a', 0x00, 'b'}} {
		data := bytes.Repeat(unit, 46)
		box.attachments = nativeAttachmentFixture{ref: data}
		var encoded string
		for i := 1; i <= 3; i++ {
			got := readAttachmentRange(t, box, ref, i, i)
			_, row, ok := strings.Cut(got.Output, fmt.Sprintf("\n%d: ", i))
			part, _, _ := strings.Cut(row, "\n")
			if got.IsError || !ok || !strings.Contains(got.Output, "138 bytes, base64") ||
				got.Detail != fmt.Sprintf("local:read:%d:%d:3", i, i) || got.fullRead != "" || len(part) > 76 {
				t.Fatalf("unexpected binary page: %+v", got)
			}
			encoded += part
		}
		original, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil || !bytes.Equal(original, data) {
			t.Fatal("binary did not round-trip", err)
		}
		if got := readAttachmentRange(t, box, ref, 4, 4); !got.IsError || got.Output != "file has only 3 lines" {
			t.Fatalf("unexpected range error: %+v", got)
		}
	}
}
