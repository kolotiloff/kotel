package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

// The project computer issues a short-lived capability to the authenticated
// originating device. There is no executable, model or provider on this side.
type projectOp struct {
	Project, Text, Token string
	Seq                  int
	Call                 *localagent.ToolCall
	Close                bool
}
type projectReply struct {
	Token, State, Output string
	Failed               bool
}
type projectPrompt struct {
	ID      string `json:"id"`
	Source  string `json:"source"`
	Project string `json:"project"`
	Text    string `json:"text"`
}
type projectLease struct {
	prompt                                 projectPrompt
	self, member, device, folder, decision string
	until                                  time.Time
	seq                                    int
	files                                  localagent.TeamFiles
}
type projectAccess struct {
	sync.Mutex
	leases map[string]*projectLease
}

func (p *projectAccess) expire(self string) {
	for k, v := range p.leases {
		if self != v.self || time.Now().After(v.until) {
			delete(p.leases, k)
		}
	}
}
func (s *Supervisor) pendingProject(self string) *projectPrompt {
	p := &s.teamProjects
	p.Lock()
	defer p.Unlock()
	p.expire(self)
	var first *projectLease
	for _, v := range p.leases {
		if v.decision == "ask" && (first == nil || v.until.Before(first.until)) {
			first = v
		}
	}
	if first == nil {
		return nil
	}
	q := first.prompt
	return &q
}
func (s *Supervisor) changeProjectAccess(ch broker.TeamChannel, action, policy, id string, on bool) error {
	p := &s.teamProjects
	p.Lock()
	defer p.Unlock()
	p.expire(ch.Self)
	if action == "team-project-policy" {
		if err := s.store.SetTeamProjectPolicy(ch.Self, policy); err != nil {
			return err
		}
		clear(p.leases)
		return nil
	}
	for _, v := range p.leases {
		if v.prompt.ID == id && v.decision == "ask" && s.store.TeamProjectPolicy(ch.Self) == "ask" {
			v.decision = "deny"
			if on {
				v.decision = "allow"
			}
			return nil
		}
	}
	return core.ErrRejected
}

func (s *Supervisor) serveTeamProject(ctx context.Context, ch broker.TeamChannel, j broker.ModelProxyJob) {
	var op projectOp
	out := projectReply{State: "deny"}
	if j.ValidTeamRequest() && j.EndpointID == broker.TeamProjectEndpoint && broker.IsTeamSource(j.ProjectDevice) && j.FromPeer != "" && json.Unmarshal(j.Body, &op) == nil {
		out = s.projectOperation(ctx, ch, j, op)
	}
	if out.State == "ask" && op.Token == "" || op.Close {
		s.notifyWindowChanges()
	}
	data, _ := json.Marshal(out)
	_ = s.replyInference(ctx, ch.Network, ch.Self, j.RequestID, 200, "application/json", bytes.NewReader(data))
}
func (s *Supervisor) projectOperation(ctx context.Context, ch broker.TeamChannel, j broker.ModelProxyJob, op projectOp) projectReply {
	deny := projectReply{State: "deny"}
	p := &s.teamProjects
	p.Lock()
	defer p.Unlock()
	if ctx.Err() != nil || s.store.TeamCatalog().Channel != ch {
		return deny
	}
	p.expire(ch.Self)
	policy := s.store.TeamProjectPolicy(ch.Self)
	if policy == "deny" {
		return deny
	}
	if off, e := s.store.Paused(); off || e != nil {
		return deny
	}
	if _, updating, e := s.store.PendingUpdate(); updating || e != nil {
		return deny
	}
	if p.leases == nil {
		p.leases = make(map[string]*projectLease)
	}
	v := p.leases[op.Token]
	if op.Token != "" {
		if v == nil || v.member != j.FromPeer || v.device != j.ProjectDevice || op.Seq != v.seq+1 || op.Project != "" || op.Text != "" {
			return deny
		}
		if op.Close || v.decision == "deny" {
			delete(p.leases, op.Token)
			return deny
		}
		v.seq++
	} else {
		if op.Seq != 0 || op.Close || op.Call != nil || len(p.leases) >= 16 || !core.ValidProjectName(op.Project) || strings.TrimSpace(op.Text) == "" || len(op.Text) > 160000 {
			return deny
		}
		source := j.ProjectNetwork
		if source == "" {
			source = j.FromPeer
		}
		v = &projectLease{self: ch.Self, member: j.FromPeer, device: j.ProjectDevice, decision: policy, prompt: projectPrompt{apiID(), source + " · " + j.ProjectDevice[3:11], op.Project, op.Text}, until: time.Now().Add(5 * time.Minute)}
	}
	projects, e := s.store.Projects()
	if e != nil {
		return deny
	}
	folder := ""
	for _, project := range projects {
		if project.Name == v.prompt.Project {
			folder = project.Folder
			break
		}
	}
	canonical, e := core.CanonicalFolder(folder)
	if e != nil || canonical != folder || v.folder != "" && v.folder != folder {
		delete(p.leases, op.Token)
		return deny
	}
	if busy, e := s.store.ActiveTaskOnComputer(v.prompt.Project, ""); busy != "" || e != nil {
		delete(p.leases, op.Token)
		return deny
	}
	if op.Token == "" {
		for _, other := range p.leases {
			if other.folder == folder {
				return deny
			}
		}
		v.folder = folder
		op.Token = apiID()
		p.leases[op.Token] = v
	}
	if v.decision == "ask" {
		if op.Call != nil {
			return deny
		}
		return projectReply{Token: op.Token, State: "ask"}
	}
	if v.decision != "allow" {
		return deny
	}
	v.until = time.Now().Add(3 * time.Minute)
	reply := projectReply{Token: op.Token, State: "allow"}
	if op.Call != nil {
		result, err := v.files.Execute(folder, *op.Call)
		reply.Output = result
		if err != nil {
			reply.Output = err.Error()
			reply.Failed = true
		}
	}
	return reply
}
