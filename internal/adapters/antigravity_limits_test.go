package adapters

import (
	"strings"
	"testing"
	"time"
)

func TestAntigravityQuotaGroups(t *testing.T) {
	const reply = `{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[
	{"name":"private","buckets":[{"id":"gemini-weekly","window":"weekly","remaining_fraction":0.625,"reset_time":"2030-01-02T00:00:00Z"},
	{"id":"gemini-5h","window":"5h","remaining_fraction":1,"reset_time":"2030-01-01T01:00:00Z"}]},
	{"buckets":[{"id":"3p-weekly","window":"weekly","remaining_fraction":0,"reset_time":"2030-01-03T00:00:00Z"},
	{"id":"3p-5h","window":"5h","disabled":true,"remaining_fraction":1}]}]}}}`
	at := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	parse := func(s string) LimitState {
		t.Helper()
		l, err := ParseAntigravityLimits([]byte(s), at)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	l := parse(reply)
	if l.State != LimitOK || l.HasPercent || l.Reported != "" || len(l.Windows) != 3 || l.Windows[0].Window != "gemini-5h" || l.Windows[0].UsedPercent != 0 || l.Windows[1].UsedPercent != 37.5 || l.Windows[2].UsedPercent != 100 {
		t.Fatalf("bad split %+v", l)
	}
	if l := parse(strings.Replace(reply, "0.625", "0", 1)); l.State != LimitExhausted || !l.ResetAt.Equal(at.Add(24*time.Hour)) {
		t.Fatal(l)
	}
	if l := parse(strings.Replace(reply, "0.625", "0.05", 1)); l.State != LimitWarning {
		t.Fatal(l)
	}
	if l := parse(strings.Replace(reply, "2030-01-01", "2029-01-01", 1)); len(l.Windows) != 2 {
		t.Fatal(l)
	}
	for _, bad := range []string{strings.Replace(reply, "0.625", "1.1", 1), strings.Replace(reply, "0.625", "null", 1), strings.Replace(reply, "SUCCESS", "ERROR", 1), strings.Replace(reply, "usage", "other", 1), "{}"} {
		if _, err := ParseAntigravityLimits([]byte(bad), at); err == nil {
			t.Fatal("invalid quota accepted")
		}
	}
}
