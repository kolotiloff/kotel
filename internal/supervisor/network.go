package supervisor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/journal"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

// networkInterval is how often the client sends its task messages and reads
// the messages of other computers (T-037).
const networkInterval = 3 * time.Second

const networkStreamInterval = 350 * time.Millisecond

// peersEvery is how many rounds pass between updates of the list of the
// network's computers that the coordinator reads.
const peersEvery = 5

type netState struct {
	rosterMu         sync.Mutex
	firstRosterUntil time.Time // guarded by rosterMu
	mu               sync.Mutex
	problem          string
	listProblem      string
	listNetwork      broker.Network
	broker           string
	round            int
	// fullNoted are mailboxes already reported as full, so the journal does
	// not repeat the same line every round (T-174).
	fullNoted map[string]bool
	// Owned only by runNetwork. Nested sends share one package budget.
	yieldedPart  bool
	uploadDone   chan partReceipt
	uploadActive bool
	fullUploads  []string
	// Scope reconnect checks to the exact network and keep them on the inbox loop.
	presenceNetwork  broker.Network
	presenceOffline  bool
	presenceFollowUp time.Time
	lastRecovery     time.Time
}

func firstProblem(parts ...string) string {
	for _, p := range parts {
		if p != "" {
			return p
		}
	}
	return ""
}

func (s *Supervisor) networkProblem() string {
	s.net.mu.Lock()
	defer s.net.mu.Unlock()
	return s.net.problem
}

func (s *Supervisor) setNetworkProblem(p string) {
	s.net.mu.Lock()
	old := s.net.problem
	s.net.problem = p
	s.net.mu.Unlock()
	if p != old {
		if p == "" {
			journal.Printf("network: problem cleared (was: %s)", old)
		} else {
			journal.Printf("network: problem: %s", p)
		}
	}
}

// A catalog refusal can persist across many successful inbox exchanges.
// Keep its warning until a catalog refresh succeeds on the same network.
func (s *Supervisor) taskListProblem() string {
	n, ok := s.server.Network()
	s.net.mu.Lock()
	defer s.net.mu.Unlock()
	if ok && n == s.net.listNetwork {
		return s.net.listProblem
	}
	return ""
}

func (s *Supervisor) setTaskListProblem(n broker.Network, p string) {
	s.net.mu.Lock()
	old := s.net.listProblem
	if n != s.net.listNetwork {
		old = ""
	}
	s.net.listNetwork, s.net.listProblem = n, p
	s.net.mu.Unlock()
	if p != old {
		if p == "" {
			journal.Printf("task list: problem cleared")
		} else {
			journal.Printf("task list: problem: %s", p)
		}
	}
}

// peerName is the name of another computer of the network for the
// journal, or a short form of its id.
func (s *Supervisor) peerName(id string) string {
	if s.server != nil {
		for _, p := range s.server.Status().Peers {
			if p.ID == id {
				return "«" + p.Name + "»"
			}
		}
	}
	if len(id) > 8 {
		id = id[:8]
	}
	return "computer " + id
}

// runNetwork exchanges task messages with the network until ctx ends.
func (s *Supervisor) runNetwork(ctx context.Context, interval time.Duration) {
	// Only the network loop selects rows and applies receipts. One package
	// HTTP request can wait independently of control sends and the inbox.
	s.net.uploadDone = make(chan partReceipt, 1)
	defer func() {
		if s.net.uploadActive {
			s.finishPart(<-s.net.uploadDone)
		}
		s.net.uploadDone = nil
	}()
	regular := time.NewTicker(interval)
	defer regular.Stop()
	stream := time.NewTicker(networkStreamInterval)
	defer stream.Stop()

	fullRound := func() bool {
		s.networkRound(ctx)
		// Operations that track contact and acceptance keep their normal cadence.
		_, _ = s.store.NoteUnaccepted(time.Now())
		s.noteContact()
		if s.server == nil || s.networkProblem() != "" {
			return false
		}
		if _, ok := s.server.Network(); !ok {
			return false
		}
		return s.store.HasRunningNetworkTasks(ctx)
	}
	// The watch can carry unread messages. This loop stays the sole consumer
	// of the durable inbox cursor and can send while an inbox request waits.
	var watched broker.Network
	type watchResult struct {
		messages []broker.Message
		err      error
	}
	var inboxReady <-chan watchResult
	var stopWatch context.CancelFunc
	var watchDone sync.WaitGroup
	var retryWatchAt time.Time
	refreshWatch := func(acknowledge broker.Network) {
		if s.server == nil {
			return
		}
		n, _ := s.server.Network()
		if n != watched {
			if stopWatch != nil {
				stopWatch()
			}
			watched, inboxReady, retryWatchAt = n, nil, time.Time{}
		}
		if n == (broker.Network{}) || inboxReady != nil || time.Now().Before(retryWatchAt) {
			return
		}
		watchCtx, cancel := context.WithCancel(ctx)
		stopWatch = cancel
		result := make(chan watchResult, 1)
		inboxReady = result
		watchDone.Add(1)
		go func() {
			defer watchDone.Done()
			defer cancel()
			cursor, err := s.store.NetCursor(n.BrokerID)
			var batch []broker.Message
			if err == nil && n == acknowledge {
				// Acknowledge only committed work. The main loop can flush worker
				// output while this request fetches any intervening messages.
				batch, err = s.server.Inbox(watchCtx, n, cursor)
			}
			for err == nil && len(batch) == 0 {
				ready, messages, waitErr := s.server.WaitInboxPage(watchCtx, n, cursor)
				batch = messages
				err = waitErr
				if ready {
					break
				}
			}
			result <- watchResult{batch, err}
		}()
	}
	defer func() {
		if stopWatch != nil {
			stopWatch()
		}
		watchDone.Wait()
	}()

	if s.server != nil {
		// The first presence report can arrive a full interval after startup.
		// Until then a remembered peer may have no age at all.
		s.net.rosterMu.Lock()
		s.net.firstRosterUntil = time.Now().Add(broker.PresenceInterval + networkInterval)
		s.net.rosterMu.Unlock()
		rosterCtx, cancel := context.WithCancel(ctx)
		watchDone.Add(1)
		go func() { defer watchDone.Done(); s.watchRoster(rosterCtx, networkInterval*peersEvery) }()
		defer cancel()
	}
	handleWatch := func(result watchResult) {
		err := result.err
		inboxReady = nil
		if errors.Is(err, broker.ErrNoInboxWatch) {
			// A broker can be upgraded without changing this network.
			retryWatchAt = time.Now().Add(time.Minute)
		}
		if err != nil {
			// Ordinary polling continues after a watch error. Transient
			// failures retry the watch on the next regular round.
			return
		}
		var acknowledge broker.Network
		if current, ok := s.server.Network(); ok && current == watched {
			var problem string
			if len(result.messages) == 0 {
				problem = s.exchangeNetworkMessages(ctx, current)
			} else {
				problem = s.applyInbox(ctx, current, result.messages)
				if problem == "" {
					acknowledge = current
					problem = s.sendNetworkReplies(ctx, current, "")
				}
			}
			s.setNetworkProblem(problem)
		}
		// A failing apply must not spin on the same durable message.
		if s.networkProblem() == "" {
			refreshWatch(acknowledge)
		}
	}
	streaming := fullRound()
	refreshWatch(broker.Network{})
	for {
		// After an upload, consume an already buffered reply before
		// another tick or wake can start a second long upload.
		yielded := s.net.yieldedPart
		s.net.yieldedPart = false
		if yielded && ctx.Err() == nil {
			select {
			case result := <-inboxReady:
				handleWatch(result)
				continue
			default:
			}
		}
		select {
		case <-ctx.Done():
			return
		case result := <-s.net.uploadDone:
			s.finishPart(result)
		case <-regular.C:
			s.net.fullUploads = nil
			streaming = fullRound()
			refreshWatch(broker.Network{})
		case <-s.networkWake:
			streaming = fullRound()
			refreshWatch(broker.Network{})
		case <-s.outboxWake:
			if s.server != nil {
				if n, ok := s.server.Network(); ok {
					s.setNetworkProblem(s.sendOutbox(ctx, n))
					if inboxReady == nil {
						streaming = s.networkProblem() == "" && s.store.HasRunningNetworkTasks(ctx)
					}
				}
			}
		case result := <-inboxReady:
			handleWatch(result)
		case <-stream.C:
			if !streaming {
				continue
			}
			n, ok := s.server.Network()
			s.net.mu.Lock()
			currentBroker := s.net.broker
			s.net.mu.Unlock()
			if !ok || n.BrokerID != currentBroker {
				streaming = false
				continue
			}
			var problem string
			if inboxReady == nil {
				problem = s.exchangeNetworkMessages(ctx, n)
			} else {
				// Older local writers may commit without waking the queue.
				problem = s.sendOutbox(ctx, n)
			}
			s.setNetworkProblem(problem)
			streaming = problem == ""
		}
	}
}

// networkRound makes one exchange: it records the network's computers for
// the coordinator, sends the outbox in order and applies new messages. A
// message that could not be sent stays and goes first next round; that is
// a delivery retry the broker and the receiver deduplicate, never a second
// start, answer or cancel.
func (s *Supervisor) networkRound(ctx context.Context) {
	s.net.yieldedPart = false
	if s.server == nil {
		s.setNetworkProblem(s.answerUpdateRequests(""))
		return
	}
	n, ok := s.server.Network()
	s.net.mu.Lock()
	changed := n.BrokerID != s.net.broker
	refresh := changed || s.net.round%peersEvery == 0
	s.net.broker = n.BrokerID
	s.net.round++
	s.net.mu.Unlock()
	if changed {
		if ok {
			journal.Printf("network: connected to a server")
		} else {
			journal.Printf("network: not connected to a server")
		}
	}
	if !ok {
		if changed {
			s.net.rosterMu.Lock()
			_ = s.store.SetNetwork("", "", nil)
			s.net.rosterMu.Unlock()
		}
		s.setNetworkProblem(s.answerUpdateRequests(""))
		return
	}
	if refresh {
		if err := s.refreshRoster(n); err != nil {
			s.setNetworkProblem("список компьютеров сети не записан: " + err.Error())
			return
		}
	}
	problem := s.exchangeNetworkMessages(ctx, n)
	if refresh {
		problem = firstProblem(problem, s.shareTasks(ctx, n))
	}
	s.setNetworkProblem(problem)
}

// Refresh presence independently of a slow package upload. The network
// loop retains exclusive ownership of inbox, outbox and network changes.
func (s *Supervisor) watchRoster(ctx context.Context, period time.Duration) {
	tick := time.NewTicker(period)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			n, ok := s.server.Network()
			if !ok {
				continue
			}
			if err := s.refreshRoster(n); err != nil {
				journal.Printf("network: roster refresh: %v", err)
				continue
			}
			s.noteContact()
		}
	}
}

func (s *Supervisor) noteContact() {
	now := time.Now()
	s.net.rosterMu.Lock()
	waiting := now.Before(s.net.firstRosterUntil)
	s.net.rosterMu.Unlock()
	if waiting {
		// Do not extend a planned restart's independent deadline.
		_ = s.store.CheckExpiredMacUpdateRestart(now)
		return
	}
	if kind, err := s.store.NoteNetworkContact(now); err == nil && kind != "" {
		journal.Printf("network: %s", kind)
	}
}

func (s *Supervisor) refreshRoster(n broker.Network) error {
	s.net.rosterMu.Lock()
	defer s.net.rosterMu.Unlock()
	s.net.mu.Lock()
	active := s.net.broker == n.BrokerID
	s.net.mu.Unlock()
	if !active {
		return nil
	}
	var peers []core.NetPeer
	for _, p := range s.server.Status().Peers {
		np := core.NetPeer{ID: p.ID, Name: p.Name, Host: p.Host, Age: p.Age, ContactAge: p.ContactAge, Version: p.Version, Computer: p.Computer, UpdatePending: p.UpdatePending, UpdateRequestID: p.UpdateRequestID}
		if r := p.Ready; r != nil {
			np.Ready = &core.NetReady{WorkspaceTools: r.WorkspaceTools, NativeTools: r.NativeTools, Accept: r.Accept, Projects: r.Projects, LauncherDisabled: r.LauncherDisabled, SharedHistory: r.SharedHistory, SharedReports: r.SharedReports}
			np.Ready.APIHarnesses = r.APIHarnesses
			np.Ready.OpenAI = r.OpenAI
			np.Ready.Sand3D = r.Sand3D
			for _, a := range p.LocalAgents {
				if (a.Harness == "kotel" || a.Harness == "") && localagent.IsDustModel(a.Model) {
					np.Ready.DustSelectors = append(np.Ready.DustSelectors, a.ID)
				}
			}
			for _, m := range p.LocalModels {
				if localagent.AllowsMyNetwork(localagent.NormalizeShareScope(m.ShareScope, m.Shared)) {
					m.AgentIDs = nil
					m.ActiveTasks, m.BusyQueue = 0, 0
					np.Ready.SharedModels = append(np.Ready.SharedModels, m)
				}
			}
		}
		if o := p.Outbox; o != nil {
			np.Outbox = &core.NetOutbox{Waiting: o.Waiting, OldestAge: o.OldestAge}
		}
		if w := p.Workers; w != nil {
			np.Workers = &core.NetWorkers{Runs: make([]core.NetWorkerRun, 0, len(w.Runs))}
			for _, r := range w.Runs {
				np.Workers.Runs = append(np.Workers.Runs, core.NetWorkerRun(r))
			}
		}
		if u := p.Usage; u != nil {
			np.Usage = make([]core.UsageDayAgent, 0, len(u.Days))
			for _, d := range u.Days {
				np.Usage = append(np.Usage, core.UsageDayAgent(d))
			}
		}
		for _, a := range p.Agents {
			na := core.NetAgent{Agent: a.Agent, Running: a.Running, Waiting: a.Waiting, Models: a.Models, Authenticated: a.Authenticated, SplitWorkspace: a.SplitWorkspace}
			if l := a.Limit; l != nil {
				na.Limit = &core.AgentLimit{State: l.State, UsedPercent: l.UsedPercent, Window: l.Window, ResetsAt: l.ResetsAt, ObservedAt: l.ObservedAt, Source: l.Source}
				for _, w := range l.Windows {
					na.Limit.Windows = append(na.Limit.Windows, core.LimitWindow{Window: w.Window, UsedPercent: w.UsedPercent, ResetsAt: w.ResetsAt})
				}
			}
			np.Agents = append(np.Agents, na)
		}
		peers = append(peers, np)
	}

	if now, ok := s.server.Network(); !ok || now != n {
		return nil
	}
	return s.recordRoster(n, peers)
}

// Called under rosterMu. One observed age (even stale) ends the startup
// wait permanently. This never changes readiness or delivery decisions.
func (s *Supervisor) recordRoster(n broker.Network, peers []core.NetPeer) error {
	if err := s.store.SetNetwork(n.BrokerID, n.Self, peers); err != nil {
		return err
	}
	if !s.net.firstRosterUntil.IsZero() && slices.ContainsFunc(peers, func(p core.NetPeer) bool { return p.Age >= 0 }) {
		s.net.firstRosterUntil = time.Time{}
	}
	return nil
}

func (s *Supervisor) exchangeNetworkMessages(ctx context.Context, n broker.Network) string {
	// Only a wake can send during the fetch. Apply incoming control
	// messages before draining the remaining outbound progress.
	incoming, problem := s.receiveInbox(ctx, n, true)
	if problem == "" {
		problem = s.sendOutbox(ctx, n)
	}
	if problem == "" {
		problem = incoming
	}
	return s.sendNetworkReplies(ctx, n, problem)
}

func (s *Supervisor) sendNetworkReplies(ctx context.Context, n broker.Network, problem string) string {
	if p := s.answerLogRequests(n.BrokerID); problem == "" {
		problem = p
	}
	if p := s.answerUpdateRequests(n.BrokerID); problem == "" {
		problem = p
	}
	if problem == "" {
		problem = s.sendOutbox(ctx, n)
	}
	return problem
}

// sharedDays limits recent history. Open owner conversations have no age cutoff.
const sharedDays = 7

// shareTasks sends the tasks this computer started and keeps the lists of
// the other computers (T-047). A broker older than shared lists is not a
// problem: the window then shows no lists.
func (s *Supervisor) shareTasks(ctx context.Context, n broker.Network) string {
	return s.exchangeTaskLists(ctx, n, true)
}

// An edit needs a fresh catalog without scheduling background history work.
func (s *Supervisor) exchangeTaskLists(ctx context.Context, n broker.Network, maintainHistory bool) (sendProblem string) {
	// Only failures sending queued messages during the poll affect streaming.
	var listProblem string
	defer func() { s.setTaskListProblem(n, listProblem) }()
	mine, err := s.store.SharedTasks(time.Now().AddDate(0, 0, -sharedDays))
	if err != nil {
		listProblem = "список задач не читается: " + err.Error()
		return sendProblem
	}
	list := make([]broker.SharedTask, 0, len(mine))
	for _, t := range mine {
		list = append(list, broker.SharedTask(t))
	}
	var peers []broker.PeerTasks
	fetch := func() { peers, err = s.server.ShareTasks(ctx, n, list) }
	if maintainHistory {
		sendProblem = s.duringNetworkPoll(ctx, n, fetch)
	} else {
		// An edit receipt must wait for publication.
		fetch()
	}
	switch {
	case errors.Is(err, broker.ErrNoSharedTasks), errors.Is(err, broker.ErrNetworkChanged):
		return sendProblem
	case err != nil:
		listProblem = "общий список задач не получен: " + err.Error()
		return sendProblem
	}
	if err := s.store.RecordSharedTaskEdits(n.BrokerID, mine); err != nil {
		listProblem = "права на изменение общих задач не записаны: " + err.Error()
		return sendProblem
	}
	out := make([]core.NetPeerTasks, 0, len(peers))
	for _, p := range peers {
		pt := core.NetPeerTasks{Peer: p.Peer, Name: p.Name, Age: p.Age, Tasks: make([]core.NetTask, 0, len(p.Tasks))}
		for _, t := range p.Tasks {
			pt.Tasks = append(pt.Tasks, core.NetTask(t))
		}
		out = append(out, pt)
	}
	if err := s.store.SetNetTasks(out); err != nil {
		listProblem = "общий список задач не записан: " + err.Error()
		return sendProblem
	}
	if maintainHistory {
		s.verifyRetainedChats(ctx, n)
		s.preparePublishedTranscripts(ctx, mine)
	}
	return sendProblem
}

// Prepare at most one uncached finished conversation per publication round.
func (s *Supervisor) preparePublishedTranscripts(ctx context.Context, tasks []core.NetTask) {
	if len(tasks) == 0 || !s.preparingTranscripts.CompareAndSwap(false, true) {
		return
	}
	s.bg.Add(1)
	go func() {
		defer s.bg.Done()
		defer s.preparingTranscripts.Store(false)
		if s.store.HasRunningNetworkTasks(ctx) || len(s.tasks.workers()) != 0 {
			return
		}
		for _, t := range tasks {
			if ctx.Err() != nil {
				return
			}
			if !t.Chat || (t.State != "done" && t.State != "failed" && t.State != "cancelled") {
				continue
			}
			prepared, err := s.store.PreparePublishedTranscript(ctx, t.ID)
			if err != nil {
				if ctx.Err() == nil {
					journal.Printf("archive: could not prepare a published transcript")
				}
				return
			}
			if prepared {
				return
			}
		}
	}()
}

// The main loop still owns delivery and both cursors. While waiting for a
// periodic fetch it can send one committed batch on a wake. Join the fetch
// before applying its inbox or starting another poll. Never interleave an
// edit refresh with its receipt, or recurse through the fairness read.
func (s *Supervisor) duringNetworkPoll(ctx context.Context, n broker.Network, poll func()) string {
	if s.outboxWake == nil {
		poll()
		return ""
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		poll()
	}()
	select {
	case <-done:
		return ""
	case <-s.outboxWake:
		problem := s.flushOutbox(ctx, n, 1)
		<-done
		return problem
	}
}

func (s *Supervisor) sendOutbox(ctx context.Context, n broker.Network) string {
	return s.flushOutbox(ctx, n, 50)
}

func (s *Supervisor) flushOutbox(ctx context.Context, n broker.Network, rounds int) string {
	// A periodic fetch, its responses and the shared task list can each
	// flush in the same turn. Re-arm the wake if a later poll consumed it.
	if s.net.yieldedPart {
		s.wakeTaskOutbox()
		return ""
	}
	// A mailbox aimed at a computer that has left is not kept forever, and
	// it does not stop this computer from reporting its agents (T-173, T-174).
	if retired, recipients, err := s.store.ReleaseAbsentOutbox(time.Now()); err != nil {
		return "очередь к отсутствующему компьютеру не снята: " + err.Error()
	} else if retired > 0 {
		journal.Printf("network: %d messages to %s are no longer sent: that computer is not in the network", retired, strings.Join(recipients, ", "))
	}
	// A computer whose mailbox is full waits; messages to the others still
	// go, each recipient's in order (audit 2026-11-09). Its messages are
	// left out of the next batch, so however many wait for it, they never
	// hold back the others (T-137).
	full := slices.Clone(s.net.fullUploads)
	problem := ""
	for round := 0; round < rounds; round++ {
		const batchSize = broker.SendBatchLimit
		pending, more, err := s.store.NetDeliveryTurn(n.BrokerID, batchSize, full)
		if err != nil {
			return "очередь сообщений не читается: " + err.Error()
		}
		if s.net.uploadActive {
			pending = core.DuringPackageUpload(pending)
			more = false // the receipt will wake the next package turn
		}
		if len(pending) == 0 {
			return problem
		}
		fullNow := false
		for index := 0; index < len(pending); {
			m := pending[index]
			if slices.Contains(full, m.To) {
				index++
				continue
			}
			if m.IsPackagePart() && s.net.uploadDone != nil {
				s.startPart(ctx, n, m)
				return problem
			}
			messages := queuedForRecipient(pending[index:])
			confirmed, err := s.server.SendQueued(ctx, n, m.To, messages)
			for _, sent := range pending[index : index+confirmed] {
				if p := s.recordDelivery(sent, nil); p != "" {
					return p
				}
			}
			index += confirmed
			if err == nil {
				continue
			}
			if errors.Is(err, broker.ErrNetworkChanged) {
				return ""
			}
			m = pending[index]
			index++
			p := s.recordDelivery(m, err)
			if errors.Is(err, broker.ErrMailboxFull) {
				full = append(full, m.To)
				fullNow = true
				problem = p
			} else if p != "" {
				return p
			}
		}
		if more && !fullNow {
			s.net.yieldedPart = true
			// Yield to the inbox and wakes between chunks. Keep the sole sender
			// and do not spin on a full or failed mailbox.
			if problem == "" {
				select {
				case s.outboxWake <- struct{}{}:
				default:
				}
			}
			return problem
		}
		if round+1 == rounds || (!fullNow && len(pending) < batchSize) {
			return problem
		}
		// The same network loop owns both cursors. Service the inbox
		// between outbound batches even when progress keeps arriving.
		if incoming := s.readInbox(ctx, n); incoming != "" {
			return incoming
		}
	}
	return problem
}

// Group only consecutive operations already waiting for one recipient. A
// single new fragment is sent immediately. Conservatively bound the JSON
// wire size (including escaping) so large messages use the single endpoint.
func queuedForRecipient(pending []core.NetOutgoing) []broker.OutgoingMessage {
	var batch []broker.OutgoingMessage
	bytes := 0
	for _, m := range pending {
		if m.To != pending[0].To || len(batch) == broker.SendBatchLimit || len(batch) > 0 && m.IsPackagePart() {
			break
		}
		bytes += len(m.OpID) + len(m.Body) + 64
		if len(batch) > 0 && bytes > broker.MaxMessageBody/6 {
			break
		}
		batch = append(batch, broker.OutgoingMessage{OpID: m.OpID, Body: m.Body})
	}
	return batch
}

func (s *Supervisor) readInbox(ctx context.Context, n broker.Network) string {
	problem, _ := s.receiveInbox(ctx, n, false)
	return problem
}

func (s *Supervisor) receiveInbox(ctx context.Context, n broker.Network, allowSend bool) (incoming, outgoing string) {
	for batch := 0; batch < 8; batch++ {
		cursor, err := s.store.NetCursor(n.BrokerID)
		if err != nil {
			return "сообщения сети не читаются: " + err.Error(), outgoing
		}
		var messages []broker.Message
		fetch := func() { messages, err = s.server.Inbox(ctx, n, cursor) }
		if allowSend && outgoing == "" {
			outgoing = s.duringNetworkPoll(ctx, n, fetch)
		} else {
			fetch()
		}
		if errors.Is(err, broker.ErrRevoked) {
			if clearErr := s.store.DropSharedChatAccess(n.BrokerID, n.Self, ""); clearErr != nil {
				return clearErr.Error(), outgoing
			}
			s.notifyWindowChanges()
		}
		if errors.Is(err, broker.ErrNetworkChanged) {
			return "", outgoing
		}
		if ctx.Err() == nil {
			s.noteInboxContact(n, err != nil)
		}
		if err != nil {
			return "сообщения сети не получены: " + err.Error(), outgoing
		}
		if problem := s.applyInbox(ctx, n, messages); problem != "" {
			return problem, outgoing
		}
		if len(messages) < broker.InboxBatch {
			return "", outgoing
		}
	}
	return "", outgoing
}

// Publish fresh local presence after an authenticated inbox exchange reconnects.
// Check once more to pick up peers that published just after our first report.
func (s *Supervisor) noteInboxContact(n broker.Network, offline bool) {
	if s.net.presenceNetwork != n {
		s.net.presenceNetwork = n
		s.net.lastRecovery = time.Time{}
		s.net.presenceOffline = false
		s.net.presenceFollowUp = time.Time{}
	}
	if offline {
		s.net.presenceOffline = true
		s.net.presenceFollowUp = time.Time{}
		return
	}
	if s.net.presenceOffline {
		s.net.presenceOffline = false
		// One dropped inbox response must not start a storm of presence,
		// storage and chat requests on an already busy connection.
		if time.Since(s.net.lastRecovery) < broker.PresenceInterval {
			return
		}
		s.net.lastRecovery = time.Now()
		s.net.presenceFollowUp = s.net.lastRecovery.Add(networkInterval)
		s.resumeChatDelivery()
		s.wakeStorage()
		s.server.NotifyPresence()
		return
	}
	if !s.net.presenceFollowUp.IsZero() && !time.Now().Before(s.net.presenceFollowUp) {
		s.net.presenceFollowUp = time.Time{}
		s.server.NotifyPresence()
	}
}

// applyInbox is called only by the network loop. A periodic read may
// already have committed part of a watch response while it was in flight.
func (s *Supervisor) applyInbox(ctx context.Context, n broker.Network, messages []broker.Message) string {
	if len(messages) == 0 {
		return ""
	}
	cursor, err := s.store.NetCursor(n.BrokerID)
	if err != nil {
		return "сообщения сети не читаются: " + err.Error()
	}
	var refreshTasks bool
	for _, m := range messages {
		if m.Seq <= cursor {
			continue
		}
		handled, err := s.handleSharedChat(ctx, n, m)
		if err != nil {
			return "сообщение сети не применено: " + err.Error()
		}
		if handled {
			continue
		}
		if handled, err := s.handleSignIn(n, m); handled {
			if err != nil {
				return "Не удалось принять сообщение входа"
			}
			continue
		}
		if handled, err := s.handleKeyCopy(n, m); handled {
			if err != nil {
				return "сообщение сети не применено: " + err.Error()
			}
			continue
		}
		handled, err = s.handleRemoteLocalModel(ctx, n, m)
		if err != nil {
			return "сообщение сети не применено: " + err.Error()
		}
		if handled {
			continue
		}
		if handled, err := s.store.ApplyPackageFrame(n.BrokerID, core.NetIncoming{Seq: m.Seq, From: m.From, OpID: m.OpID, Body: m.Body}); handled {
			if err != nil {
				return "не удалось принять пакет обновления: " + err.Error()
			}
			continue
		}
		if desc, progress := core.NetDescribe(m.Body); !progress {
			if strings.HasPrefix(desc, "agent_version ") || strings.HasPrefix(desc, "agent_version_request ") {
				if held, local, ok := m.DeliveryTiming(); ok && held <= 2*time.Minute && local <= 2*time.Minute {
					// Older brokers round enqueue times down to a second.
					desc += fmt.Sprintf(" broker wait <=%dms local inbox %dms", held.Milliseconds()+1, local.Milliseconds())
				}
			}
			journal.Printf("received from %s: %s", s.peerName(m.From), desc)
		}
		if err := s.store.ApplyNet(n.BrokerID, core.NetIncoming{Seq: m.Seq, From: m.From, OpID: m.OpID, Body: m.Body}); err != nil {
			return "сообщение сети не применено: " + err.Error()
		}
		wake := core.CommittedInboxWakes(m.Body)
		refreshTasks = refreshTasks || wake.TaskList
		if wake.Steer {
			s.tasks.wakeSteer("")
		}
		if wake.CLI {
			s.wakeCLI()
			s.wakeTaskOutbox()
		}
		if wake.Storage {
			s.wakeStorage()
		}
		if wake.Version {
			s.wakeAgentVersions()
		}
	}
	// Publish before sending edit receipts, then read on receipt at the
	// requester. Coalesce the batch. A failed refresh must not delay a
	// durable reply until the following periodic publication succeeds.
	if refreshTasks {
		s.exchangeTaskLists(ctx, n, false)
	}
	if messages[len(messages)-1].Seq > cursor {
		s.wakeTaskDispatch()
		s.notifyWindowChanges()
	}
	return ""
}

type partReceipt struct {
	network broker.Network
	message core.NetOutgoing
	err     error
}

func (s *Supervisor) startPart(ctx context.Context, n broker.Network, m core.NetOutgoing) {
	done := s.net.uploadDone
	s.net.uploadActive = true
	go func() {
		done <- partReceipt{n, m, s.server.Send(ctx, n, m.To, m.OpID, m.Body)}
	}()
}

func (s *Supervisor) finishPart(r partReceipt) {
	s.net.uploadActive = false
	if errors.Is(r.err, broker.ErrNetworkChanged) {
		return
	}
	current, ok := s.server.Network()
	if !ok || current != r.network {
		return
	}
	if problem := s.recordDelivery(r.message, r.err); problem != "" {
		s.setNetworkProblem(problem)
		if errors.Is(r.err, broker.ErrMailboxFull) {
			// Leave this recipient out until the regular tick, and let
			// other computers continue immediately.
			s.net.fullUploads = append(s.net.fullUploads, r.message.To)
			s.wakeTaskOutbox()
		}
		return
	}
	s.net.yieldedPart = true
	s.wakeTaskOutbox()
}

// Only confirmed operations leave the durable queue. An ambiguous transport
// error retains the operation ID for the broker's normal replay protection.
func (s *Supervisor) recordDelivery(m core.NetOutgoing, err error) string {
	switch {
	case err == nil:
		if desc, progress := core.NetDescribe(m.Body); !progress {
			journal.Printf("sent to %s: %s", s.peerName(m.To), desc)
		}
		err = s.store.NetDeliverySent(m)
		s.net.mu.Lock()
		delete(s.net.fullNoted, m.To)
		s.net.mu.Unlock()
	case errors.Is(err, broker.ErrRecipient), errors.Is(err, broker.ErrBadMessage):
		desc, _ := core.NetDescribe(m.Body)
		journal.Printf("not delivered (a task reply waits for that computer, anything else is dropped): to %s: %s: %v", s.peerName(m.To), desc, err)
		err = s.store.NetDeliveryRefused(m)
	case errors.Is(err, broker.ErrMailboxFull):
		s.net.mu.Lock()
		if s.net.fullNoted == nil {
			s.net.fullNoted = map[string]bool{}
		}
		first := !s.net.fullNoted[m.To]
		s.net.fullNoted[m.To] = true
		s.net.mu.Unlock()
		if first {
			desc, _ := core.NetDescribe(m.Body)
			journal.Printf("mailbox of %s is full; its messages wait, first: %s", s.peerName(m.To), desc)
		}
		return "задачи не отправлены: " + err.Error()
	default:
		desc, _ := core.NetDescribe(m.Body)
		journal.Printf("send failed, kept for the next round: to %s: %s: %v", s.peerName(m.To), desc, err)
		return "задачи не отправлены: " + err.Error()
	}
	if err != nil {
		return "очередь сообщений не обновлена: " + err.Error()
	}
	return ""
}
