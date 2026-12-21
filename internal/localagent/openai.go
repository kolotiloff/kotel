package localagent

import "strings"

// OpenAIEndpoint is a reserved internal route, never a URL from a peer.
const OpenAIEndpoint = "kotel-openai-"
const OpenAISelf = "kotel-self"

func (ep EndpointConfig) isOpenAIRoute() bool {
	_, route, network := ParseNetworkEndpointID(ep.ID)
	return ep.Mode == EndpointModeNetworkProxy && network && strings.HasPrefix(route, OpenAIEndpoint) && ep.Engine == "openai"
}

func ValidAPIHarness(id string) bool {
	_, ok := HarnessPackages[id]
	return id == "kotel" || ok
}

// Carry the task's harness to the payer alongside the route. The plain form
// remains valid for pre-existing snapshots that use the key's default.
func APIEndpoint(route, harness string) string {
	if harness != "" {
		return OpenAIEndpoint + harness + "." + route
	}
	return OpenAIEndpoint + route
}

func ParseAPIEndpoint(endpoint string) (route, harness string, ok bool) {
	token, ok := strings.CutPrefix(endpoint, OpenAIEndpoint)
	if !ok {
		return "", "", false
	}
	if h, r, found := strings.Cut(token, "."); found {
		return r, h, ValidAPIHarness(h)
	}
	return token, "", true
}
