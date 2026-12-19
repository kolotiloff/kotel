package localagent

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
