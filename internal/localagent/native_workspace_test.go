package localagent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestNativeExchangeDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		code         int
		reason, want string
	}{
		{403, "", "отклонил"},
		{409, "", "Сессия"},
		{502, "interrupted", "прервано"},
		{502, "private", "по сети Котла"},
		{503, "", "связаться"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set(ModelGatewayHeader, "transport")
			w.Header().Set(ModelGatewayReasonHeader, tc.reason)
			w.WriteHeader(tc.code)
			fmt.Fprint(w, "private content")
		}))
		_, err := nativeExchange(t.Context(), EndpointConfig{BaseURL: srv.URL, APIKey: "private"}, NativeExchange{})
		srv.Close()
		if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), fmt.Sprintf("HTTP %d", tc.code)) || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), srv.URL) {
			t.Errorf("unexpected diagnostic for %d: %v", tc.code, err)
		}
	}
}

func TestNativeExchangeTransportPrivacy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected request") }))
	srv.Close()
	ep := EndpointConfig{BaseURL: srv.URL + "/proxy/private", APIKey: "secret"}
	expired, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	for _, ctx := range []context.Context{expired, t.Context()} {
		_, err := nativeExchange(ctx, ep, NativeExchange{})
		if err == nil || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), srv.URL) || errors.Is(err, context.DeadlineExceeded) != (ctx == expired) {
			t.Errorf("unexpected transport error: %v", err)
		}
	}
}

func TestNativeLostResponseOnlyQueriesCache(t *testing.T) {
	for _, seq := range []uint64{0, 1, 2} {
		var requests atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req NativeExchange
			if json.NewDecoder(r.Body).Decode(&req) != nil {
				t.Error("bad request")
			}
			requests.Add(1)
			if req.Recover {
				if req.Output != "" || req.ResultID != "" || req.Brief != "" || req.Sequence != 2 {
					t.Error("replayed work")
				}
				fmt.Fprint(w, `{"sequence":2,"final":"received"}`)
				return
			}
			w.Header().Set(ModelGatewayHeader, "transport")
			w.WriteHeader(502)
		}))
		reply, err := nativeTurn(t.Context(), EndpointConfig{BaseURL: srv.URL, APIKey: "private"}, NativeExchange{Session: "test", Sequence: seq, ResultID: "tool", Output: "value"})
		srv.Close()
		if seq == 2 {
			if err != nil || reply.Final != "received" || requests.Load() != 2 {
				t.Fatal(reply, err, requests.Load())
			}
		} else if err == nil || requests.Load() != 1 {
			t.Fatal("unexpected recovery", err, requests.Load())
		}
	}
}

func TestNativeDeliversPendingToolResult(t *testing.T) {
	for _, lateOriginal := range []bool{false, true} {
		t.Run(fmt.Sprintf("late original %t", lateOriginal), func(t *testing.T) {
			var uploads, lookups atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req NativeExchange
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Session != "fixture" || req.Sequence != 2 || req.Brief != "" {
					t.Errorf("unexpected turn: %+v, %v", req, err)
					return
				}
				if req.Recover {
					if req.ResultID != "" || req.Output != "" || req.NotesPending || req.ExpectedResultID == nil || *req.ExpectedResultID != "tool" {
						t.Error("lookup did not just check the expected tool result")
					}
					if lookups.Add(1) == 1 {
						_ = json.NewEncoder(w).Encode(NativeReply{Sequence: 2, TurnPending: true})
					} else {
						_ = json.NewEncoder(w).Encode(NativeReply{Sequence: 2, Final: "received"})
					}
					return
				}
				if req.ResultID != "tool" || req.Output != "result" || !req.NotesPending || req.ExpectedResultID != nil {
					t.Error("changed the original tool result")
				}
				if uploads.Add(1) == 1 {
					w.Header().Set(ModelGatewayHeader, "transport")
					w.WriteHeader(http.StatusBadGateway)
				} else if lateOriginal {
					w.WriteHeader(http.StatusConflict)
					fmt.Fprint(w, `{"error":{"message":"Неверный номер запроса"}}`)
				} else {
					_ = json.NewEncoder(w).Encode(NativeReply{Sequence: 2, Final: "received"})
				}
			}))
			defer srv.Close()
			result := NativeExchange{Session: "fixture", Sequence: 2, ResultID: "tool", Output: "result", NotesPending: true}
			reply, err := nativeTurn(t.Context(), EndpointConfig{BaseURL: srv.URL, APIKey: "fixture"}, result)
			wantLookups := int32(1)
			if lateOriginal {
				wantLookups++
			}
			if err != nil || reply.Final != "received" || uploads.Load() != 2 || lookups.Load() != wantLookups {
				t.Fatalf("unexpected recovery: %+v, %v, %d uploads, %d lookups", reply, err, uploads.Load(), lookups.Load())
			}
		})
	}
}
