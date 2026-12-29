package localagent

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestCommandOutputInlineAndNumberedRanges(t *testing.T) {
	var store commandOutputStore
	for _, text := range []string{"", "hello\r\n\n", strings.Repeat("x", commandInlineBytes)} {
		var c commandCapture
		c.Write([]byte(text))
		if c.previewed() || store.finish(&c) != text || len(store.saved) != 0 {
			t.Fatal("short output changed")
		}
	}
	var text strings.Builder
	for i := 1; i <= 800; i++ {
		fmt.Fprintf(&text, "row %03d, padded evidence", i)
		if i != 800 {
			text.WriteString("\r\n")
		}
	}
	var c commandCapture
	c.Write([]byte(text.String()))
	preview := store.finish(&c)
	log := store.saved[0]
	if !strings.HasPrefix(preview, "800 lines, ") || !strings.Contains(preview, "row 001") || !strings.Contains(preview, "row 800") || strings.Contains(preview, "row 400") {
		t.Fatalf("preview = %q", preview)
	}
	out := store.read(readFileInput{Path: log.ref, StartLine: 400, EndLine: 401})
	if out.IsError || !strings.Contains(out.Output, "400: row 400, padded evidence") || !strings.Contains(out.Output, "401: row 401, padded evidence") || strings.Contains(out.Output, "row 402") {
		t.Fatalf("middle range = %+v", out)
	}
	if !strings.Contains(c.diagnostic(), "bytes truncated") || len(c.diagnostic()) > maxCommandOutBytes+60 {
		t.Fatalf("unbounded diagnostic size %d", len(c.diagnostic()))
	}
}

func TestCommandOutputPagesCoverGiantLine(t *testing.T) {
	next := regexp.MustCompile(`Continue with read_file\(path="([^"]+)"\)\.`)
	for _, binary := range []bool{false, true} {
		var store commandOutputStore
		var c commandCapture
		data := bytes.Repeat([]byte("буква🙂"), 5200)
		if binary {
			data = bytes.Repeat([]byte{0, 0xff, 27, 0x80}, 13000)
		}
		c.Write(data)
		c.Write([]byte("\ntail\n"))
		preview := store.finish(&c)
		if len(preview) > 4400 || strings.ContainsRune(preview, 0) || len(store.saved) != 1 {
			t.Fatalf("invalid initial preview, bytes=%d", len(preview))
		}
		in := readFileInput{Path: store.saved[0].ref, StartLine: 1, EndLine: 1}
		var rebuilt bytes.Buffer
		for i := 0; ; i++ {
			page := store.read(in)
			if i > 100 || page.IsError || len(page.Output) > commandPageBytes || !strings.Contains(page.Output, "1: ") {
				t.Fatalf("invalid range reply (%d): %q", i, page.Output)
			}
			_, s, _ := strings.Cut(page.Output, "1: ")
			s, _, _ = strings.Cut(s, "\n")
			if binary {
				part, err := strconv.Unquote(s)
				if err != nil {
					t.Fatal(err)
				}
				rebuilt.WriteString(part)
			} else {
				rebuilt.WriteString(s)
			}
			match := next.FindStringSubmatch(page.Output)
			if len(match) == 0 {
				break
			}
			in = readFileInput{Path: match[1]}
		}
		if !bytes.Equal(rebuilt.Bytes(), data) {
			t.Fatalf("incomplete line (binary=%t): %d/%d bytes", binary, rebuilt.Len(), len(data))
		}
	}
}

func TestCommandOutputLimitsAndIsolation(t *testing.T) {
	store := commandOutputStore{spillDir: filepath.Join(t.TempDir(), "missing-directory")}
	var other commandOutputStore
	c := store.capture()
	const lineBytes = 32
	line := []byte(strings.Repeat("p", lineBytes-1) + "\n")
	block := bytes.Repeat(line, 1024)
	overflows := commandRetainBytes/len(block) + 2
	for i := 0; i < overflows; i++ {
		if n, e := c.Write(block); e != nil || n != len(block) {
			t.Fatalf("did not drain command: %d %v", n, e)
		}
	}
	c.Write([]byte("final\n"))
	preview := store.finish(&c)
	log := store.saved[0]
	if !strings.Contains(preview, "intervening bytes unavailable") || !strings.Contains(preview, "final") || !strings.Contains(c.diagnostic(), "bytes truncated") {
		t.Fatalf("missing retention diagnostics: %q", preview)
	}
	for _, row := range []int{1, commandRetainBytes / lineBytes, log.lines} {
		out := store.read(readFileInput{Path: log.ref, StartLine: row, EndLine: row})
		if out.IsError || row == log.lines && !strings.Contains(out.Output, "final") {
			t.Fatalf("lost retained row %d: %+v", row, out)
		}
	}
	outside := commandRetainBytes/lineBytes + 5
	if out := store.read(readFileInput{Path: log.ref, StartLine: outside, EndLine: outside}); !out.IsError {
		t.Fatalf("missing range returned as success: %+v", out)
	}
	if out := other.read(readFileInput{Path: log.ref}); !out.IsError {
		t.Fatal("reference resolved in another run")
	}
	for i := 0; i < commandStoreEntries; i++ {
		var small commandCapture
		small.Write(bytes.Repeat([]byte{byte('a' + i%26)}, commandInlineBytes+1))
		store.finish(&small)
	}
	if out := store.read(readFileInput{Path: log.ref}); !out.IsError || strings.Contains(out.Output, "final") {
		t.Fatal("expired reference resolved into another result")
	}
	if len(store.saved) != commandStoreEntries || store.bytes > commandStoreBytes {
		t.Fatalf("store over quota: %d entries, %d bytes", len(store.saved), store.bytes)
	}
}

func TestCommandOutputByteBudgetEviction(t *testing.T) {
	var store commandOutputStore
	chunk := bytes.Repeat([]byte("abcd\n"), (6<<20)/5)
	var refs []string
	for i := 0; i < 3; i++ {
		var c commandCapture
		c.Write(chunk)
		store.finish(&c)
		refs = append(refs, store.saved[len(store.saved)-1].ref)
	}
	if len(store.saved) != 2 || store.bytes > commandStoreBytes {
		t.Fatalf("byte budget not enforced: %d entries, %d bytes", len(store.saved), store.bytes)
	}
	for i, ref := range refs {
		out := store.read(readFileInput{Path: ref, StartLine: 1, EndLine: 1})
		if out.IsError != (i == 0) {
			t.Fatalf("entry %d, outcome %+v", i, out)
		}
	}
}

func TestCommandOutputSpillReadAndCleanup(t *testing.T) {
	store := commandOutputStore{spillDir: t.TempDir()}
	t.Cleanup(store.close)
	c := store.capture()
	// The first row crosses index blocks. The requested marker occurs well
	// beyond the previous memory limit and between unrelated lines.
	c.Write(bytes.Repeat([]byte{'x'}, 3*commandIndexBlock))
	c.Write([]byte("\n"))
	block := bytes.Repeat([]byte(strings.Repeat("r", 31)+"\n"), 1024)
	row := 2
	for i := 0; i < 320; i++ {
		c.Write(block)
		row += 1024
	}
	c.Write([]byte("middle sentinel\r\n"))
	c.Write(block)
	c.Write([]byte("last line"))
	preview := store.finish(&c)
	log := store.saved[0]
	if log.spill == nil || log.first != nil || store.diskBytes != log.total || strings.Contains(preview, "intervening bytes") || strings.Contains(preview, "middle sentinel") {
		t.Fatalf("failed to spill log, size %d, preview %s", log.total, preview)
	}
	for _, query := range []struct {
		row  int
		text string
	}{{1, "1: xxx"}, {2, "2: rrr"}, {row, "middle sentinel"}, {log.lines, "last line"}} {
		out := store.read(readFileInput{Path: log.ref, StartLine: query.row, EndLine: query.row})
		if out.IsError || !strings.Contains(out.Output, query.text) || len(out.Output) > commandPageBytes {
			t.Fatalf("row %d: %+v", query.row, out)
		}
	}
	out := store.read(readFileInput{Path: log.ref + "@65538:1"})
	if out.IsError || !strings.Contains(out.Output, "1: xxx") || !strings.Contains(out.Output, "Continue") {
		t.Fatalf("lost giant-line continuation: %+v", out)
	}

	// Exercise eviction with the projected byte charge of another capture
	// without allocating 128 MiB of temporary files in this unit test.
	store.makeDiskRoom(commandSpillBudget)
	if _, err := log.spill.file.Stat(); err == nil || store.diskBytes != 0 || len(store.saved) != 0 {
		t.Fatal("did not release evicted spill")
	}
	next := store.capture()
	for i := 0; i < 260; i++ {
		next.Write(block)
	}
	store.finish(&next)
	last := store.saved[0].spill
	store.close()
	if _, err := last.file.Stat(); err == nil || store.diskBytes != 0 || len(store.saved) != 0 {
		t.Fatal("spill survived close")
	}
	files, err := os.ReadDir(store.spillDir)
	if err != nil || len(files) != 0 {
		t.Fatalf("temporary files after close: %v, %v", files, err)
	}
}

func TestCommandOutputSpillSizeLimit(t *testing.T) {
	store := commandOutputStore{spillDir: t.TempDir()}
	defer store.close()
	c := store.capture()
	block := bytes.Repeat([]byte("build output...\n"), 16<<10)
	for size := 0; size <= commandSpillLimit; size += len(block) {
		n, err := c.Write(block)
		if err != nil || n != len(block) {
			t.Fatalf("failed to drain %d %v", n, err)
		}
	}
	c.Write([]byte("after limit\n"))
	preview := store.finish(&c)
	if store.diskBytes != 0 || !strings.Contains(preview, "intervening bytes unavailable") || !strings.Contains(preview, "after limit") {
		t.Fatalf("oversized spill still advertised as complete: %q", preview)
	}
	files, err := os.ReadDir(store.spillDir)
	if err != nil || len(files) != 0 {
		t.Fatalf("oversized spill left a temporary file: %v, %v", files, err)
	}
}
