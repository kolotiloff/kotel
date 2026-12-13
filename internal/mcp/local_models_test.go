package mcp

import (
	"context"
	"testing"
)

func TestCoordinatorLocalModelToolsRegistered(t *testing.T) {
	c := &coordinator{}
	tools := coordinatorTools()
	want := map[string]bool{
		"set_local_model_access": false,
		"install_harness":        false,
		"list_local_models":      false,
		"unload_local_model":     false,
		"load_local_model":       false,
	}
	for _, tool := range tools {
		if name, ok := tool["name"].(string); ok {
			if _, tracked := want[name]; tracked {
				want[name] = true
			}
		}
	}
	for name, seen := range want {
		if !seen {
			t.Fatalf("expected MCP coordinator tool %q to be registered", name)
		}
	}

	if _, err := c.unloadLocalModel(context.Background(), "", "", false); err == nil {
		t.Fatalf("expected unloadLocalModel with empty model_id to return error")
	}
	if _, err := c.loadLocalModel(context.Background(), "", ""); err == nil {
		t.Fatalf("expected loadLocalModel with empty model_id to return error")
	}
}
