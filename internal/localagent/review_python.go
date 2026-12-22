package localagent

import (
	"fmt"
	"regexp"
	"strings"
)

// Only inspect simple nearby statements. Never import or execute the workspace.
// A tuple write can be conditional, so point out the evidence and let the
// worker check reachability. Prefer that finding over softer algorithm hints.
var (
	tupleBinding  = regexp.MustCompile(`^([A-Za-z_]\w*)\s*=\s*\(\s*[-+]?\w+\s*,(?:\s*[-+]?\w+\s*,)*\s*(?:[-+]?\w+)?\s*\)$`)
	itemWrite     = regexp.MustCompile(`^([A-Za-z_]\w*)\s*\[\w+\]\s*=\s*[^=\s]`)
	lookupBinding = regexp.MustCompile(`^([A-Za-z_]\w*)\s*=\s*\w+\.get\(\w+\)$`)
)

func pythonStateReview(content string) string {
	checkLookup := strings.Contains(content, ".get(") && strings.Contains(content, " is not None:")
	checkTuple := strings.Contains(content, "]") && strings.Contains(content, ",")
	if !checkLookup && !checkTuple {
		return ""
	}
	var lookup string
	const lineLimit = 2048
	lines := strings.SplitN(content, "\n", lineLimit+1)
	lines = lines[:min(len(lines), lineLimit)]
	for i, line := range lines {
		raw, _, _ := strings.Cut(line, "#")
		stmt := strings.TrimSpace(raw)
		if !strings.Contains(stmt, "=") {
			continue
		}
		if checkTuple && strings.HasSuffix(stmt, ")") {
			if m := tupleBinding.FindStringSubmatch(stmt); m != nil {
				if j := nearbyTupleWrite(lines, i, m[1]); j > 0 {
					return fmt.Sprintf("Check lines %d and %d. A tuple is immutable. An indexed write will fail if reached. Trace the stored values through the return. In a search, verify both taking and declining each optional action before comparing outcomes. ", i+1, j+1)
				}
			}
		}
		if checkLookup && lookup == "" && strings.Contains(stmt, ".get(") {
			if j := nearbyNoneResult(lines, i, stmt); j > 0 {
				lookup = fmt.Sprintf("Check lines %d and %d. Can a cached None be mistaken for a missing entry and trigger repeated work? Verify a repeated infeasible case. ", i+1, j+1)
			}
		}
	}
	return lookup
}

func pythonIndent(line string) int {
	return len(line) - len(strings.TrimLeft(line, " \t"))
}

// Only cross simple guards. Any other statement might rebind the name.
func nearbyTupleWrite(lines []string, i int, name string) int {
	for j := i + 1; j < min(i+6, len(lines)); j++ {
		raw, _, _ := strings.Cut(lines[j], "#")
		next := strings.TrimSpace(raw)
		if next == "" {
			continue
		}
		if pythonIndent(raw) < pythonIndent(lines[i]) {
			break
		}
		if strings.HasPrefix(next, "if ") && strings.HasSuffix(next, ":") && !strings.Contains(next, ":=") {
			continue
		}
		if write := itemWrite.FindStringSubmatch(next); write != nil && write[1] == name {
			return j
		}
		break
	}
	return -1
}

// A .get() followed by a None check is common. Only ask about negative
// caching when a nearby branch also produces None.
func nearbyNoneResult(lines []string, i int, stmt string) int {
	m := lookupBinding.FindStringSubmatch(stmt)
	if m == nil || i+1 >= len(lines) || strings.TrimSpace(lines[i+1]) != "if "+m[1]+" is not None:" {
		return -1
	}
	for j := i + 2; j < min(i+14, len(lines)); j++ {
		raw, _, _ := strings.Cut(lines[j], "#")
		next := strings.TrimSpace(raw)
		if next == "" {
			continue
		}
		if pythonIndent(raw) < pythonIndent(lines[i]) || strings.HasPrefix(next, "def ") {
			break
		}
		if next == "return None" || strings.HasSuffix(next, " else None") {
			return j
		}
	}
	return -1
}
