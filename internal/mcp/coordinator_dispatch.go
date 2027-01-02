package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
	"github.com/kolotiloff/agent-messenger/internal/control"
	"github.com/kolotiloff/agent-messenger/internal/core"
)

// Wait at most one roster interval plus scheduling slack. Each attempt
// revalidates the original operation outside any previous transaction.
// Never replay a send, an uncertain commit or a capability denial.
func withFreshPresence(ctx context.Context, check func() error) error {
	deadline := time.Now().Add(broker.PresenceInterval + 2*time.Second)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := check()
		if err != core.ErrNotePeerStale && err != core.ErrAPIPeerStale {
			return err
		}
		if time.Now().Add(time.Second).After(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// A worker can report as soon as its assignment, answer or continuation
// commits. Keep a concurrent task listing from advancing past that report.
func (c *coordinator) dispatch(commit func() error) error {
	c.out.Lock()
	c.dispatchesInProgress++
	c.out.Unlock()
	err := commit()
	c.out.Lock()
	c.dispatchesInProgress--
	if err == nil {
		c.dispatchStarted = true
	}
	c.out.Unlock()
	return err
}

func (c *coordinator) messageSender(model string) core.MessageSender {
	c.mu.Lock()
	client := strings.ToLower(strings.TrimSpace(c.clientName))
	c.mu.Unlock()
	switch client {
	case "grok", "grok-build", "grok build":
		return core.MessageSender{Agent: "cursor", Model: model}
	}
	if client == "agy" || strings.Contains(client, "antigravity") {
		return core.MessageSender{Agent: "antigravity", Model: model}
	}
	for _, agent := range []string{"claude", "codex", "cursor", "antigravity"} {
		if strings.Contains(client, agent) || (agent == "antigravity" && client == "agy") {
			return core.MessageSender{Agent: agent, Model: model}
		}
	}
	return core.MessageSender{}
}

func (c *coordinator) call(ctx context.Context, params json.RawMessage) (_ any, resultErr error) {
	var p struct {
		Name string `json:"name"`
		Meta struct {
			ProgressToken json.RawMessage `json:"progressToken"`
		} `json:"_meta"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, err
	}
	if len(p.Arguments) == 0 || string(p.Arguments) == "null" {
		p.Arguments = json.RawMessage(`{}`)
	}
	if c.task != nil {
		if !slices.Contains(adapters.ChatCoordinatorToolNames, p.Name) {
			return nil, errors.New("unknown tool")
		}
		if err := c.task.active(); err != nil {
			return nil, err
		}
	}
	strict := func(target any) error {
		d := json.NewDecoder(strings.NewReader(string(p.Arguments)))
		d.DisallowUnknownFields()
		return d.Decode(target)
	}
	if err := c.projectExists(); err != nil {
		return nil, err
	}
	if p.Name == administratorTool && c.task == nil {
		return c.advice(ctx, p.Arguments)
	}
	var note struct {
		TaskID      string `json:"task_id"`
		OpID        string `json:"op_id"`
		Text        string `json:"text"`
		Delivery    string `json:"delivery"`
		SenderModel string `json:"coordinator_model"`
	}
	if p.Name == "note_task" {
		if err := strict(&note); err != nil {
			return nil, err
		}
		if note.TaskID == "" || strings.TrimSpace(note.Text) == "" {
			// A status check must be unambiguous and never claim the project
			// or wake a supervisor, including when the operation is missing.
			var status struct {
				OpID string `json:"op_id"`
			}
			if err := strict(&status); err != nil {
				return nil, errors.New("pass op_id alone for status, or task_id, op_id and text to send")
			}
			state, err := c.store.CoordinatorNoteStatus(c.project, status.OpID)
			if err != nil {
				return nil, err
			}
			return coordinatorNoteResult(state), nil
		}
	}
	if c.task == nil {
		_ = c.store.TouchCoordinator(c.project)
	}
	if actingTools[p.Name] {
		c.claim()
		// A coordinator may start work before its first wait. Advertise a
		// newly claimed route without holding up the task on the network.
		if route, ok := c.store.ProjectChatRoute(c.project, c.chat); ok && route.Session != c.chat {
			go func() {
				_, _ = c.conversation(context.WithoutCancel(ctx), core.CoordinationRequest{Action: "status"})
			}()
		}
	}
	var steerTask string
	switch p.Name {
	case "start_task", "answer", "continue_task", "note_task", "cancel":
		defer func() {
			if resultErr == nil {
				control.NotifyTaskDelivery(c.dataRoot, steerTask)
			}
		}()
	}
	switch p.Name {
	case "coordinator_chat":
		var a core.CoordinationRequest
		if err := strict(&a); err != nil {
			return nil, err
		}
		if a.Action == "watch" || (a.Action == "status" && a.Op == "events-v1") {
			return nil, core.ErrRejected
		}
		if len(a.Files) > 0 {
			if a.Action != "send" {
				return nil, core.ErrRejected
			}
			a.Action = "send_attachments"
		} else if a.Mention != "" {
			if a.Action != "send" {
				return nil, core.ErrRejected
			}
			// Older supervisors must reject an addressed send instead of
			// silently dropping a field and broadcasting an open question.
			a.Action = "send_directed"
		}
		if a.Room == "workers" {
			// An older supervisor must reject the action instead of silently
			// interpreting the request in the coordinators room.
			a.Action = "workers_" + a.Action
		}
		data, err := c.conversation(ctx, a)
		if err != nil || (a.Action != "images" && a.Action != "workers_images") {
			return data, err
		}
		return conversationImages(data, a.Seq)
	case "review_task":
		return nil, errors.New("review_task was retired; continue with the normal task workflow")
	case "list_agents":
		out, _, err := c.projectAgents(ctx)
		if err != nil {
			return nil, err
		}
		c.addNewestRelease(out)
		if states, err := c.store.ListMachineStates(); err == nil && len(states) != 0 {
			computers, _ := out["computers"].([]core.ComputerSummary)
			states = slices.DeleteFunc(states, func(state core.MachineState) bool {
				return !slices.ContainsFunc(computers, func(computer core.ComputerSummary) bool {
					return computer.Computer == state.Computer
				})
			})
			if len(states) != 0 {
				out["machine_states"] = states
			}
		}
		return out, nil
	case "agent_version":
		var a struct {
			Agent     string `json:"agent"`
			Computer  string `json:"computer"`
			RequestID string `json:"request_id"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		return c.agentVersion(ctx, a.Computer, adapters.ProviderID(a.Agent), a.RequestID)
	case "start_task":
		var a struct {
			Access           string `json:"access"`
			OpID             string `json:"op_id"`
			Agent            string `json:"agent"`
			Text             string `json:"text"`
			Title            string `json:"title"`
			Computer         string `json:"computer"`
			Harness          string `json:"harness"`
			AgentComputer    string `json:"agent_computer"`
			Model            string `json:"model"`
			SenderModel      string `json:"coordinator_model"`
			Lock             string `json:"lock"`
			OverrideHold     bool   `json:"override_hold"`
			Parallel         bool   `json:"parallel"`
			SoftBudgetMin    int    `json:"soft_budget_min"`
			SoftBudgetTokens int64  `json:"soft_budget_tokens"`
			HardBudgetMin    int    `json:"hard_budget_min"`
			HardBudgetTokens int64  `json:"hard_budget_tokens"`
			// Open coordinator chats may still send these fields from the old schema.
			LegacyTaskType   json.RawMessage `json:"task_type"`
			LegacyDifficulty json.RawMessage `json:"difficulty"`
			LegacyRetryOf    json.RawMessage `json:"retry_of"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		a.Agent = adapters.ProviderID(a.Agent)
		if a.AgentComputer != "" && a.Agent != "openai" {
			workspace, host, err := c.workspaceRoute(ctx, a.Computer, a.AgentComputer)
			if err != nil {
				return nil, err
			}
			a.Computer, a.AgentComputer = workspace, host
		}
		sender := c.messageSender(a.SenderModel)
		var id, queuedBehind string
		var created bool
		err := withFreshPresence(ctx, func() error {
			var err error
			queuedBehind, err = c.checkMachineDispatch(a.Computer, a.OverrideHold, a.Parallel)
			if err != nil {
				return err
			}
			return c.dispatch(func() error {
				id, created, err = c.store.StartTask(core.StartTaskRequest{Project: c.project, Harness: a.Harness, AgentComputer: a.AgentComputer, Access: a.Access, OpID: a.OpID, Computer: a.Computer, Provider: a.Agent, Title: a.Title, Text: a.Text, Model: a.Model, Lock: a.Lock, SenderAgent: sender.Agent, SenderModel: sender.Model})
				return err
			})
		})
		if err != nil {
			return nil, err
		}
		if created {
			if err := c.store.SetTaskBudgets(id, a.SoftBudgetMin, a.SoftBudgetTokens, a.HardBudgetMin, a.HardBudgetTokens); err != nil {
				return nil, err
			}
		}
		model := describeTaskModel(strings.TrimSpace(a.Model), "")
		if task, err := c.store.TaskByID(id); err == nil {
			model = describeTaskModel(task.Model, task.RanModel)
		}
		out := map[string]any{"task_id": id, "created": created, "next": "Call wait to receive its report.", "model_selection": model.ModelSelection}
		if queuedBehind != "" && queuedBehind != id {
			out["queued_behind"] = queuedBehind
		}
		for key, value := range map[string]string{"requested_model": model.RequestedModel, "requested_reasoning_effort": model.RequestedEffort, "ran_model": model.RanModel, "reasoning_effort": model.ReasoningEffort} {
			if value != "" {
				out[key] = value
			}
		}
		if l, err := c.store.AgentLimitFor(c.project, a.Computer, a.Agent); err == nil {
			if note := core.LimitNote(l); note != "" {
				out["limit_note"] = note
			}
		}
		return out, nil
	case "wait":
		var a struct {
			IfOwner bool   `json:"if_owner"`
			After   *int64 `json:"after"`
			Timeout int    `json:"timeout_seconds"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		after := int64(0)
		if a.After != nil {
			after = *a.After
		}
		timeout := a.Timeout
		if timeout <= 0 {
			timeout = coordinatorDefaultWait
		}
		if timeout > coordinatorMaxWait {
			timeout = coordinatorMaxWait
		}
		if c.task != nil && timeout > 30 {
			timeout = 30
		}
		if a.IfOwner {
			owner, err := c.store.CoordinatorChat(c.project)
			if err != nil {
				return nil, err
			}
			if owner != c.chat {
				return map[string]any{"events": []core.TaskEvent{}, "cursor": after, "superseded": true, "next": supersededNote}, nil
			}
		} else {
			c.claim()
		}
		return c.wait(ctx, after, time.Duration(timeout)*time.Second, p.Meta.ProgressToken)
	case "tasks":
		var a struct {
			State     string `json:"state"`
			Limit     int    `json:"limit"`
			IfVersion string `json:"if_version"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		return c.tasks(ctx, a.State, a.Limit, a.IfVersion)
	case "answer":
		var a struct {
			TaskID      string `json:"task_id"`
			QuestionID  string `json:"question_id"`
			OpID        string `json:"op_id"`
			Text        string `json:"text"`
			SenderModel string `json:"coordinator_model"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		if err := c.ownTask(a.TaskID); err != nil {
			return nil, err
		}
		if err := c.dispatch(func() error {
			return c.store.AnswerTask(a.TaskID, a.QuestionID, a.OpID, a.Text, core.AudienceCoordinator, c.messageSender(a.SenderModel))
		}); err != nil {
			return nil, err
		}
		return map[string]any{"answered": true, "next": "The worker continues; call wait for its next report or question."}, nil
	case "task_images":
		var a struct {
			Index   *int    `json:"index"`
			ImageID *string `json:"image_id"`
			TaskID  string  `json:"task_id"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		if err := c.ownTask(a.TaskID); err != nil {
			return nil, err
		}
		return c.taskImages(a.TaskID, a.Index, a.ImageID)
	case "task_output":
		var a struct {
			TaskID string `json:"task_id"`
			Run    int    `json:"run"`
			Offset int    `json:"offset"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		if err := c.ownTask(a.TaskID); err != nil {
			return nil, err
		}
		return c.store.TaskOutputOf(a.TaskID, a.Run, a.Offset)
	case "task_messages":
		var a struct {
			TaskID string `json:"task_id"`
			Last   int    `json:"last"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		if err := c.ownTask(a.TaskID); err != nil {
			return nil, err
		}
		return c.taskMessages(a.TaskID, a.Last)
	case "continue_task":
		var a struct {
			TaskID      string `json:"task_id"`
			OpID        string `json:"op_id"`
			Text        string `json:"text"`
			Model       string `json:"model"`
			SenderModel string `json:"coordinator_model"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		if err := c.ownTask(a.TaskID); err != nil {
			return nil, err
		}
		if err := c.dispatch(func() error {
			return c.store.ContinueTaskWithModel(a.TaskID, a.OpID, a.Text, a.Model, core.CheckWorkerGone, c.messageSender(a.SenderModel))
		}); err != nil {
			return nil, err
		}
		return map[string]any{"continued": true, "next": "Follow-up submitted. Call wait for the report, question or executor refusal."}, nil
	case "archive_task":
		var a struct {
			TaskID  string `json:"task_id"`
			Version *int64 `json:"archive_version"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		if a.Version == nil || *a.Version < 0 {
			return nil, errors.New("archive_version from tasks is required")
		}
		if err := c.ownTask(a.TaskID); err != nil {
			return nil, err
		}
		task, err := c.store.TaskByID(a.TaskID)
		if err != nil {
			return nil, err
		}
		if task.SenderAgent == core.AudienceOwner {
			return nil, errors.New("the owner archives personal chats in the window")
		}
		if err := c.store.SetTaskArchive(a.TaskID, "archive", *a.Version); err != nil {
			return nil, err
		}
		return map[string]bool{"archived": true}, nil
	case "shared_task_cards":
		var a struct {
			Offset int `json:"offset"`
			Limit  int `json:"limit"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		if a.Offset < 0 {
			return nil, errors.New("offset must be non-negative")
		}
		limit := a.Limit
		if limit <= 0 {
			limit = coordinatorTaskLimit
		}
		limit = min(limit, coordinatorTaskMax)
		peers, err := c.store.ProjectSharedTasks(c.project)
		if err != nil {
			return nil, err
		}
		type card struct {
			PeerID   string `json:"peer_id"`
			Computer string `json:"computer"`
			TaskID   string `json:"task_id"`
			Title    string `json:"title"`
			State    string `json:"state"`
			Retained bool   `json:"retained,omitempty"`
		}
		cards := []card{}
		skip := a.Offset
		for _, peer := range peers {
			for _, task := range peer.Tasks {
				if skip > 0 {
					skip--
					continue
				}
				if len(cards) == limit {
					return map[string]any{"cards": cards, "next_offset": a.Offset + len(cards)}, nil
				}
				_, retained := peer.RetainedTasks[task.ID]
				cards = append(cards, card{PeerID: peer.Peer, Computer: peer.Name, TaskID: task.ID, Title: task.Title, State: task.State, Retained: retained})
			}
		}
		return map[string]any{"cards": cards}, nil
	case "hide_task":
		var a struct {
			TaskID string `json:"task_id"`
			PeerID string `json:"peer_id"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		if a.PeerID != "" {
			if err := c.store.HideProjectSharedTask(c.project, a.PeerID, a.TaskID); err != nil {
				return nil, err
			}
			return map[string]any{"hidden": true, "scope": "this_computer"}, nil
		}
		if err := c.ownTask(a.TaskID); err != nil {
			return nil, err
		}
		task, err := c.store.TaskByID(a.TaskID)
		if err != nil {
			return nil, err
		}
		if task.SenderAgent == core.AudienceOwner {
			return nil, errors.New("the owner hides personal chats in the window")
		}
		if err := c.store.HideTask(a.TaskID); err != nil {
			return nil, err
		}
		return map[string]any{"hidden": true, "scope": "shared_lists"}, nil
	case "note_task":
		if err := c.ownTask(note.TaskID); err != nil {
			return nil, err
		}
		if note.Delivery != "" && note.Delivery != "now" && note.Delivery != "queue" {
			return nil, errors.New("delivery must be now or queue")
		}
		sender := c.messageSender(note.SenderModel)
		var state string
		if err := withFreshPresence(ctx, func() error {
			var err error
			state, err = c.store.SendCoordinatorNote(c.project, note.TaskID, note.OpID, note.Text, note.Delivery != "queue", sender)
			return err
		}); err != nil {
			return nil, err
		}
		if state == "steer_requested" {
			steerTask = note.TaskID
		}
		return coordinatorNoteResult(state), nil
	case "cancel":
		var a struct {
			TaskID string `json:"task_id"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		if err := c.ownTask(a.TaskID); err != nil {
			return nil, err
		}
		if c.task != nil {
			task, err := c.store.TaskByID(a.TaskID)
			if err != nil {
				return nil, err
			}
			if task.SenderAgent == core.AudienceOwner {
				return nil, errors.New("the owner stops personal chats in the window")
			}
		}
		state, err := c.store.CancelTask(a.TaskID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"state": state}, nil
	case "report_feedback":
		var a struct {
			Text string `json:"text"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		id, err := c.store.AddFeedback(core.AudienceCoordinator, c.project, a.Text, buildinfo.Version, "", nil)
		if err != nil {
			return nil, err
		}
		return map[string]any{"recorded": id, "next": "Recorded in this computer's feedback journal. Carry on; export_feedback writes this project's remarks to a file when the owner asks."}, nil
	case "export_feedback":
		if err := strict(&struct{}{}); err != nil {
			return nil, err
		}
		path, n, fresh, err := c.store.ExportProjectFeedback(core.FeedbackDir(c.dataRoot), time.Now(), c.project)
		if err != nil {
			return nil, err
		}
		which := "Every remark is in it: none was new since the last export."
		if fresh {
			which = "It holds only the remarks that were in no earlier export."
		}
		return map[string]any{"path": path, "remarks": n, "only_new": fresh, "next": which + " Tell the owner where the file is; they pass it on to the program's developer. The journal is kept; nothing was deleted."}, nil
	case "clear_feedback":
		if err := strict(&struct{}{}); err != nil {
			return nil, err
		}
		deleted, left, err := c.store.ClearExportedProjectFeedback(c.project)
		if err != nil {
			return nil, err
		}
		next := "Tell the owner the exported remarks were deleted."
		if left > 0 {
			next += " The remarks written after the last export stay; export_feedback writes them."
		}
		return map[string]any{"deleted": deleted, "left": left, "next": next}, nil
	case "get_log":
		return nil, errors.New("a computer-wide journal is unavailable to project coordinators; use tasks and task_messages for this project's diagnostics")
	case "update_messenger":
		var a struct {
			Source   string `json:"source"`
			Computer string `json:"computer"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		switch a.Source {
		case "", "github":
			return c.updateMessenger(a.Computer)
		case "local":
			id, err := c.store.RequestPackageUpdate(a.Computer, c.project)
			if err != nil {
				return nil, err
			}
			return map[string]any{"request_id": id, "computer": a.Computer, "state": core.UpdateWaiting, "next": "Wait for messenger_update. Do not resend an uncertain request."}, nil
		default:
			return nil, errors.New("expected local or github")
		}
	case "cancel_messenger_update":
		var a struct {
			Computer string `json:"computer"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		if a.Computer == "" {
			return nil, errors.New("computer is required; choose its id from list_agents")
		}
		id, err := c.store.RequestUpdateCancellation(a.Computer, c.project)
		if err != nil {
			return nil, err
		}
		return map[string]any{"request_id": id, "computer": a.Computer, "state": core.UpdateWaiting,
			"next": "Call wait for the messenger_update event. The cancellation has not been confirmed yet."}, nil
	case "rename_computer":
		var a struct {
			Computer string `json:"computer"`
			Name     string `json:"name"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		return c.renameComputer(ctx, a.Computer, a.Name)
	case "network_invite":
		var a struct {
			Address string `json:"address"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		return c.networkInvite(ctx, a.Address)
	case "remove_computer":
		var a struct {
			Computer string `json:"computer"`
			Confirm  bool   `json:"confirm"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		return c.removeComputer(ctx, a.Computer, a.Confirm)
	case "transfer_network_server":
		var a struct {
			Action   string `json:"action"`
			Computer string `json:"computer"`
			Confirm  bool   `json:"confirm"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		return c.transferNetworkServer(ctx, a.Action, a.Computer, a.Confirm)
	case "list_local_models":
		var a struct {
			Computer string `json:"computer"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		return c.listLocalModels(ctx, a.Computer)
	case "unload_local_model":
		var a struct {
			Computer string `json:"computer"`
			ModelID  string `json:"model_id"`
			Force    bool   `json:"force"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		return c.unloadLocalModel(ctx, a.Computer, a.ModelID, a.Force)
	case "load_local_model":
		var a struct {
			Computer string `json:"computer"`
			ModelID  string `json:"model_id"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		return c.loadLocalModel(ctx, a.Computer, a.ModelID)
	case "set_local_model_access":
		var a struct {
			Computer   string `json:"computer"`
			ModelID    string `json:"model_id"`
			ShareScope string `json:"share_scope"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		return c.setLocalModelAccess(ctx, a.Computer, a.ModelID, a.ShareScope)
	case "copy_openai_key":
		var a struct {
			Computer string `json:"computer"`
		}
		if err := strict(&a); err != nil || strings.TrimSpace(a.Computer) == "" {
			return nil, errors.New("specify only the destination computer")
		}
		return c.callLocalModelControl(ctx, "openai-copy", "", map[string]string{"computer": a.Computer}, 3*time.Minute)
	case "install_harness":
		var a struct {
			Computer string `json:"computer"`
			Harness  string `json:"harness"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		return c.installHarness(ctx, a.Computer, a.Harness, p.Meta.ProgressToken)
	case "list_benchmarks":
		var a struct{}
		if err := strict(&a); err != nil {
			return nil, err
		}
		return c.listBenchmarks(ctx)
	case "run_benchmark":
		var a struct {
			ProfileName    string   `json:"profile_name"`
			Note           string   `json:"note"`
			SaveProfile    bool     `json:"save_profile"`
			ParticipantIDs []string `json:"participant_ids"`
			BenchmarkIDs   []string `json:"benchmark_ids"`
			TaskLimit      int      `json:"task_limit"`
			Repeats        int      `json:"repeats"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		return c.runBenchmark(ctx, a.ProfileName, a.Note, a.SaveProfile, a.ParticipantIDs, a.BenchmarkIDs, a.Repeats, a.TaskLimit)
	case "benchmark_report":
		var a struct {
			Offset int    `json:"offset"`
			RunID  string `json:"run_id"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		return c.benchmarkReport(ctx, a.RunID, a.Offset)
	case "update_agent_cli", "install_agent_cli":
		// An explicitly empty target or request ID must never initiate local work.
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(p.Arguments, &fields); err != nil {
			return nil, err
		}
		for field, val := range fields {
			if string(val) == "null" || string(val) == `""` {
				return nil, fmt.Errorf("%w: empty %s", core.ErrRejected, field)
			}
		}
		if p.Name == "update_agent_cli" {
			var a cliUpdateArgs
			if err := strict(&a); err != nil {
				return nil, err
			}
			return c.updateAgentCLI(a)
		}
		var a struct {
			Agent     string `json:"agent"`
			Computer  string `json:"computer"`
			RequestID string `json:"request_id"`
			SignIn    bool   `json:"sign_in"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		if a.SignIn || strings.HasPrefix(a.RequestID, "signin-") {
			agent := adapters.ProviderID(a.Agent)
			if a.RequestID != "" {
				if len(fields) != 1 {
					return nil, core.ErrRejected
				}
			} else if !core.IsAgentCLI(agent) || a.Computer == "" || a.Computer == "local" {
				return nil, core.ErrRejected
			}
			return c.callLocalModelControl(ctx, "cli-sign-in", "", map[string]string{"Agent": agent, "Computer": a.Computer, "RequestID": a.RequestID}, 10*time.Second)
		}
		return c.installAgentCLI(ctx, a.Computer, adapters.ProviderID(a.Agent), a.RequestID)
	case "project_brief", "save_project_context":
		return nil, fmt.Errorf("%s is retired. Use AGENTS.md and the project documentation for context, and tasks for live task state", p.Name)
	case "search_task_archive":
		var a struct {
			Query  string `json:"query"`
			Status string `json:"status"`
			File   string `json:"file"`
			Limit  int    `json:"limit"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		return c.searchTaskArchive(a.Query, a.Status, a.File, a.Limit)
	case "set_machine_state":
		var a struct {
			Computer string   `json:"computer"`
			Hold     string   `json:"hold"`
			Reason   string   `json:"reason"`
			Tags     []string `json:"tags"`
		}
		if err := strict(&a); err != nil {
			return nil, err
		}
		return c.setMachineState(a.Computer, a.Hold, a.Reason, a.Tags)
	}
	return nil, fmt.Errorf("unknown tool %q", p.Name)
}

func coordinatorNoteResult(state string) map[string]any {
	delivery, next := "unconfirmed", "Delivery is uncertain. Check task_messages before taking further action. Do not resend with another op_id."
	switch state {
	case "steer_requested":
		delivery, next = "requested", "Active-turn delivery requested. Await confirmation."
	case "steer_inflight":
		delivery, next = "requested", "The active turn has not yet confirmed delivery."
	case "sent":
		delivery, next = "submitted", "Sent for remote processing. Delivery is not confirmed. Watch for note_refused."
	case "pending", "steer_deferred":
		delivery, next = "queued", "Queued for the next worker checkpoint or follow-up. Do not cancel the task."
	case "steered", "delivered":
		delivery, next = "delivered", "Delivered. Call wait as usual."
	case "undelivered":
		delivery, next = "undelivered", "The worker did not receive this note. Check task_messages."
	}
	return map[string]any{"noted": true, "delivery": delivery, "state": state, "next": next}
}
