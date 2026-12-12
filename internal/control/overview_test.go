package control

import (
	"errors"
	"testing"
)

type overviewHandler struct {
	Handler // Other calls panic: a read must not trigger control mutations.
	value   any
	err     error
}

func (h overviewHandler) Overview() (any, error) { return h.value, h.err }

func TestOverviewDispatchReadOnlyAndErrorsAreRedacted(t *testing.T) {
	r := dispatch(overviewHandler{value: map[string]any{"schema_version": 1}}, Request{Cmd: "overview"})
	if !r.OK || string(r.Overview) != `{"schema_version":1}` || r.Status != nil || len(r.Inspect) != 0 {
		t.Fatalf("response: %+v", r)
	}
	for _, h := range []overviewHandler{{err: errors.New("private-path")}, {value: make(chan int)}} {
		r = dispatch(h, Request{Cmd: "overview"})
		if r.OK || r.Error != "overview unavailable" || len(r.Overview) != 0 {
			t.Fatalf("unsafe error: %+v", r)
		}
	}
}

type downloadHandler struct{ Handler }

func (downloadHandler) LocalDownloadProgress() any     { return map[string]int{"progress": 42} }
func (downloadHandler) LocalAgentsState() (any, error) { return "roster", nil }

func TestDownloadProgressDispatch(t *testing.T) {
	for _, tc := range []struct{ action, want string }{{"progress", "{\"progress\":42}"}, {"", "\"roster\""}} {
		r := dispatch(downloadHandler{}, Request{Cmd: "local-agents-state", Action: tc.action})
		if !r.OK || string(r.Overview) != tc.want {
			t.Fatalf("%q: %+v", tc.action, r)
		}
	}
}

type cliWakeHandler struct {
	Handler
	calls int
}

func (h *cliWakeHandler) WakeCLIQueues() { h.calls++ }
func TestCLIQueueWakeDispatch(t *testing.T) {
	h := &cliWakeHandler{}
	if !dispatch(h, Request{Cmd: "cli-queue-wake"}).OK || h.calls != 1 {
		t.Fatal("missed CLI wake")
	}
	if dispatch(overviewHandler{}, Request{Cmd: "cli-queue-wake"}).OK {
		t.Fatal("unsupported wake accepted")
	}
}
