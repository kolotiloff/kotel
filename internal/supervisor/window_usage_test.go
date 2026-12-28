package supervisor

import (
	"testing"
	"time"
)

func TestUsagePeriodStartAtCalendarBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, zone, period, date, want string
	}{
		{"missing midnight", "America/Santiago", "day", "2026-09-06", "2026-09-06T01:00:00-03:00"},
		{"repeated midnight", "America/Havana", "day", "2025-11-02", "2025-11-02T00:00:00-04:00"},
		{"week spanning year", "Asia/Tokyo", "week", "2026-01-03", "2025-12-28T00:00:00+09:00"},
		{"month spanning year", "Asia/Tokyo", "month", "2026-01-03", "2025-12-05T00:00:00+09:00"},
		{"week starts on missing midnight", "America/Santiago", "week", "2026-09-12", "2026-09-06T01:00:00-03:00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			zone, err := time.LoadLocation(tc.zone)
			if err != nil {
				t.Fatal(err)
			}
			at, err := time.ParseInLocation(time.DateTime, tc.date+" 12:00:00", zone)
			if err != nil {
				t.Fatal(err)
			}
			start, err := usagePeriodStart(tc.period, at)
			if err != nil || start.Format(time.RFC3339) != tc.want {
				t.Fatalf("start = %s, %v; want %s", start.Format(time.RFC3339), err, tc.want)
			}
		})
	}
}
