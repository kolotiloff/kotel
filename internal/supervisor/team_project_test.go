package supervisor

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

func TestTeamProjectAgent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX CLI fixture")
	}
	for _, provider := range []string{"codex", "claude", "antigravity", "cursor"} {
		t.Run(provider, func(t *testing.T) {
			isolateUser(t)
			ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
			defer cancel()
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			ga, a := pairedModelComputers(t, ctx)
			gb, b := pairedModelComputers(t, ctx)
			created, e := ga.Server(ctx, "team-create", json.RawMessage(`{"name":"Studio"}`))
			must(e)
			raw, _ := json.Marshal(map[string]string{"code": created.(serverView).Team.Invitation})
			_, e = gb.Server(ctx, "team-join", raw)
			must(e)
			if provider == "codex" {
				must(core.ActivateProjectStorage(ctx, filepath.Join(a.root, dbName)))
				a.store = mustStore(t, a.root)
				t.Cleanup(func() { a.store.Close() })
				a.networkRound(ctx)
			}
			model := fixtureWorkspaceHost(t, a, provider, strings.ReplaceAll(nativeScript, "PROVIDER", provider))
			must(b.store.RemoveComputerAgent("codex"))
			ch, serving := b.syncTeamSources(ctx)
			if !serving || b.store.TeamProjectPolicy(ch.Self) != "ask" {
				t.Fatal("wrong initial policy")
			}
			a.syncTeamSources(ctx)
			if !a.store.TeamCatalog().OffersProject(ch.Self, "Game") || len(a.store.TeamCatalog().Sources) > 0 {
				t.Fatal("wrong workspace")
			}
			req := core.StartTaskRequest{Computer: ch.Self, Project: "Game", ByOwner: true, Text: "inspect", Provider: provider, Model: model, OpID: "team-own", AgentComputer: "local", Access: "standard"}
			bad := req
			bad.Access = "full"
			if _, _, err := a.store.StartTask(bad); err == nil {
				t.Fatal("full access")
			}
			bad = req
			bad.AgentComputer = ch.Self
			if _, _, err := a.store.StartTask(bad); err == nil {
				t.Fatal("borrowed subscription")
			}
			id, e := a.OwnerStartWithAgentHost(req)
			must(e)
			if duplicate, created, e := a.store.StartTask(req); e != nil || duplicate != id || created {
				t.Fatal("dedup", e)
			}
			intents, e := a.store.NextTaskRunIntents(2)
			must(e)
			if len(intents) != 1 {
				t.Fatalf("no unique intent %v", intents)
			}
			run, task, e := a.store.BeginTaskRun(intents[0], "fixture")
			must(e)
			if task.TeamRefusal != "" || task.Folder != "" || task.FullAccess || task.AgentHost() != "local" {
				t.Fatal("unexpected launch")
			}
			cfg, e := a.teamAgentLaunch(task)
			must(e)
			t.Setenv(teamRunEnv, cfg)
			path, e := a.store.WorkerTaskDatabase(filepath.Join(a.root, dbName), id)
			must(e)
			worker, settings, e := core.OpenLocalTaskRun(ctx, path, run.ID)
			must(e)
			worker.Close()
			if settings.Folder != "" {
				t.Fatal("local folder leaked into team launch")
			}
			snap := settings.Snapshot
			url, token, e := a.EnsureModelProxyLoopback()
			must(e)
			defer a.closeModelProxy()
			done := make(chan struct{})
			go func() { defer close(done); b.pollTeamSources(ctx, ch) }()
			defer func() { cancel(); <-done; b.bg.Wait() }()
			snap.Endpoint.BaseURL = url + "/proxy/" + ch.Self + "/" + broker.TeamProjectEndpoint
			snap.Endpoint.APIKey = token
			folder := filepath.Join(b.root, "game")
			must(os.WriteFile(filepath.Join(folder, "source.txt"), []byte("original"), 0600))
			start := func(session string) <-chan error {
				result := make(chan error, 1)
				go func() {
					opts := localagent.RunOptions{TeamRun: RunTeamAgent, Snapshot: snap, SessionID: session, InitialUser: "inspect", Workspace: filepath.Join(a.root, "game"), JournalPath: filepath.Join(a.root, session+".jsonl")}
					_, e := localagent.Run(ctx, opts)
					result <- e
				}()
				return result
			}
			decide := func(done <-chan error, allow bool) {
				for {
					q := b.pendingProject(ch.Self)
					if q != nil {
						if q.Text != "inspect" || q.Project != "Game" {
							t.Fatal("wrong prompt")
						}
						body, _ := json.Marshal(map[string]any{"revision": ch.Self, "request_id": q.ID, "on": allow})
						_, e := b.Server(ctx, "team-project-decide", body)
						must(e)
						return
					}
					select {
					case e := <-done:
						t.Fatal("premature exit", e)
					case <-ctx.Done():
						t.Fatal(ctx.Err())
					case <-time.After(15 * time.Millisecond):
					}
				}
			}
			if provider == "codex" {
				denial := start("denial")
				decide(denial, false)
				if <-denial == nil {
					t.Fatal("rejected launch")
				}
				if _, e := os.Stat(filepath.Join(folder, "answer.txt")); !os.IsNotExist(e) {
					t.Fatal("changed before approval")
				}
			}
			if provider == "cursor" {
				must(b.changeProjectAccess(ch, "team-project-policy", "allow", "", false))
			}
			accepted := start("accepted")
			if provider != "cursor" {
				decide(accepted, true)
			}
			must(<-accepted)
			data, e := os.ReadFile(filepath.Join(folder, "answer.txt"))
			must(e)
			if string(data) != "done" {
				t.Fatal("wrong result")
			}
			if _, e := os.Stat(filepath.Join(a.root, "game", "answer.txt")); !os.IsNotExist(e) {
				t.Fatal("agent edited sender's files")
			}
			// Exercise the grant independently of CLI cleanup and normal close.
			must(b.changeProjectAccess(ch, "team-project-policy", "allow", "", false))
			j := broker.ModelProxyJob{FromPeer: "fixture-member", ProjectDevice: a.store.TeamCatalog().Channel.Self}
			lease := b.projectOperation(ctx, ch, j, projectOp{Project: "Game", Text: "inspect"})
			if lease.State != "allow" || lease.Token == "" {
				t.Fatal("missing lease")
			}
			op := projectOp{Token: lease.Token, Seq: 1}
			other := j
			other.ProjectDevice = ch.Self
			if b.projectOperation(ctx, ch, other, op).State != "deny" {
				t.Fatal("wrong device")
			}
			other = j
			other.FromPeer = "someone-else"
			if b.projectOperation(ctx, ch, other, op).State != "deny" {
				t.Fatal("wrong member")
			}
			if b.projectOperation(ctx, ch, j, op).State != "allow" || b.projectOperation(ctx, ch, j, op).State != "deny" {
				t.Fatal("invalid replay handling")
			}
			must(b.changeProjectAccess(ch, "team-project-policy", "deny", "", false))
			op.Seq++
			if b.projectOperation(ctx, ch, j, op).State != "deny" {
				t.Fatal("revoked grant")
			}
			b.syncTeamSources(ctx)
			a.syncTeamSources(ctx)
			if a.store.TeamCatalog().OffersProject(ch.Self, "Game") {
				t.Fatal("withdrawn folder still visible")
			}
			if _, e := a.teamAgentLaunch(task); e == nil {
				t.Fatal("stale grant")
			}
		})
	}
}
