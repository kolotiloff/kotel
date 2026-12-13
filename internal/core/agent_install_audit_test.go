package core

import (
	"path/filepath"
	"testing"
)

func TestInstallNeedsVersionAndSingleClaim(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "store.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	id, err := s.RequestAgentInstall("", "codex")
	if err != nil {
		t.Fatal(err)
	}
	if again, err := s.RequestAgentInstall("", "codex"); err != nil || id != again {
		t.Fatal(again, err)
	}
	req, err := s.ClaimAgentInstallRequest("")
	if err != nil || req.ID != id {
		t.Fatal(req, err)
	}
	if err := s.ReplyAgentInstall(req, "installed", "", ""); err != nil {
		t.Fatal(err)
	}
	status, err := s.AgentInstallStatus(id)
	if err != nil || status.CLIRegistered || status.State != "unknown" || status.Reason != "version_unavailable" {
		t.Fatal(status, err)
	}
}
