package localagent

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	commandOutputPrefix = "kotel-output:"
	commandInlineBytes  = 2 << 10
	commandRetainBytes  = 8 << 20 // per output, plus the old diagnostic tail on overflow
	commandStoreBytes   = 16 << 20
	commandStoreEntries = 32
	commandPageBytes    = 8 << 10
)

// A shell writes stdout and stderr to the same writer. os/exec serializes the
// writes and drains them even when the retention limit has been reached.
type commandCapture struct {
	store    *commandOutputStore
	spill    *commandSpill
	first    []byte
	overflow *commandOutput
	newlines int
	last     byte
}

func (c *commandCapture) Write(p []byte) (int, error) {
	n := len(p)
	if n == 0 {
		return 0, nil
	}
	c.newlines += bytes.Count(p, []byte{'\n'})
	c.last = p[n-1]
	if c.overflow == nil {
		take := min(n, commandRetainBytes-len(c.first))
		c.first = append(c.first, p[:take]...)
		p = p[take:]
		if len(p) == 0 {
			return n, nil
		}
		c.overflow = &commandOutput{}
		c.overflow.Write(c.first)
		if c.store != nil && len(p) <= commandSpillLimit-len(c.first) {
			if f, err := openCommandSpill(c.store.spillDir); err == nil {
				c.spill = &commandSpill{file: f}
				c.writeSpill(c.first)
			}
		}
	}
	c.writeSpill(p)
	c.overflow.Write(p)
	return n, nil
}

func (c *commandCapture) previewed() bool { return len(c.first) > commandInlineBytes }

func (c *commandCapture) diagnostic() string {
	if c.overflow != nil {
		return c.overflow.String()
	}
	if len(c.first) <= maxCommandOutBytes {
		return string(c.first)
	}
	const half = maxCommandOutBytes / 2
	return fmt.Sprintf("%s\n... (%d bytes truncated) ...\n%s", c.first[:half], len(c.first)-maxCommandOutBytes, c.first[len(c.first)-half:])
}

// A reference belongs to this toolbox. It cannot resolve into a workspace
// file or another run, even if they use the same project folder.
type commandOutputStore struct {
	saved            []savedCommandOutput // oldest first
	bytes, diskBytes int
	spillDir         string
}

func (s *commandOutputStore) capture() commandCapture {
	return commandCapture{store: s}
}

func (s *commandOutputStore) discardOldest() {
	old := &s.saved[0]
	s.bytes -= cap(old.first) + cap(old.tail)
	if old.spill != nil {
		s.diskBytes -= old.spill.size
		old.spill.file.Close()
	}
	*old = savedCommandOutput{}
	s.saved = s.saved[1:]
}

func (s *commandOutputStore) close() {
	for len(s.saved) > 0 {
		s.discardOldest()
	}
}

type savedCommandOutput struct {
	ref          string
	spill        *commandSpill
	first, tail  []byte
	total, lines int
	tailLine     int
}

func (s *commandOutputStore) finish(c *commandCapture) string {
	if !c.previewed() {
		return string(c.first)
	}
	log := savedCommandOutput{ref: commandOutputPrefix + rand.Text(), first: c.first, total: len(c.first), lines: c.newlines}
	if c.last != '\n' {
		log.lines++
	}
	if c.overflow != nil {
		log.total = c.overflow.total
	}
	if c.overflow != nil && c.spill == nil {
		// If we only just crossed the limit, the diagnostic tail overlaps
		// the retained prefix. Count and serve every byte exactly once.
		n := min(len(c.overflow.tail), log.total-len(c.first))
		log.tail = bytes.Clone(c.overflow.tail[len(c.overflow.tail)-n:])
		log.tailLine = 1 + c.newlines - bytes.Count(log.tail, []byte{'\n'})
	}
	if c.spill != nil {
		log.spill = c.spill
		log.first, log.tail = nil, nil
		s.diskBytes += log.spill.size
	}
	size := cap(log.first) + cap(log.tail)
	for len(s.saved) > 0 && (s.bytes+size > commandStoreBytes || len(s.saved) >= commandStoreEntries) {
		s.discardOldest()
	}
	s.saved = append(s.saved, log)
	s.bytes += size

	var b strings.Builder
	fmt.Fprintf(&b, "%d lines, %d bytes. Read ranges with read_file(path=%q, start_line=N, end_line=M) during this run.\n", log.lines, log.total, log.ref)
	if gap := log.total - len(log.first) - len(log.tail); log.spill == nil && gap > 0 {
		fmt.Fprintf(&b, "Partial retention: first %d and last %d bytes available. %d intervening bytes unavailable.\n", len(log.first), len(log.tail), gap)
	}
	// Bound both the number of lines and the length of a single-line log.
	const edge = 480
	head := c.first[:commandChunkEnd(c.first, edge)]
	if i := bytes.IndexByte(head, '\n'); i >= 0 {
		if j := bytes.IndexByte(head[i+1:], '\n'); j >= 0 {
			head = head[:i+1+j+1]
		}
	}
	tail := c.first
	if c.overflow != nil {
		tail = c.overflow.tail
	}
	tail = bytes.TrimSuffix(tail, []byte{'\n'})
	if offset := len(tail) - edge; offset > 0 {
		// If the cut is inside a character, start with the next one.
		start := offset
		for start-offset < utf8.UTFMax-1 && !utf8.RuneStart(tail[start]) {
			start++
		}
		tail = tail[start:]
	}
	if i := bytes.LastIndexByte(tail, '\n'); i >= 0 {
		if j := bytes.LastIndexByte(tail[:i], '\n'); j >= 0 {
			tail = tail[j+1:]
		}
	}
	b.WriteString(commandText(bytes.TrimSuffix(head, []byte{'\n'})))
	b.WriteString("\n...\n")
	b.WriteString(commandText(tail))
	return b.String()
}

// End at a UTF-8 character boundary when the input contains one. For
// arbitrary binary, still consume bytes and render them losslessly as escapes.
func commandChunkEnd(p []byte, limit int) int {
	if len(p) <= limit {
		return len(p)
	}
	end := limit
	for end > 0 && limit-end < utf8.UTFMax-1 && !utf8.RuneStart(p[end]) {
		end--
	}
	return end
}

func commandText(p []byte) string {
	if !utf8.Valid(p) || bytes.IndexFunc(p, func(r rune) bool { return r < ' ' && r != '\t' && r != '\n' && r != '\r' || r == 0x7f }) >= 0 {
		return strconv.Quote(string(p))
	}
	return string(p)
}

// A generated recap can discard the identifiers of earlier commands. Keep
// their bounded index available on demand instead of copying them all into it.
func (s *commandOutputStore) remindAfterCompaction(recap *Message) {
	const hint = `For earlier command logs in this run, list references with read_file(path="` + commandOutputPrefix + `").`
	if body, ok := strings.CutPrefix(recap.Content, compactStart); ok && len(s.saved) != 0 && !strings.Contains(body, hint) {
		recap.Content = compactStart + hint + "\n" + body
	}
}

func (s *commandOutputStore) read(in readFileInput) ToolOutcome {
	if in.Path == commandOutputPrefix {
		var index strings.Builder
		index.WriteString("Available command outputs in this run (oldest first):\n")
		for _, log := range s.saved {
			fmt.Fprintf(&index, "%s  %d lines, %d bytes\n", log.ref, log.lines, log.total)
		}
		return ToolOutcome{Output: index.String(), Summary: "read_file command output index"}
	}
	ref, cursor, hasCursor := strings.Cut(in.Path, "@")
	if hasCursor && cursor == "" {
		return ToolOutcome{IsError: true, Output: "Invalid command output continuation."}
	}
	for i := range s.saved {
		if s.saved[i].ref == ref {
			return s.saved[i].read(in, cursor)
		}
	}
	return ToolOutcome{IsError: true, Output: "Command output is unavailable in this run (unknown or expired reference)."}
}

func (log *savedCommandOutput) next(pos, end int) string {
	return fmt.Sprintf("Continue with read_file(path=%q).", fmt.Sprintf("%s@%d:%d", log.ref, pos, end))
}

func (log *savedCommandOutput) read(in readFileInput, cursor string) ToolOutcome {
	part, base, line := log.first, 0, 1
	start := max(1, in.StartLine)
	end := in.EndLine
	pos := 0
	if cursor != "" {
		a, b, ok := strings.Cut(cursor, ":")
		p, e1 := strconv.Atoi(a)
		e, e2 := strconv.Atoi(b)
		if !ok || e1 != nil || e2 != nil || p < 0 || p >= log.total || e < 1 || e > log.lines {
			return ToolOutcome{IsError: true, Output: "Invalid command output continuation."}
		}
		pos, end = p, e
	} else {
		if start > log.lines {
			return ToolOutcome{IsError: true, Output: fmt.Sprintf("Command output has only %d lines.", log.lines)}
		}
		if end < start {
			end = start + defaultReadLines - 1
		}
		end = min(end, log.lines, start+maxReadLines-1)
	}
	tailBase := log.total - len(log.tail)
	firstLines := log.lines
	if len(log.tail) != 0 {
		firstLines = bytes.Count(log.first, []byte{'\n'})
		if log.first[len(log.first)-1] != '\n' {
			firstLines++
		}
		if pos >= tailBase || cursor == "" && start > firstLines {
			part, base, line = log.tail, tailBase, log.tailLine
			if cursor == "" && start < line {
				return ToolOutcome{IsError: true, Output: fmt.Sprintf("Line %d is outside retained command output. The suffix starts on line %d.", start, line)}
			}
		}
	}
	if log.spill != nil {
		var err error
		part, base, line, err = log.spill.window(start, pos, cursor != "")
		if err != nil {
			return ToolOutcome{IsError: true, Output: "Unable to read retained command output."}
		}
		pos = base
		if end < line {
			return ToolOutcome{IsError: true, Output: "Invalid command output continuation."}
		}
	} else if cursor != "" {
		if pos < base || pos-base >= len(part) {
			return ToolOutcome{IsError: true, Output: "Command output at that offset is outside the retained range."}
		}
		line += bytes.Count(part[:pos-base], []byte{'\n'})
		if end < line {
			return ToolOutcome{IsError: true, Output: "Invalid command output continuation."}
		}
	} else {
		pos = base
		for line < start {
			i := bytes.IndexByte(part[pos-base:], '\n')
			if i < 0 {
				return ToolOutcome{IsError: true, Output: "Line is outside retained command output."}
			}
			pos += i + 1
			line++
		}
	}
	var out strings.Builder
	fmt.Fprintf(&out, "Command output (%d lines):\n", log.lines)
	if in.EndLine > end && end < log.lines {
		fmt.Fprintf(&out, "Page limited to line %d. Request the next range from line %d.\n", end, end+1)
	}
	if log.spill == nil && base > 0 && pos == base {
		out.WriteString("Retained suffix starts here. The first line may be partial.\n")
	}
	for pos-base < len(part) && line <= end {
		remaining := part[pos-base:]
		// Quoting binary data can expand one byte to four characters. Leave
		// space for the next reference and avoid splitting UTF-8 characters.
		room := (commandPageBytes - out.Len() - 160) / 4
		if room < utf8.UTFMax {
			break
		}
		// A single long line can span many pages. Search only this page for its end.
		row, _, newline := bytes.Cut(remaining[:min(len(remaining), room+1)], []byte{'\n'})
		n := commandChunkEnd(row, room)
		fmt.Fprintf(&out, "%d: %s\n", line, commandText(row[:n]))
		pos += n
		if n < len(row) {
			break
		}
		if newline {
			pos++
			line++
		}
	}
	if (pos-base < len(part) || log.spill != nil && pos < log.total) && line <= end {
		out.WriteString(log.next(pos, end))
	} else if base == 0 && len(log.tail) != 0 && pos == len(part) && line <= end {
		if len(part) < tailBase {
			fmt.Fprintf(&out, "Retention gap: %d bytes unavailable. ", tailBase-len(part))
		}
		if log.tailLine <= end {
			out.WriteString(log.next(tailBase, end))
		}
	}
	return ToolOutcome{Output: out.String(), Summary: "read_file command output"}
}
