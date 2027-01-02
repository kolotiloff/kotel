package broker

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

const networkChatPath = "/v1/network/chat"

// Older hosts must never forward a private payload to a team gateway.
const personalChatPath = "/v1/network/project-chat"

// The discovery request has no scope. Signal support in the otherwise
// unused state operation ID so older peers see an upgrade prompt.
const personalChatVersion = "project-chat-v1"

func (b *Broker) forwardChat(ctx context.Context, peer string, q ChatRequest) (*ChatView, error) {
	c, err := b.teamConnection()
	if err != nil {
		return nil, err
	}
	if c.Leaving {
		return &ChatView{State: "disconnected"}, nil
	}
	if ok, e := b.member(peer); e != nil || !ok {
		return nil, ErrRevoked
	}
	// Take the display label from the network host, including for paired desktops.
	// The authenticated device and person IDs remain the access boundary.
	q.NetworkName = ""
	if b.teamNetworkName != nil {
		q.NetworkName = b.teamNetworkName()
		if !validDeviceName(q.NetworkName) {
			return nil, errTeam
		}
		if q.Action == "enroll" || q.Action == "request_link" {
			q.Name = q.NetworkName
		}
	}
	if c.Key == "" {
		scope := networkChatScope(b.ID())
		if q.Scope != scope && (q.Action != "state" || q.Scope != "") {
			return &ChatView{State: "rejected", Problem: "membership"}, nil
		}
		if b.personalChat == nil || (q.Scope == "" && q.Op != personalChatVersion) {
			return &ChatView{State: "upgrade"}, nil
		}
		source := peer
		if peer == b.HostPeerID() {
			source = ""
		}
		if q.NetworkName == "" {
			q.NetworkName = b.currentHostName()
		}
		q.Scope = LocalChatScope()
		v, e := b.personalChat(ctx, q.NetworkName, source, q)
		if e != nil {
			return nil, e
		}
		if current, e := b.teamConnection(); e != nil || current.Key != "" || current.Leaving {
			return nil, ErrNetworkChanged
		}
		if ok, e := b.member(peer); e != nil || !ok {
			return nil, ErrRevoked
		}
		if v.Scope == LocalChatScope() {
			v.Scope = scope
		}
		return v, nil
	}
	if IsPersonalChat(q.Scope) {
		return &ChatView{State: "rejected", Problem: "membership"}, nil
	}
	if q.Action == "state" && q.Op == personalChatVersion {
		q.Op = ""
	}
	if strings.HasPrefix(q.Target, sessionArchivePrefix) {
		// An older network host could discard the hidden count when forwarding
		// the response. Apply paging only when this host can preserve it.
		q.Target = forwardedSessionArchivePrefix + strings.TrimPrefix(q.Target, sessionArchivePrefix)
	}
	reply, err := c.Call(ctx, TeamCall{Action: "chat", Device: hash(peer), Chat: &q})
	if errors.Is(err, errTeamFormat) {
		return &ChatView{State: "upgrade"}, nil
	}
	if errors.Is(err, errTeam) {
		return &ChatView{State: "disconnected"}, nil
	}
	if err != nil {
		return nil, err
	}
	current, e := b.teamConnection()
	if e != nil || current.Key != c.Key || current.Leaving {
		return nil, ErrNetworkChanged
	}
	if ok, e := b.member(peer); e != nil || !ok {
		return nil, ErrRevoked
	}
	if reply.Chat == nil {
		return &ChatView{State: "upgrade"}, nil
	}
	return reply.Chat, nil
}

func (b *Broker) networkChatHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		w.WriteHeader(405)
		return
	}
	d, ok := b.authorized(w, r)
	if !ok {
		return
	}
	var q ChatRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxMessageBody))
	dec.DisallowUnknownFields()
	if dec.Decode(&q) != nil || dec.Decode(new(any)) != io.EOF {
		w.WriteHeader(400)
		return
	}
	if q.watching() {
		release := b.polls.reserve(r)
		if release == nil {
			writeJSON(w, http.StatusOK, ChatView{State: "busy"})
			return
		}
		defer release()

		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(chatWatchTime + 6*time.Second))
	}
	v, err := b.forwardChat(r.Context(), d.ID, q)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, v)
}

// TeamChat keeps enrollment keys on the host. A paired desktop never
// chooses its network or device identity in a request.
func (s *Service) TeamChat(ctx context.Context, q ChatRequest) (*ChatView, error) {
	s.mu.Lock()
	n, ok := s.networkLocked()
	if !ok {
		enabled := s.settings.Enabled
		s.mu.Unlock()
		if enabled || IsNetworkChat(q.Scope) {
			return &ChatView{State: "disconnected"}, nil
		}
		return &ChatView{State: "standalone"}, nil
	}
	b := s.broker
	var address, fp, key string
	if b == nil {
		address, fp, key = s.member.Address, s.member.Fingerprint, s.member.DeviceKey
	}
	s.mu.Unlock()
	path := networkChatPath
	if IsNetworkChat(q.Scope) {
		if q.Scope != networkChatScope(n.BrokerID) {
			return &ChatView{State: "rejected", Problem: "membership"}, nil
		}
		path = personalChatPath
	} else if q.Scope == LocalChatScope() {
		return &ChatView{State: "rejected", Problem: "membership"}, nil
	} else if q.Action == "state" && q.Scope == "" {
		q.Op = personalChatVersion
	}
	var view *ChatView
	var err error
	if b != nil {
		view, err = b.forwardChat(ctx, n.Self, q)
	} else {
		view = new(ChatView)
		var code int
		code, err = call(ctx, chatClient(fp, &q), http.MethodPost, address, path, key, q, view)
		if err == nil {
			switch code {
			case 200:
			case 400:
				if len(q.Images) == 0 && q.Mention == "" && q.ReplyTo == 0 && q.Action != "images" && q.Action != "agent_images" {
					return nil, ErrNetworkChanged
				}
				view = &ChatView{State: "upgrade"}
			case 404:
				view = &ChatView{State: "upgrade"}
			case 401, 403:
				view = &ChatView{State: "disconnected"}
			default:
				return nil, ErrNetworkChanged
			}
		}
	}
	if current, ok := s.Network(); !ok || current != n {
		return nil, ErrNetworkChanged
	}
	if err == nil && view.State == "standalone" && !IsNetworkChat(view.Scope) {
		return &ChatView{State: "upgrade"}, nil
	}
	return view, err
}
