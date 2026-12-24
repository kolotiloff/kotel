package mcp

import (
	"context"
	"errors"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"testing"
	"testing/synctest"
	"time"
)

func TestCoordinatorFreshPresence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, stale := range []error{core.ErrNotePeerStale, core.ErrAPIPeerStale} {
			calls := 0
			err := withFreshPresence(t.Context(), func() error {
				calls++
				if calls < 4 {
					return stale
				}
				return nil
			})
			if err != nil || calls != 4 {
				t.Fatal(calls, err)
			}
			start := time.Now()
			err = withFreshPresence(t.Context(), func() error { return stale })
			if err != stale || time.Since(start) > 18*time.Second {
				t.Fatal(err, time.Since(start))
			}
		}
		for _, stop := range []error{core.ErrRejected, errors.New("uncertain commit"), nil} {
			calls := 0
			err := withFreshPresence(t.Context(), func() error { calls++; return stop })
			if err != stop || calls != 1 {
				t.Fatal(calls, err)
			}
		}
		ctx, cancel := context.WithCancel(t.Context())
		calls := 0
		err := withFreshPresence(ctx, func() error { calls++; cancel(); return core.ErrAPIPeerStale })
		if err != context.Canceled || calls != 1 {
			t.Fatal(calls, err)
		}
	})
}
