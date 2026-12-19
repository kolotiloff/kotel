package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/control"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
	"github.com/zalando/go-keyring"
)

func copyPair(t *testing.T) (context.Context, *Supervisor, *Supervisor) {
	t.Helper()
	keyring.MockInit()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	a, b := pairedModelComputers(t, ctx)
	for _, s := range []*Supervisor{a, b} {
		s.openAI.transport = openAITransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host != "api.openai.com" || r.Header.Get("Authorization") != "Bearer sk-fiction" {
				t.Error("wrong credential or host")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":[{"id":"gpt-5-test"}]}`))}, nil
		})
	}
	if _, err := a.ConfigureOpenAI(ctx, json.RawMessage(`{"action":"save","key":"sk-fiction"}`)); err != nil {
		t.Fatal(err)
	}
	return ctx, a, b
}

func TestOpenAICopyPair(t *testing.T) {
	ctx, a, b := copyPair(t)
	listener, err := control.Listen(a.root)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go control.Serve(listener, a)
	before, _ := a.store.OpenAISettings()
	stop := pumpModelCommands(ctx, a, b)
	defer func() {
		if stop != nil {
			stop()
		}
	}()
	for _, target := range []string{"self", "ta-" + strings.Repeat("a", 32), "missing", ""} {
		raw, _ := json.Marshal(map[string]string{"computer": target})
		if _, err := a.RequestOpenAICopy(ctx, raw); err == nil {
			t.Fatal("accepted invalid target")
		}
	}
	raw := json.RawMessage(`{"computer":"Target"}`)
	for _, yes := range []bool{false, true} {
		done := make(chan error, 1)
		go func() {
			result, err := control.CallContext(ctx, a.root, control.Request{Cmd: "openai-copy", Payload: raw})
			if err == nil && !result.OK {
				err = errors.New(result.Error)
			}
			out, _ := json.Marshal(result)
			if strings.Contains(string(out), "sk-fiction") {
				t.Error("leaked to coordinator")
			}
			done <- err
		}()
		for a.copyPending() == "" {
			select {
			case err := <-done:
				t.Fatal("no confirmation", err)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-time.After(10 * time.Millisecond):
			}
		}
		view, err := a.WindowView("Game")
		if err != nil {
			t.Fatal(err)
		}
		id := view.(windowView).OpenAICopy
		data, _ := json.Marshal(map[string]string{"action": "copy-pending", "id": id})
		dialog, err := a.ConfigureOpenAI(ctx, data)
		if err != nil {
			t.Fatal(err)
		}
		prompt := dialog.(map[string]string)
		encoded, _ := json.Marshal(view)
		if prompt["name"] != "Target" || prompt["token"] == "" || strings.Contains(string(encoded), prompt["token"]) {
			t.Fatal("bad copy prompt")
		}
		if _, err := a.copyDialog("copy-decision", id, "wrong", true); err == nil {
			t.Fatal("accepted wrong prompt")
		}
		if v, _ := b.store.OpenAISettings(); v.KeyRef != "" {
			t.Fatal("copied before approval")
		}
		data, _ = json.Marshal(map[string]any{"action": "copy-decision", "id": id, "token": prompt["token"], "approve": yes})
		if _, err := a.ConfigureOpenAI(ctx, data); err != nil {
			t.Fatal(err)
		}
		if _, err := a.ConfigureOpenAI(ctx, data); err == nil {
			t.Fatal("reused approval")
		}
		if err := <-done; (err == nil) != yes {
			t.Fatal("unexpected result", err)
		}
		if v, _ := b.store.OpenAISettings(); !yes && v.KeyRef != "" {
			t.Fatal("cancellation failed")
		}
	}
	if _, err := a.RequestOpenAICopy(ctx, raw); err == nil || !strings.Contains(err.Error(), "уже сохранён") {
		t.Fatal("overwrite", err)
	}
	stop()
	stop = nil
	v, _ := b.store.OpenAISettings()
	if !v.Allows("local") || v.RemoteTasks || v.KeyRef == before.KeyRef || v.Harness != "kotel" {
		t.Fatal("missing independent local settings")
	}
	if now, _ := a.store.OpenAISettings(); before.Revision != now.Revision || now.Enabled {
		t.Fatal("sender changed")
	}
	if err := a.server.Disable(); err != nil {
		t.Fatal(err)
	}
	if err := keyring.Delete(keyService, before.KeyRef); err != nil {
		t.Fatal(err)
	}
	resp, err := b.openAIChat(ctx, broker.Network{}, "local", localagent.OpenAIEndpoint+v.Route, "/chat/completions", []byte(`{"model":"gpt-5-test"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}

func TestOpenAICopySealedAndSingleUse(t *testing.T) {
	_, a, b := copyPair(t)
	sender, _ := a.server.Network()
	dest, _ := b.server.Network()
	source, _ := a.store.OpenAISettings()
	for _, change := range []string{"tamper", "expired", "invalid public", "settings"} {
		id := apiID()
		r := copyRoute{dest, sender.Self, dest.Self, id}
		request := copyFrame{Step: "prepare", ID: id}
		ready := b.receiveCopy(r, request)
		if ready.Step != "ready" {
			t.Fatal("no challenge")
		}
		frame, err := a.sealCopy(copyRoute{sender, sender.Self, dest.Self, id}, source, ready.Public)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(frame)
		if strings.Contains(string(raw), "sk-fiction") {
			t.Fatal("plaintext in mailbox")
		}
		intact := frame
		switch change {
		case "tamper":
			frame.Sealed = append([]byte(nil), frame.Sealed...)
			frame.Sealed[0] ^= 1
		case "expired":
			c := b.openAI.copies.incoming[r]
			c.expires = time.Now().Add(-time.Minute)
			b.openAI.copies.incoming[r] = c
		case "invalid public":
			frame.Public = make([]byte, 32)
		case "settings":
			if _, err := b.ConfigureOpenAI(t.Context(), json.RawMessage(`{"action":"save","key":"sk-fiction","enabled":false}`)); err != nil {
				t.Fatal(err)
			}
		}
		if b.receiveCopy(r, frame).Step != "failed" || b.receiveCopy(r, intact).Step != "failed" {
			t.Fatal("accepted invalid copy or replay", change)
		}
		if v, _ := b.store.OpenAISettings(); v.Enabled || change != "settings" && v.KeyRef != "" {
			t.Fatal("changed target", change)
		}
	}
}
