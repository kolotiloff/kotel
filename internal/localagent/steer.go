package localagent

import (
	"context"
	"errors"
	"time"
)

// An explicit correction can be inserted only between complete tool batches.
type steerSink interface {
	SteerPending() bool
	ClaimSteerNote() (string, string, error)
	ConfirmSteerNote(string) error
}

var errRedirect = errors.New("new user instruction")

// Interrupt only inference. Once an action with side effects has started it
// must finish and record its result before the next model request.
func redirectableChat(parent context.Context, client LLMClient, req ChatRequest, cb StreamCallbacks, pending func() bool) (ChatResult, error) {
	if pending == nil {
		return client.StreamChat(parent, req, cb)
	}
	ctx, cancel := context.WithCancelCause(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(400 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if pending() {
					cancel(errRedirect)
					return
				}
			}
		}
	}()
	defer func() { cancel(nil); <-done }()
	res, err := client.StreamChat(ctx, req, cb)
	if errors.Is(context.Cause(ctx), errRedirect) && parent.Err() == nil {
		return ChatResult{}, errRedirect
	}
	return res, err
}
