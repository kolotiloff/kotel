package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/modelcatalog"
)

type taskModelInfo struct {
	ModelSelection  string `json:"model_selection"`
	RequestedModel  string `json:"requested_model,omitempty"`
	RequestedEffort string `json:"requested_reasoning_effort,omitempty"`
	RanModel        string `json:"ran_model,omitempty"`
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
}

func describeTaskModel(requested, reported string) taskModelInfo {
	info := taskModelInfo{ModelSelection: "default", RanModel: reported}
	if requested != "" {
		info.ModelSelection = "explicit"
		info.RequestedModel, info.RequestedEffort, _ = modelcatalog.Split(requested)
	}
	if model, effort, err := modelcatalog.SplitReported(reported); err == nil {
		info.RanModel, info.ReasoningEffort = model, effort
	}
	return info
}

type coordinatorTask struct {
	AgentName string `json:"agent_name"`
	taskModelInfo
	ID       string             `json:"task_id"`
	Title    string             `json:"title"`
	Agent    string             `json:"agent"`
	Computer string             `json:"computer"`
	State    string             `json:"state"`
	Detail   string             `json:"detail,omitempty"`
	Question *core.TaskQuestion `json:"question,omitempty"`
	// T-034: why a failed task failed, and when a usage limit resets.
	FailureReason  string `json:"failure_reason,omitempty"`
	FailureReset   string `json:"failure_reset,omitempty"`
	CreatedAt      string `json:"created_at"`
	FinishedAt     string `json:"finished_at,omitempty"`
	Archived       bool   `json:"archived,omitempty"`
	ArchiveVersion *int64 `json:"archive_version,omitempty"`
	// T-071: the worker's last action of an open task and when it was,
	// and the tokens the task used so far.
	LastActivity   string `json:"last_activity,omitempty"`
	LastActivityAt string `json:"last_activity_at,omitempty"`
	Tokens         int64  `json:"tokens,omitempty"`
	// T-072: the task waits to start until this task of the same lock ends.
	WaitingForLock     string `json:"waiting_for_lock,omitempty"`
	WaitingForResource string `json:"waiting_for_resource,omitempty"`
	// T-126: an open task on another computer this computer has no contact
	// with; its outcome there is unknown.
	ContactLost bool `json:"contact_lost,omitempty"`
	// T-115: the worker may run any command (the owner's «Любые команды»).
	// Shown for tasks of this computer only.
	FullAccess bool   `json:"full_access,omitempty"`
	LastSeen   string `json:"computer_last_seen,omitempty"`
	// T-150: the computer that runs the task reports, but its replies have
	// waited to be sent this many minutes.
	OutboxDelayed int `json:"computer_outbox_delayed_minutes,omitempty"`
	// T-149: whether a worker process runs the task on that computer now,
	// and when it last wrote output, as that computer last reported.
	Worker         string `json:"worker,omitempty"`
	WorkerOutputAt string `json:"worker_output_at,omitempty"`
	// T-172: on a running task of this computer, when its worker wrote its
	// final message although its process has not ended, and the processes
	// still in its group.
	FinalMessageAt string            `json:"final_message_at,omitempty"`
	Processes      []core.RunProcess `json:"processes,omitempty"`
	// T-290: observations and elapsed time for a live Codex worker.
	SecondsSinceWorkerOutput    *int   `json:"seconds_since_worker_output,omitempty"`
	ActiveCommand               string `json:"active_command,omitempty"`
	ActiveCommandObservedAt     string `json:"active_command_observed_at,omitempty"`
	ActiveCommandElapsedSeconds *int   `json:"active_command_elapsed_seconds,omitempty"`
	// Live elapsed time, token telemetry, and soft/hard budget watchdog warning for running tasks.
	ElapsedSec     *int64 `json:"elapsed_sec,omitempty"`
	ElapsedText    string `json:"elapsed_text,omitempty"`
	LiveTokens     int64  `json:"live_tokens,omitempty"`
	LiveTokensText string `json:"live_tokens_text,omitempty"`
	BudgetWarning  string `json:"budget_warning,omitempty"`
}

func elapsedSince(now time.Time, timestamp string) *int {
	at, err := time.Parse(time.RFC3339Nano, timestamp)
	if err != nil {
		return nil
	}
	seconds := max(0, int(now.Sub(at)/time.Second))
	return &seconds
}

// closedTaskStates are left out of the default tasks list (T-032).
var closedTaskStates = map[string]bool{"done": true, "failed": true, "cancelled": true}

func (c *coordinator) tasks(ctx context.Context, state string, limit int, ifVersion string) (any, error) {
	if limit <= 0 {
		limit = coordinatorTaskLimit
	}
	if limit > coordinatorTaskMax {
		limit = coordinatorTaskMax
	}
	// Read the version first: a change after it shows up on the next call.
	version, err := c.store.TaskListVersion(c.project)
	if err != nil {
		return nil, err
	}
	cursor, err := c.store.LatestTaskEvent(c.project)
	if err != nil {
		return nil, err
	}
	if ifVersion != "" && ifVersion == version {
		unchanged := c.withWatch(map[string]any{"unchanged": true, "version": version, "cursor": cursor}, cursor)
		shortenWaitingReminder(unchanged)
		c.attachChatStatus(ctx, unchanged)
		return unchanged, nil
	}
	tasks, err := c.store.Tasks(c.project, coordinatorTaskMax)
	if err != nil {
		return nil, err
	}
	out := []coordinatorTask{}
	more := false
	now := time.Now()
	for _, t := range tasks {
		// Another computer's coordinator manages the tasks it sent here.
		if t.FromNetwork {
			continue
		}
		switch state {
		case "":
			if closedTaskStates[t.State] {
				continue
			}
		case "all":
		default:
			if t.State != state {
				continue
			}
		}
		if len(out) == limit {
			more = true
			break
		}
		item := coordinatorTask{ID: t.ID, Title: t.Title, Agent: t.Provider, AgentName: adapters.ProviderTitle(t.Provider), Computer: t.Computer, State: t.State, CreatedAt: t.CreatedAt, FinishedAt: t.FinishedAt, FailureReason: t.FailureReason, FailureReset: t.FailureReset, FullAccess: t.FullAccess, taskModelInfo: describeTaskModel(t.Model, t.RanModel)}
		if closedTaskStates[t.State] && t.SenderAgent != core.AudienceOwner {
			archived, version := t.Archive()
			item.Archived, item.ArchiveVersion = archived, &version
		}
		// A verified task's detail is the same verification line every
		// time; only unfinished or unsuccessful ones explain something.
		if t.State != "done" {
			item.Detail = t.Detail
		}
		if t.OpenQuestion != nil && t.OpenQuestion.Audience == core.AudienceCoordinator {
			item.Question = t.OpenQuestion
		}
		a, err := c.store.TaskActivity(t.ID)
		if err != nil {
			return nil, err
		}
		item.Tokens = a.Tokens
		if t.State == "running" {
			item.ElapsedSec, item.ElapsedText, item.LiveTokens, item.LiveTokensText, item.BudgetWarning = computeRunningMetrics(now, t.CreatedAt, a)
		}
		if !closedTaskStates[t.State] {
			item.LastActivity, item.LastActivityAt = a.Last, a.At
			if item.WaitingForResource, item.WaitingForLock, err = c.store.ProjectTaskLock(c.project, t.ID); err != nil {
				return nil, err
			}
			r, err := c.store.TaskRemote(t.ID)
			if err != nil {
				return nil, err
			}
			if r != nil && !r.From && r.Lost {
				item.ContactLost, item.LastSeen = true, r.LastSeen
			}
			if r != nil && !r.From && !r.Lost {
				item.OutboxDelayed = r.Delayed
				item.Worker, item.WorkerOutputAt = r.Worker, r.WorkerOutputAt
			}
			if r == nil && t.State == "running" {
				q, err := c.store.TaskRunQuiet(t.ID)
				if err != nil {
					return nil, err
				}
				if q != nil {
					item.Worker, item.WorkerOutputAt = "running", q.OutputAt
					item.FinalMessageAt, item.Processes = q.FinalAt, q.Processes
				}
			}
			if t.Provider == "codex" && item.Worker == "running" {
				item.SecondsSinceWorkerOutput = elapsedSince(now, item.WorkerOutputAt)
				command, err := c.store.TaskRunningCommand(t.ID, r != nil)
				if err != nil {
					return nil, err
				}
				item.ActiveCommand, item.ActiveCommandObservedAt = command.Command, command.At
				item.ActiveCommandElapsedSeconds = elapsedSince(now, command.At)
			}
		}
		out = append(out, item)
	}
	result := c.withWatch(map[string]any{"tasks": out, "cursor": cursor, "version": version}, cursor)
	if more {
		result["more"] = true
	}
	c.attachChatStatus(ctx, result)
	return result, nil
}

type coordinatorPicture struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type coordinatorMessage struct {
	Kind         string               `json:"kind"`
	Author       string               `json:"author"`
	Title        string               `json:"title,omitempty"`
	Text         string               `json:"text,omitempty"`
	At           string               `json:"at"`
	Run          int                  `json:"run,omitempty"`
	State        string               `json:"state,omitempty"`
	PictureCount int                  `json:"picture_count,omitempty"`
	Pictures     []coordinatorPicture `json:"pictures,omitempty"`
}

// taskMessages returns the last messages of a task's feed (T-112), newest
// kept when the text bound is reached.
func (c *coordinator) taskMessages(id string, last int) (any, error) {
	if last <= 0 {
		last = coordinatorMessagesDefault
	}
	if last > coordinatorMessagesMax {
		last = coordinatorMessagesMax
	}
	feed, err := c.store.TaskFeed(id)
	if err != nil {
		return nil, err
	}
	items := feed.Items[:0]
	for _, it := range feed.Items {
		if it.Kind != "command_start" && it.Kind != "command_end" {
			items = append(items, it)
		}
	}
	total := len(items)
	if len(items) > last {
		items = items[len(items)-last:]
	}
	out := []coordinatorMessage{}
	size := 0
	for i := len(items) - 1; i >= 0; i-- {
		it := items[i]
		text := it.Text
		if utf8.RuneCountInString(text) > coordinatorMessageText {
			text = string([]rune(text)[:coordinatorMessageText-1]) + "…"
		}
		if size+len(text) > coordinatorMessagesText && len(out) > 0 {
			break
		}
		size += len(text)
		message := coordinatorMessage{Kind: it.Kind, Author: it.Author, Title: it.Title, Text: text, At: it.At, Run: it.Run, State: it.State}
		if it.Verified {
			for _, img := range it.Images {
				message.Pictures = append(message.Pictures, coordinatorPicture{ID: img.ID, Name: img.Name})
			}
			message.PictureCount = len(message.Pictures)
		}
		out = append(out, message)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	result := map[string]any{"task_id": id, "state": feed.Task.State, "messages": out, "total": total}
	if total > len(out) {
		result["note"] = fmt.Sprintf("%d earlier messages are not shown; pass a larger last to see more (at most %d).", total-len(out), coordinatorMessagesMax)
	}
	if feed.Task.Remote != nil && !feed.Task.Remote.From {
		result["remote"] = "This task ran on another computer: its worker's own texts stay there; these are the lines it forwarded."
	}
	return result, nil
}

// imagesResult is a tool result with pictures (T-175): MCP gives them to
// the coordinator's model as images, not as text.
type imagesResult struct {
	info   map[string]any
	images []map[string]any
}

func (r imagesResult) reply() map[string]any {
	raw, _ := json.Marshal(r.info)
	content := []map[string]any{{"type": "text", "text": string(raw)}}
	content = append(content, r.images...)
	return map[string]any{"content": content, "isError": false}
}

// taskImages returns the latest previews or the one selected from task history.
func (c *coordinator) taskImages(task string, index *int, imageID *string) (any, error) {
	if imageID != nil && index != nil {
		return nil, fmt.Errorf("select one picture using either image_id or index")
	}
	list, err := c.store.PublishedTaskImages(task, imageID, core.MaxTaskImages)
	if err != nil {
		return nil, err
	}
	out := imagesResult{info: map[string]any{"task_id": task, "pictures": list}}
	if len(list) == 0 {
		if imageID != nil {
			return nil, fmt.Errorf("picture is unavailable for this task")
		}
		out.info["note"] = "this task has no pictures"
	}
	if index != nil && (*index < 1 || *index > len(list)) {
		return nil, fmt.Errorf("image index must identify one of the %d available pictures (1-based)", len(list))
	}
	var included, unavailable []int
	for i, img := range list {
		if index != nil && i+1 != *index {
			continue
		}
		kind, data, err := c.store.TaskImageForTask(task, img.ID)
		if err != nil {
			return nil, err
		}
		kind, data, ok := core.TaskImagePreview(kind, data)
		if !ok {
			unavailable = append(unavailable, i+1)
			continue
		}
		included = append(included, i+1)
		out.images = append(out.images, map[string]any{"type": "image", "mimeType": kind, "data": base64.StdEncoding.EncodeToString(data)})
	}
	if len(included) > 0 {
		out.info["preview_indices"] = included
	}
	if len(unavailable) > 0 {
		out.info["unavailable_indices"] = unavailable
	}
	return out, nil
}

// releaseNotesMax bounds the release notes list_agents gives.
const releaseNotesMax = 4000
