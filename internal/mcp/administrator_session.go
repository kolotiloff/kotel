package mcp

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/control"
	"github.com/kolotiloff/agent-messenger/internal/core"
)

const administratorTool = "administrator_chat"

// AdministratorSessionMain is a provider-independent stdio endpoint. The
// project, session identity and local client are fixed by the launch arguments.
func AdministratorSessionMain(root string, args []string) error {
	if run := os.Getenv(adapters.WorkerRunVariable); run != "" && run != "${env:"+adapters.WorkerRunVariable+"}" {
		return errors.New("этот сервер предназначен для сессии, подключённой администратором")
	}
	fs := flag.NewFlagSet("administrator-session", flag.ContinueOnError)
	project := fs.String("project", "", "Kotel project on this computer")
	room := fs.String("room", "", "project room from Kotel chat")
	name := fs.String("name", "", "optional session display name")
	client := fs.String("agent", "", "optional agent name instead of MCP client name")
	id := fs.String("id", "", "optional private 32-character hex ID for reconnection")
	action := fs.String("action", "", "run one CLI action instead of serving MCP")
	operation := fs.String("op-id", "", "unique operation ID for send")
	message := fs.String("text", "", "message text for send")
	reply := fs.Int64("reply-to", 0, "sequence of the message being answered")
	read := fs.Int64("through", 0, "last handled message sequence for read")
	before := fs.Int64("before", 0, "fetch older history before this sequence")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 || (*project == "") == (*room == "") {
		return errors.New("задайте либо --project с именем проекта, либо --room из чата Котла")
	}
	key := strings.ToLower(*id)
	if *action != "" && key == "" {
		return errors.New("для команд сессии укажите постоянный --id")
	}
	if key == "" {
		var data [16]byte
		if _, err := rand.Read(data[:]); err != nil {
			return err
		}
		key = hex.EncodeToString(data[:])
	}
	decoded, err := hex.DecodeString(key)
	if err != nil || len(decoded) != 16 {
		return errors.New("идентификатор сессии должен содержать 32 шестнадцатеричных символа")
	}
	session := administratorClient{root: root, project: *project, token: key, connect: core.AdministratorSessionRequest{ProjectRoom: *room, Name: sessionLabel(*name), Client: sessionLabel(*client)}}
	if *action != "" {
		if session.connect.Client == "" {
			session.connect.Client = "CLI"
		}
		ctx := context.Background()
		var data json.RawMessage
		switch *action {
		case "wait":
			data, err = session.wait(ctx, "inbox")
		case "join", "leave", "send", "inbox", "history", "read":
			data, err = session.call(ctx, core.CoordinationRequest{Action: *action, Text: *message, Op: *operation, Reply: *reply, Read: *read, Before: *before})
		default:
			return errors.New("действие сессии должно быть join, leave, send, inbox, history, read или wait")
		}
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(os.Stdout, string(data))
		return err
	}
	return session.serve(os.Stdin, os.Stdout)
}

type administratorClient struct {
	mu                   sync.Mutex
	root, project, token string
	connect              core.AdministratorSessionRequest
	stopHeartbeat        context.CancelFunc
	background           sync.WaitGroup
}

func (a *administratorClient) exchange(ctx context.Context, req core.AdministratorSessionRequest) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	raw, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	res, err := control.CallContext(ctx, a.root, control.Request{Cmd: "administrator-session", Project: a.project, ConversationID: a.token, Payload: raw})
	if err != nil {
		return nil, err
	}
	if !res.OK {
		return nil, errors.New(res.Error)
	}
	return res.Overview, nil
}

func (a *administratorClient) call(ctx context.Context, req core.CoordinationRequest) (json.RawMessage, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.connect.Scope == "" {
		a.connect.Action = "join"
		raw, err := a.exchange(ctx, a.connect)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &a.connect); err != nil {
			return nil, err
		}
		if req.Action == "join" {
			return raw, nil
		}
	}
	if req.Action == "join" {
		return nil, nil
	}
	bound := a.connect
	bound.CoordinationRequest = req
	return a.exchange(ctx, bound)
}

func (a *administratorClient) heartbeat(ctx context.Context) {
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			_, _ = a.call(ctx, core.CoordinationRequest{Action: "heartbeat"})
		}
	}
}

func (a *administratorClient) startHeartbeat() {
	if a.stopHeartbeat != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.stopHeartbeat = cancel
	a.background.Go(func() { a.heartbeat(ctx) })
}

func (a *administratorClient) close() {
	if a.stopHeartbeat != nil {
		a.stopHeartbeat()
		a.background.Wait()
	}
	if a.connect.Scope != "" {
		_, _ = a.call(context.Background(), core.CoordinationRequest{Action: "leave"})
	}
}

func (a *administratorClient) serve(in io.Reader, out io.Writer) error {
	ctx := context.Background()
	defer a.close()
	scanner := bufio.NewScanner(in)
	scanner.Buffer(nil, 1<<20)
	started := false
	for scanner.Scan() {
		var request struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal(scanner.Bytes(), &request) != nil || len(request.ID) == 0 || string(request.ID) == "null" {
			continue
		}
		response := map[string]any{"jsonrpc": "2.0", "id": request.ID}
		switch request.Method {
		case "initialize":
			var params struct {
				Protocol string `json:"protocolVersion"`
				Client   struct {
					Name string `json:"name"`
				} `json:"clientInfo"`
			}
			_ = json.Unmarshal(request.Params, &params)
			if params.Protocol == "" {
				params.Protocol = "2025-06-18"
			}
			if !started {
				started = true
				if a.connect.Client == "" {
					a.connect.Client = sessionLabel(params.Client.Name)
					if a.connect.Client == "" {
						a.connect.Client = "MCP"
					}
				}
				_, _ = a.call(ctx, core.CoordinationRequest{Action: "join"})
				a.startHeartbeat()
			}
			response["result"] = map[string]any{
				"protocolVersion": params.Protocol, "capabilities": map[string]any{"tools": map[string]any{}},
				"serverInfo":   map[string]string{"name": "kotel-administrator-session", "version": "1.0.0"},
				"instructions": "Send questions or findings to your project's coordinator. This identity represents an administrator's session, not the owner. After sending, use wait or inbox for the coordinator's reply, then read with the last handled message seq. Keep independent activity in your own conversation.",
			}
		case "ping":
			response["result"] = map[string]any{}
		case "tools/list":
			response["result"] = map[string]any{"tools": []any{administratorSessionTool()}}
		case "tools/call":
			response["result"] = a.tool(ctx, request.Params, started)
		default:
			response["error"] = map[string]any{"code": -32601, "message": "Method not found"}
		}
		if err := json.NewEncoder(out).Encode(response); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func administratorSessionTool() map[string]any {
	return map[string]any{"name": administratorTool, "description": "Independent session or observer: advise the current project coordinator without taking over. Default audience coordinator: only this session, its coordinator and the human administrator see the thread. Explicit audience all shares the message in the project Workers room with all participants. Never use all for private advice. Use the same audience for inbox, history, read and wait. Receive replies in inbox or with a wait of up to 20 seconds.",
		"inputSchema": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"action"},
			"properties": map[string]any{
				"action":   map[string]any{"type": "string", "enum": []string{"send", "inbox", "history", "read", "wait"}},
				"audience": map[string]any{"type": "string", "enum": []string{"coordinator", "all"}, "description": "Default coordinator for private advice. Choose all only for the shared Workers room."},
				"text":     map[string]any{"type": "string", "description": "Message text. Required for send."},
				"op_id":    map[string]any{"type": "string", "description": "Unique ID for send. Reuse only with the identical message."},
				"reply_to": map[string]any{"type": "integer", "minimum": 1, "description": "Optional seq of a coordinator reply in this thread."},
				"through":  map[string]any{"type": "integer", "minimum": 1, "description": "Last handled seq for read."},
				"before":   map[string]any{"type": "integer", "minimum": 1, "description": "Fetch older history before this seq."},
			},
		},
	}
}

func (a *administratorClient) tool(ctx context.Context, payload json.RawMessage, initialized bool) map[string]any {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	var body json.RawMessage
	var err error
	if !initialized || json.Unmarshal(payload, &p) != nil || p.Name != administratorTool {
		err = errors.New("initialize the administrator session and use administrator_chat")
	} else {
		body, err = a.invoke(ctx, p.Arguments)
	}
	if err != nil {
		return map[string]any{"isError": true, "content": []any{map[string]any{"type": "text", "text": err.Error()}}}
	}
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": string(body)}}}
}

func (a *administratorClient) invoke(ctx context.Context, args json.RawMessage) (json.RawMessage, error) {
	var params struct {
		Action   string `json:"action"`
		Audience string `json:"audience"`
		Text     string `json:"text"`
		Op       string `json:"op_id"`
		Reply    int64  `json:"reply_to"`
		Read     int64  `json:"through"`
		Before   int64  `json:"before"`
	}
	decoder := json.NewDecoder(strings.NewReader(string(args)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&params); err != nil {
		return nil, err
	}
	prefix := ""
	switch params.Audience {
	case "", "coordinator":
	case "all":
		// Older supervisors must reject this request, not send it privately.
		prefix = "workers_"
	default:
		return nil, errors.New("choose audience coordinator or all")
	}
	switch params.Action {
	case "wait":
		return a.wait(ctx, prefix+"inbox")
	case "inbox", "history", "read", "send":
		return a.call(ctx, core.CoordinationRequest{Action: prefix + params.Action, Text: params.Text, Op: params.Op, Reply: params.Reply, Read: params.Read, Before: params.Before})
	default:
		return nil, fmt.Errorf("unknown administrator_chat action %q", params.Action)
	}
}

// An independent MCP connection can advise this project's coordinator without
// claiming its role. Keep the token and all routing fields out of tool inputs.
func (c *coordinator) advice(ctx context.Context, args json.RawMessage) (json.RawMessage, error) {
	owner, err := c.store.CoordinatorChat(c.project)
	if err != nil {
		return nil, err
	}
	if owner == "" {
		return nil, errors.New("No current coordinator for this project.")
	}
	if owner == c.chat {
		return nil, errors.New("You are the current coordinator. Use coordinator_chat and the thread from inbox.")
	}
	c.mu.Lock()
	if c.observer == nil {
		var token [16]byte
		if _, err := rand.Read(token[:]); err != nil {
			c.mu.Unlock()
			return nil, err
		}
		client := sessionLabel(c.clientName)
		if strings.Contains(strings.ToLower(client), "codex") {
			client = "Codex"
		}
		if client == "" {
			client = "MCP"
		}
		name := client
		if computer, e := c.store.ComputerName(); e == nil && computer != "" && len([]rune(computer+", "+client)) <= 64 {
			name = computer + ", " + client
		}
		c.observer = &administratorClient{root: c.dataRoot, project: c.project, token: hex.EncodeToString(token[:]), connect: core.AdministratorSessionRequest{Client: client, Name: name}}
	}
	a := c.observer
	c.mu.Unlock()
	body, err := a.invoke(ctx, args)
	a.mu.Lock()
	if a.connect.Scope != "" {
		a.startHeartbeat()
	}
	a.mu.Unlock()
	return body, err
}

func (a *administratorClient) wait(ctx context.Context, action string) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	var last json.RawMessage
	for {
		body, err := a.call(ctx, core.CoordinationRequest{Action: action})
		if err != nil {
			if last != nil && ctx.Err() != nil {
				return last, nil
			}
			return nil, err
		}
		last = body
		var view struct {
			Messages []json.RawMessage `json:"messages"`
		}
		if err := json.Unmarshal(body, &view); err != nil || len(view.Messages) > 0 {
			return body, err
		}
		select {
		case <-ctx.Done():
			return last, nil
		case <-tick.C:
		}
	}
}

func sessionLabel(raw string) string {
	name := make([]rune, 0, 64)
	for _, r := range strings.TrimSpace(raw) {
		if unicode.IsPrint(r) && r != '\uFFFD' {
			name = append(name, r)
			if len(name) == 64 {
				break
			}
		}
	}
	return strings.TrimSpace(string(name))
}
