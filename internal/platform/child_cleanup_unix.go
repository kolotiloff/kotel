//go:build unix

package platform

import (
	"syscall"
	"time"
)

// Only short-lived commands use this fallback. The shell may exit on TERM
// before a child does. Record the children while the original leader is
// still present, never by looking up an orphaned group number alone.
type childGroupWitnesses struct {
	boot    string
	group   int
	members map[Proc]bool
}

func childWitnesses(leader Observation, boot string, live []Proc) *childGroupWitnesses {
	if leader.PID <= 1 || leader.PID != leader.PGID || leader.StartToken == "" || boot == "" || boot != leader.BootID {
		return nil
	}
	seen := false
	children := &childGroupWitnesses{boot: boot, group: leader.PGID, members: make(map[Proc]bool)}
	for _, p := range live {
		if p.PGID != leader.PGID {
			continue
		}
		if p.PID == leader.PID {
			seen = p.StartToken == leader.StartToken
		} else if p.PID > 1 && p.StartToken != "" {
			children.members[p] = true
		}
	}
	if !seen || len(children.members) == 0 {
		return nil
	}
	return children
}

// Reject a new boot, a recycled leader or any unrecognized group member.
func (children *childGroupWitnesses) survives(boot string, live []Proc) bool {
	if children == nil || boot != children.boot {
		return false
	}
	found := false
	for _, p := range live {
		if p.PID == children.group {
			return false
		}
		if p.PGID != children.group {
			continue
		}
		if !children.members[p] {
			return false
		}
		found = true
	}
	return found
}

func childCleanup(obs Observation) func(time.Time) {
	boot, live, err := Snapshot()
	if err != nil {
		return nil
	}
	children := childWitnesses(obs, boot, live)
	if children == nil {
		return nil
	}
	return func(deadline time.Time) {
		for {
			boot, live, err := Snapshot()
			if err != nil || !children.survives(boot, live) {
				return
			}
			if time.Until(deadline) <= 0 {
				_ = syscall.Kill(-obs.PGID, syscall.SIGKILL)
				return
			}
			time.Sleep(min(100*time.Millisecond, time.Until(deadline)))
		}
	}
}
