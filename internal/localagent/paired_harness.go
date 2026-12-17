package localagent

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// Only the private CLI sees this alias. The peer always receives the ID
// selected from the current runtime, including on subsequent tool turns.
const harnessModelAlias = "kotel-ninfer"

func pairedHarnessLookup(opts RunOptions) bool {
	ep := opts.Snapshot.Endpoint
	h := opts.Snapshot.Agent.Harness
	_, external := HarnessPackages[h]
	return opts.Client == nil && external &&
		ep.Mode == EndpointModeNetworkProxy && ep.usesNInferRuntime() && opts.Snapshot.EffectiveModel() != ""
}

// Preserve the rest of the request byte for byte, including large integers,
// nested model arguments and the provider's prompt serialization.
func pairedHarnessBody(r io.Reader, id string) ([]byte, error) {
	const limit = 8 << 20
	raw, err := io.ReadAll(io.LimitReader(r, limit+1))
	invalid := errors.New("invalid paired model request")
	if err != nil || len(raw) > limit || !json.Valid(raw) {
		return nil, invalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if first, _ := d.Token(); first != json.Delim('{') {
		return nil, invalid
	}
	var start, end int64
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return nil, invalid
		}
		var v json.RawMessage
		if err := d.Decode(&v); err != nil {
			return nil, invalid
		}
		if s, ok := key.(string); ok && strings.EqualFold(s, "model") {
			var alias string
			if key != "model" || end != 0 || json.Unmarshal(v, &alias) != nil || alias != harnessModelAlias {
				return nil, invalid
			}
			end = d.InputOffset()
			start = end - int64(len(v))
		}
	}
	if end == 0 || id == "" {
		return nil, invalid
	}
	name, _ := json.Marshal(id)
	if int64(len(raw))-(end-start)+int64(len(name)) > limit {
		return nil, invalid
	}
	return bytes.Join([][]byte{raw[:start], name, raw[end:]}, nil), nil
}
