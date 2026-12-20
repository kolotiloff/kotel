package localagent

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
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
