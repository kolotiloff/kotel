package localagent

import (
	"bytes"
	"errors"
	"io"
	"os"
	"sort"
)

const (
	commandSpillLimit  = 64 << 20  // maximum complete log on disk
	commandSpillBudget = 128 << 20 // per toolbox
	commandIndexBlock  = 64 << 10
)

// The anonymous file has a small index of newline counts at fixed byte
// offsets. Locating any line reads at most one index block and one reply page.
type commandSpill struct {
	file           *os.File
	size, newlines int
	marks          []int
}

func (c *commandCapture) writeSpill(p []byte) {
	d := c.spill
	if d == nil {
		return
	}
	if len(p) <= commandSpillLimit-d.size {
		c.store.makeDiskRoom(d.size + len(p))
		if err := d.append(p); err == nil {
			return
		}
	}
	// A full disk or oversized command must never disrupt the subprocess or
	// make the model believe an incomplete file contains the entire output.
	d.file.Close()
	c.spill = nil
}

func (s *commandOutputStore) makeDiskRoom(activeSize int) {
	for s.diskBytes+activeSize > commandSpillBudget {
		s.discardOldest()
	}
}

func (d *commandSpill) append(p []byte) error {
	if _, err := d.file.Write(p); err != nil {
		return err
	}
	for len(p) > 0 {
		within := d.size % commandIndexBlock
		if within == 0 {
			d.marks = append(d.marks, d.newlines)
		}
		n := min(len(p), commandIndexBlock-within)
		d.newlines += bytes.Count(p[:n], []byte{'\n'})
		d.size += n
		p = p[n:]
	}
	return nil
}

func (d *commandSpill) chunk(pos, limit int) ([]byte, error) {
	b := make([]byte, min(d.size-pos, limit))
	_, err := io.ReadFull(io.NewSectionReader(d.file, int64(pos), int64(len(b))), b)
	return b, err
}

func (d *commandSpill) window(start int, pos int, continuation bool) (part []byte, base, line int, err error) {
	// Find the block containing the newline before start. A giant line may
	// span many blocks with the same count, so search for the first match.
	block := 0
	if continuation {
		block = pos / commandIndexBlock
	} else if start > 1 {
		i := sort.SearchInts(d.marks, start-1)
		block = max(0, i-1)
	}
	base = block * commandIndexBlock
	line = d.marks[block] + 1
	if continuation || start > line {
		b, err := d.chunk(base, commandIndexBlock)
		if err != nil {
			return nil, 0, 0, err
		}
		if continuation {
			line += bytes.Count(b[:pos-base], []byte{'\n'})
			base = pos
		} else {
			for line < start {
				n := bytes.IndexByte(b, '\n')
				if n < 0 {
					return nil, 0, 0, errors.New("command output line is unavailable")
				}
				base += n + 1
				b = b[n+1:]
				line++
			}
		}
	}
	part, err = d.chunk(base, commandPageBytes+8)
	return part, base, line, err
}
