package broker

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"strings"
	"time"
)

// readyRetry is how long a computer reports without readiness after the
// host refused it.
const readyRetry = 10 * time.Minute

// usageRefresh is how often a computer repeats its unchanged usage, in
// case the host lost it (T-076). A change is sent at the next report.
const usageRefresh = 10 * time.Minute

// SetPresence sets how this computer describes its agents to its network.
func (s *Service) SetPresence(fn func() (Presence, error)) {
	s.mu.Lock()
	s.presence = fn
	s.mu.Unlock()
}

// NotifyPresence asks the reporting loop to publish current state soon.
func (s *Service) NotifyPresence() {
	select {
	case s.presenceWake <- struct{}{}:
	default:
	}
}

// RunPresence reports this computer's agents every PresenceInterval until
// ctx ends: to the hosted broker directly, and to the broker this computer
// joined. Reporting is a status update that the next round replaces, so a
// failed round is shown and simply not repeated early.
func (s *Service) RunPresence(ctx context.Context) {
	ticker := time.NewTicker(PresenceInterval)
	defer ticker.Stop()
	for {
		s.ReportPresence(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-s.presenceWake:
		}
	}
}

// Only for read-only status probes after a dropped transport response.
func waitForStatusProbe(ctx context.Context) error {
	select {
	case <-time.After(time.Duration(200+rand.IntN(301)) * time.Millisecond):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// ReportPresence makes one round of reports.
func (s *Service) ReportPresence(ctx context.Context) {
	s.mu.Lock()
	fn := s.presence
	s.mu.Unlock()
	if fn == nil {
		return
	}
	p, err := fn()
	if err != nil {
		return
	}
	// A host name or coordinator label that is not one plain line is left
	// out rather than holding back the whole report.
	if p.Name != "" && !validDeviceName(p.Name) {
		p.Name = ""
	}
	if p.Coordinator != "" && !validDeviceName(p.Coordinator) {
		p.Coordinator = "coordinator"
	}
	p.publishable()
	if !p.valid() {
		return
	}
	s.mu.Lock()
	if s.broker != nil {
		_ = s.broker.Report(s.broker.HostPeerID(), p)
	}
	transferRevision := s.transferRevision
	var c *Connection
	if s.member != nil {
		copied := *s.member
		c = &copied
	}
	s.mu.Unlock()
	if c == nil {
		return
	}
	call, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	to := c.BrokerID + "/" + c.DeviceID
	sent := ""
	if p.Usage != nil {
		sent = UsageHash(p.Usage.Days)
	}
	s.mu.Lock()
	if s.usageTo != to {
		// Capabilities learned on the previous network do not apply here.
		s.usageTo, s.usageSent, s.usageCopies = to, "", nil
		s.workspaceSkip, s.workspaceHints = time.Time{}, nil
		s.sand3DSkip = time.Time{}
		s.openAISkip = time.Time{}
		s.harnessDefaultSkip = time.Time{}
		s.sharedReportsSkip, s.sharedHistorySkip = time.Time{}, time.Time{}
		s.extendedHarnessSkip, s.modelDetailsSkip = time.Time{}, time.Time{}
		s.nativeLevelsSkip, s.localInventorySkip, s.launcherDisabledSkip = time.Time{}, time.Time{}, time.Time{}
	}
	skipHarnessDefault := time.Now().Before(s.harnessDefaultSkip)
	skipOpenAI := time.Now().Before(s.openAISkip)
	skipSand3D := time.Now().Before(s.sand3DSkip)
	skipReady := time.Now().Before(s.readySkip)
	skipLauncherDisabled := time.Now().Before(s.launcherDisabledSkip)
	skipSharedReports := time.Now().Before(s.sharedReportsSkip)
	skipSharedHistory := time.Now().Before(s.sharedHistorySkip)
	skipExtendedHarnesses := time.Now().Before(s.extendedHarnessSkip)
	skipModelDetails := time.Now().Before(s.modelDetailsSkip)
	skipNativeLevels := time.Now().Before(s.nativeLevelsSkip)
	skipInventory := time.Now().Before(s.localInventorySkip)
	if time.Now().Before(s.versionSkip) {
		p.Version = ""
	}
	if time.Now().Before(s.computerSkip) {
		p.Computer = ""
	}
	if time.Now().Before(s.outboxSkip) {
		p.Outbox, p.Workers = nil, nil
	}
	if time.Now().Before(s.updatePendingSkip) {
		p.UpdatePending = false
	}
	if !p.UpdatePending || time.Now().Before(s.updateRequestSkip) {
		p.UpdateRequestID = ""
	}
	if time.Now().Before(s.workspaceSkip) {
		p.omitSplitWorkspace()
	}
	if time.Now().Before(s.authenticationSkip) {
		p.Agents = withoutAgentAuthentication(p.Agents)
	}
	if time.Now().Before(s.limitSkip) {
		p.Agents = plainLimits(p.Agents)
	}
	// Usage goes only when it changed, or rarely to refresh (T-076).
	if time.Now().Before(s.usageSkip) || (sent == s.usageSent && time.Since(s.usageAt) < usageRefresh) {
		p.Usage = nil
	}
	if len(s.usageCopies) > 0 && !time.Now().Before(s.usageSkip) {
		p.UsageSeen = map[string]string{}
		for peer, u := range s.usageCopies {
			p.UsageSeen[peer] = u.Hash
		}
	}
	if p.UpdateRequestID == "" || time.Now().Before(s.updateInstallingSkip) {
		p.UpdateInstalling = false
	}
	s.mu.Unlock()
	if skipReady {
		p.Ready = nil
	} else if skipLauncherDisabled && p.Ready != nil {
		ready := *p.Ready
		ready.LauncherDisabled = false
		p.Ready = &ready
	}
	if skipInventory {
		p.LocalModels, p.LocalAgents = nil, nil
	}
	if skipModelDetails {
		p.omitModelDetails()
	} else if skipExtendedHarnesses {
		p.omitExtendedHarnesses()
	}
	if skipHarnessDefault {
		p.omitHarnessDefaults()
	}
	if skipNativeLevels {
		p.omitNativeLevels()
	}
	if p.Ready != nil && (skipOpenAI || skipSand3D || skipSharedHistory || skipSharedReports) {
		ready := *p.Ready
		if skipOpenAI {
			ready.OpenAI = nil
			ready.APIHarnesses = nil
		}
		ready.Sand3D = ready.Sand3D && !skipSand3D
		ready.SharedReports = ready.SharedReports && !skipSharedReports
		ready.SharedHistory = ready.SharedHistory && !skipSharedHistory
		p.Ready = &ready
	}
	// Never remove unrelated capabilities when an older broker rejects
	// the new flag. Leave the caller's readiness snapshot untouched.
	resp, err := reportRoster(call, *c, p)
	omitHarnessDefault := errors.Is(err, errPresenceRefused) && p.omitHarnessDefaults()
	if omitHarnessDefault {
		resp, err = reportRoster(call, *c, p)
	}
	omitOpenAI := errors.Is(err, errPresenceRefused) && p.Ready != nil && (p.Ready.OpenAI != nil || len(p.Ready.APIHarnesses) > 0)
	if omitOpenAI {
		r := *p.Ready
		r.OpenAI = nil
		r.APIHarnesses = nil
		p.Ready = &r
		resp, err = reportRoster(call, *c, p)
	}
	omitSand3D := errors.Is(err, errPresenceRefused) && p.Ready != nil && p.Ready.Sand3D
	if omitSand3D {
		r := *p.Ready
		r.Sand3D = false
		p.Ready = &r
		resp, err = reportRoster(call, *c, p)
	}
	if errors.Is(err, errPresenceRefused) && p.omitSplitWorkspace() {
		s.mu.Lock()
		s.workspaceSkip = time.Now().Add(readyRetry)
		s.mu.Unlock()
		resp, err = reportRoster(call, *c, p)
	}
	// 1.0.42 validates harness names but understands placement, context and
	// the first three runners. Keep those fields across the downgrade.
	omitExtended := errors.Is(err, errPresenceRefused) && p.omitExtendedHarnesses()
	if omitExtended {
		resp, err = reportRoster(call, *c, p)
	}
	omitDetails := errors.Is(err, errPresenceRefused) && p.omitModelDetails()
	if omitDetails {
		resp, err = reportRoster(call, *c, p)
	}
	// Before 1.0.39 a broker rejects all three additions in the same
	// report. Cache every omission in the first accepted combination.
	omitLevels := errors.Is(err, errPresenceRefused) && p.omitNativeLevels()
	if omitLevels {
		resp, err = reportRoster(call, *c, p)
	}
	omitReports := errors.Is(err, errPresenceRefused) && p.Ready != nil && p.Ready.SharedReports
	if omitReports {
		ready := *p.Ready
		ready.SharedReports = false
		p.Ready = &ready
		resp, err = reportRoster(call, *c, p)
	}
	omitHistory := errors.Is(err, errPresenceRefused) && p.Ready != nil && p.Ready.SharedHistory
	if omitHistory {
		ready := *p.Ready
		ready.SharedHistory = false
		p.Ready = &ready
		resp, err = reportRoster(call, *c, p)
	}
	// 1.0.31 and 1.0.32 predate local inventories. Never advertise a
	// model without its sharing scope to a host that refused that scope.
	omitInventory := errors.Is(err, errPresenceRefused) && (len(p.LocalModels) != 0 || len(p.LocalAgents) != 0)
	if omitInventory {
		p.LocalModels, p.LocalAgents = nil, nil
		resp, err = reportRoster(call, *c, p)
	}
	peers := resp.Peers
	if errors.Is(err, errPresenceRefused) && p.Ready != nil && p.Ready.LauncherDisabled {
		// A server before T-442 still understands the rest of readiness.
		ready := *p.Ready
		ready.LauncherDisabled = false
		p.Ready = &ready
		resp, err = reportRoster(call, *c, p)
		peers = resp.Peers
		if err == nil {
			s.mu.Lock()
			s.launcherDisabledSkip = time.Now().Add(readyRetry)
			s.mu.Unlock()
		}
	}
	if errors.Is(err, errPresenceRefused) && hasAgentAuthentication(p.Agents) {
		// Preserve existing limit windows when a host only lacks auth status.
		s.mu.Lock()
		s.authenticationSkip = time.Now().Add(readyRetry)
		s.mu.Unlock()
		p.Agents = withoutAgentAuthentication(p.Agents)
		peers, err = Report(call, *c, p)
	}
	if errors.Is(err, errPresenceRefused) && p.UpdateInstalling {
		s.mu.Lock()
		s.updateInstallingSkip = time.Now().Add(readyRetry)
		s.mu.Unlock()
		p.UpdateInstalling = false
		peers, err = Report(call, *c, p)
	}
	if errors.Is(err, errPresenceRefused) && p.UpdateRequestID != "" {
		s.mu.Lock()
		s.updateRequestSkip = time.Now().Add(readyRetry)
		s.mu.Unlock()
		p.UpdateRequestID = ""
		peers, err = Report(call, *c, p)
	}
	// A stuck mailbox is not part of this report. Drop the fields an older
	// host refuses before touching model names, so a refusal of one field
	// does not publish an empty model list (T-173).
	if errors.Is(err, errPresenceRefused) && (p.Outbox != nil || p.Workers != nil) {
		// A host before 0.67 refuses the fields (T-150, T-149).
		s.mu.Lock()
		s.outboxSkip = time.Now().Add(readyRetry)
		s.mu.Unlock()
		p.Outbox, p.Workers = nil, nil
		peers, err = Report(call, *c, p)
	}
	if errors.Is(err, errPresenceRefused) && p.UpdatePending {
		// A host before T-155 refuses the field. Dropped before the model
		// names for the same reason (T-173).
		s.mu.Lock()
		s.updatePendingSkip = time.Now().Add(readyRetry)
		s.mu.Unlock()
		p.UpdatePending = false
		peers, err = Report(call, *c, p)
	}
	if errors.Is(err, errPresenceRefused) && extendedLimits(p.Agents) {
		// A host before 0.80 refuses the checked limit fields (T-191).
		// Dropped before the model names for the same reason (T-173).
		s.mu.Lock()
		s.limitSkip = time.Now().Add(readyRetry)
		s.mu.Unlock()
		p.Agents = plainLimits(p.Agents)
		peers, err = Report(call, *c, p)
	}
	if errors.Is(err, errPresenceRefused) {
		// A host that rejects an effort name still gets the plain names.
		// This runs before the older fields are removed, so a rejection of
		// the names does not also hide the version and the readiness.
		legacy := p
		legacy.Agents = append([]PresenceAgent(nil), p.Agents...)
		changed := false
		for i, a := range legacy.Agents {
			var models []string
			for _, m := range a.Models {
				if strings.Contains(m, "[effort=") {
					changed = true
				} else {
					models = append(models, m)
				}
			}
			legacy.Agents[i].Models = models
		}
		if changed {
			p = legacy
			peers, err = Report(call, *c, p)
		}
	}
	if errors.Is(err, errPresenceRefused) && p.Computer != "" {
		// A host before 0.61 refuses the field (T-132).
		s.mu.Lock()
		s.computerSkip = time.Now().Add(readyRetry)
		s.mu.Unlock()
		p.Computer = ""
		peers, err = Report(call, *c, p)
	}
	if errors.Is(err, errPresenceRefused) && p.Version != "" {
		// A host older than versions refuses the field (T-078).
		s.mu.Lock()
		s.versionSkip = time.Now().Add(readyRetry)
		s.mu.Unlock()
		p.Version = ""
		peers, err = Report(call, *c, p)
	}
	if errors.Is(err, errPresenceRefused) && (p.Usage != nil || p.UsageSeen != nil) {
		// A host older than usage refuses the fields (T-076).
		s.mu.Lock()
		s.usageSkip = time.Now().Add(readyRetry)
		s.mu.Unlock()
		p.Usage, p.UsageSeen = nil, nil
		peers, err = Report(call, *c, p)
	}
	if errors.Is(err, errPresenceRefused) && p.Ready != nil {
		// A host older than readiness refuses the field; report without it
		// and try it again later, after the host may have been updated.
		s.mu.Lock()
		s.readySkip = time.Now().Add(readyRetry)
		s.mu.Unlock()
		p.Ready = nil
		peers, err = Report(call, *c, p)
	}
	// A truncated connection can lose just the presence reply while other
	// traffic is flowing. Verify reachability without resending the report
	// or advancing the roster, capability or usage timestamps.
	contact := false
	if lostPresenceReply(err) && call.Err() == nil {
		check, stop := context.WithTimeout(call, 3*time.Second)
		// Let simultaneous short requests drain before the single read-only
		// probe. Stagger probes from members behind the same NAT.
		checkErr := waitForStatusProbe(check)
		if checkErr == nil {
			_, checkErr = Check(check, *c)
		}
		stop()
		contact = checkErr == nil
		if checkErr != nil {
			err = checkErr
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.member == nil || *s.member != *c {
		return
	}
	// Repeated resets must never extend the grace period themselves. Only
	// authenticated contact with this membership starts a new interval.
	if err == nil || contact {
		s.lastMemberRead = time.Now()
	}
	if lostPresenceReply(err) && s.reachable && time.Since(s.lastMemberRead) < PresenceInterval {
		contact = true
	}
	s.checkedAt, s.reachable, s.memberErr = time.Now().UTC().Format(time.RFC3339), err == nil, ""
	if err != nil {
		s.memberErr = err.Error()
		if contact {
			s.reachable = true
			s.memberErr = "Сервер доступен, обновление списка компьютеров не подтверждено"
		}
		return
	}
	retry := time.Now().Add(readyRetry)
	if omitHarnessDefault {
		s.harnessDefaultSkip = retry
	}
	if omitOpenAI {
		s.openAISkip = retry
	}
	if omitSand3D {
		s.sand3DSkip = retry
	}
	if omitExtended {
		s.extendedHarnessSkip = retry
	}
	if omitDetails {
		s.modelDetailsSkip = retry
	}
	if omitLevels {
		s.nativeLevelsSkip = retry
	}
	if omitReports {
		s.sharedReportsSkip = retry
	}
	if omitHistory {
		s.sharedHistorySkip = retry
	}
	if omitInventory {
		s.localInventorySkip = retry
	}
	if p.Usage != nil && s.usageTo == to {
		s.usageSent, s.usageAt = sent, time.Now()
	}
	s.peers, s.peersAt = s.keepUsage(to, peers), time.Now()
	// The broker now lists this computer under the name in its own roster
	// entry: the reported name, or the old one if the host refused it (a
	// name another computer has). A host before preview.37 ignores the name
	// and keeps the one it joined with.
	name := p.Name
	for _, peer := range peers {
		if peer.ID == c.DeviceID && validDeviceName(peer.Name) {
			name = peer.Name
		}
	}
	if p.Name != "" && s.member.DeviceName != name {
		s.member.DeviceName = name
		if raw, err := json.Marshal(s.member); err == nil {
			_ = writeFile(s.connectionPath(), raw)
		}
	}
	assignedName := resp.AssignedName
	assignedFn := s.assignedName
	transfer := resp.Transfer
	redirect := resp.Redirect
	if transfer != nil && s.transferRevision == transferRevision {
		// If the failure report was lost, an older stage on the source
		// cannot establish the outcome of the local attempt.
		keepFailure := s.transferStatus != nil && s.transferStatus.ID == transfer.ID &&
			s.transferStatus.State == transferStateUncertain &&
			(transfer.State == transferStatePreparing || transfer.State == transferStateCopying)
		if !keepFailure {
			s.transferStatus = transfer
		}
	}
	acceptTransfer := transfer != nil && transfer.State == transferStatePreparing &&
		transfer.Target == s.member.DeviceID && s.transferAttempt != transfer.ID &&
		s.transferRevision == transferRevision
	if acceptTransfer {
		s.transferAttempt = transfer.ID
	}
	memberCopy := *s.member
	s.mu.Unlock()
	if assignedName != "" && assignedFn != nil && validDeviceName(assignedName) {
		_ = assignedFn(assignedName)
		s.NotifyPresence()
	}
	if acceptTransfer {
		s.acceptServerTransfer(ctx, memberCopy, *transfer)
	} else if redirect != nil {
		s.followServerRedirect(ctx, memberCopy, *redirect)
	}
	s.mu.Lock()
}

// keepUsage fills in the usage the roster left out because this computer
// already holds that version, and remembers the rest. Called with mu held.
func (s *Service) keepUsage(to string, peers []Peer) []Peer {
	if s.usageTo != to {
		return peers
	}
	copies := map[string]PresenceUsageReport{}
	for i, p := range peers {
		if p.Usage == nil {
			continue
		}
		u := *p.Usage
		if old, ok := s.usageCopies[p.ID]; ok && u.Days == nil && old.Hash == u.Hash {
			u = old
		}
		copies[p.ID] = u
		peers[i].Usage = &u
	}
	s.usageCopies = copies
	return peers
}
