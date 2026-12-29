package localagent

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// History and its journal retain literal reads. Build the view sent to the
// worker incrementally, and start over from surviving messages after compaction.
type fileReadView struct {
	messages []Message
	batch    []ToolCall
	files    map[string]*visibleFile
	lines    int
}

type visibleFile struct {
	lines  map[int]string // most recent numbered row visible at this line
	header string
	total  int
}

func (v *fileReadView) project(history []Message) []Message {
	for _, msg := range history[len(v.messages):] {
		if msg.Role != "tool" {
			v.batch = nil
			if msg.Role == "assistant" {
				v.batch = msg.ToolCalls
			}
		} else if len(v.batch) != 0 {
			call := v.batch[0]
			v.batch = v.batch[1:]
			if call.ID != "" && call.ID == msg.ToolCallID && call.Function.Name == "read_file" && msg.Name == "read_file" {
				var in readFileInput
				if json.Unmarshal([]byte(call.Function.Arguments), &in) == nil {
					msg.Content = v.render(filepath.ToSlash(in.Path), msg.Content)
				}
			}
		}
		v.messages = append(v.messages, msg)
	}
	return v.messages
}

type numberedRead struct {
	header       string
	first, total int
	rows         []string
	hints        string
}

const partialReadFooter = "Partial read. Check the remaining lines before concluding that text is missing.\n"

// Accept only the toolbox's numbered file format. Hints and user-controlled
// text appended after the body cannot become evidence for other reads.
func parseNumberedRead(path, output string) (numberedRead, bool) {
	var r numberedRead
	header, body, ok := strings.Cut(output, "\n")
	if !ok || path == "" || strings.ContainsAny(path, "\r\n") || strings.HasPrefix(path, commandOutputPrefix) || strings.HasPrefix(path, NativeAttachmentPrefix) {
		return r, false
	}
	numbers, ok := strings.CutSuffix(header, " ("+path+"):")
	var last int
	if !ok || !strings.HasPrefix(numbers, "Showing lines ") {
		return r, false
	}
	if _, err := fmt.Sscanf(numbers, "Showing lines %d-%d of %d", &r.first, &last, &r.total); err != nil || r.first <= 0 || last < r.first || last > r.total || last-r.first >= maxReadLines {
		return r, false
	}
	r.header = header
	r.rows = make([]string, last-r.first+1)
	for i := range r.rows {
		row, rest, ok := strings.Cut(body, "\n")
		if !ok || !strings.HasPrefix(row, strconv.Itoa(r.first+i)+": ") {
			return numberedRead{}, false
		}
		r.rows[i], body = row, rest
	}
	if r.first > 1 || last < r.total {
		body, ok = strings.CutPrefix(body, partialReadFooter)
		if !ok {
			return numberedRead{}, false
		}
	}
	r.hints = body
	return r, true
}

func (v *fileReadView) render(path, output string) string {
	r, ok := parseNumberedRead(path, output)
	f := v.files[path]
	if !ok {
		// Old journals can contain an already-abbreviated result. Its
		// contents are unknown, even when it mentions this exact range.
		if f != nil {
			v.lines -= len(f.lines)
			delete(v.files, path)
		}
		return output
	}
	// Bound the lookup index even on unlimited-context runs. Forgetting
	// evidence simply makes the next read literal.
	if v.lines+len(r.rows) > 8192 {
		v.files, v.lines, f = nil, 0, nil
	}
	if f == nil {
		if v.files == nil {
			v.files = make(map[string]*visibleFile)
		}
		f = &visibleFile{lines: make(map[int]string)}
		v.files[path] = f
	}
	if r.total < f.total {
		for line := range f.lines {
			if line > r.total {
				delete(f.lines, line)
				v.lines--
			}
		}
	}
	sameRange := f.header == r.header
	f.header, f.total = r.header, r.total

	var b strings.Builder
	// Copy only when a reference saves space. Fresh reads can be large.
	pos, copied := len(r.header)+1, 0
	for i := 0; i < len(r.rows); {
		line := r.first + i
		prior, seen := f.lines[line]
		if !seen || prior != r.rows[i] {
			if !seen {
				v.lines++
			}
			f.lines[line] = r.rows[i]
			pos += len(r.rows[i]) + 1
			i++
			continue
		}
		j, size := i+1, len(r.rows[i])+1
		for j < len(r.rows) && f.lines[r.first+j] == r.rows[j] {
			size += len(r.rows[j]) + 1
			j++
		}
		if i == 0 && j == len(r.rows) && sameRange && len(output)-len(r.hints) > 512 {
			return r.header + "\nThis range is unchanged. Use the identical read_file result above." + r.hints
		}
		ref := fmt.Sprintf("Lines %d-%d unchanged from the numbered lines above.\n", line, r.first+j-1)
		if len(ref) < size {
			b.WriteString(output[copied:pos])
			b.WriteString(ref)
			copied = pos + size
		}
		pos += size
		i = j
	}
	if copied == 0 {
		return output
	}
	b.WriteString(output[copied:])
	return b.String()
}
