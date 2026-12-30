package adapters

import (
	"context"
	"encoding/json"
	"testing"
)

func TestProjectChatSessionAcrossGatewayVersions(t *testing.T) {
	var session ProjectChatSession
	const first = `{"action":"inbox"}`
	check := func(args, wantVersion, response string) map[string]any {
		t.Helper()
		raw, err := session.Call(t.Context(), json.RawMessage(args), func(_ context.Context, in json.RawMessage) (json.RawMessage, error) {
			var q map[string]any
			if err := json.Unmarshal(in, &q); err != nil {
				t.Fatal(err)
			}
			got, _ := q["known_roster"].(string)
			if got != wantVersion || q["include_people"] != nil {
				t.Fatalf("unexpected request %v", q)
			}
			return json.RawMessage(response), nil
		})
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		if err = json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		if _, ok := out["roster_version"]; ok {
			t.Fatal("transport version exposed to worker")
		}
		return out
	}
	full := `{"roster_version":"one","people":[{"id":"worker"}]}`
	check(first, "", full)
	check(first, "one", `{"roster_version":"one","messages":[]}`)
	// Reconnecting to an older gateway supplies the normal roster each time.
	if check(first, "one", `{"people":[{"id":"worker"}]}`)["people"] == nil {
		t.Fatal("legacy roster lost")
	}
	check(first, "", full)
	check(`{"action":"history","include_people":true,"known_roster":"other"}`, "", full)
}
