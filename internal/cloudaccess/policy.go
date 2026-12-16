// Package cloudaccess defines which cloud routes this build supports.
// Device permissions can narrow these lists, never expand them. Direct CLI
// execution on a personal project computer and local inference are separate.
package cloudaccess

import "slices"

// The original Team assignment protocol has one executor type, Claude.
// Only protocol tests populate this list with their simulated executor.
var TeamExecutorProviders = []string{}

func TeamAssignments() bool { return slices.Contains(TeamExecutorProviders, "claude") }

var teamSplitProviders = []string{}

func TeamAgents() bool { return len(teamSplitProviders) > 0 }

// A split CLI receives a new request from the Kotel tool loop on every turn.
// Only enable reviewed routes. In particular, do not repurpose Antigravity as
// a decision backend. Whole tasks on the computer running its CLI are separate.
// Empty in production. Protocol tests simulate approved providers.
var PersonalSplitProviders []string

func PersonalProviders() []string { return slices.Clone(PersonalSplitProviders) }

func Split(provider string, team bool) bool {
	if team {
		return slices.Contains(teamSplitProviders, provider)
	}
	return slices.Contains(PersonalProviders(), provider)
}
