package tasknotes

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// The same tool contract is used by the local runner and both MCP transports.
const (
	Tool         = "check_task_notes"
	Description  = "Read the oldest pending coordinator note for this task. If next_offset is present, fetch the remaining pages with note_id and offset. Only after reading all pages, pass acknowledge with the note ID. That confirms delivery and returns the next pending note, if any."
	Schema       = `{"type":"object","additionalProperties":false,"properties":{"acknowledge":{"type":"string","description":"ID of the fully read note to acknowledge"},"note_id":{"type":"string","description":"ID returned on the previous page"},"offset":{"type":"integer","minimum":1,"description":"next_offset returned on the previous page"}}}`
	Instructions = "If check_task_notes is available, use it between major steps and before finishing. Read and acknowledge each coordinator note and apply it in this same run."
	PendingHint  = "[Kotel: A coordinator note is waiting. Call check_task_notes before the next step.]"
)

type Request struct {
	Acknowledge string `json:"acknowledge"`
	NoteID      string `json:"note_id"`
	Offset      int    `json:"offset"`
}

type Checkpoint struct {
	Note *Note `json:"note"`
}

type Note struct {
	ID         string `json:"id"`
	Text       string `json:"text"`
	NextOffset int    `json:"next_offset,omitempty"`
}

func Parse(raw []byte) (Request, error) {
	var req Request
	if len(raw) != 0 {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			return req, err
		}
		if err := dec.Decode(new(any)); err != io.EOF {
			return req, errors.New("expected one object")
		}
	}
	if req.Offset < 0 || (req.Offset == 0) != (req.NoteID == "") || (req.NoteID != "" && req.Acknowledge != "") {
		return req, errors.New("use note_id with a positive offset, or acknowledge on its own")
	}
	return req, nil
}
