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
	lookupBinding = regexp.MustCompile(`^([A-Za-z_]\w*)\s*=\s*(\w+)\.get\((\w+)\)$`)
)

func pythonStateReview(content string) string {
	checkPair := strings.Contains(content, " is None or ") && strings.Contains(content, ",")
	checkInputs := strings.HasPrefix(content, "def ") && strings.Contains(content, ",")
	checkUnpack := strings.Contains(content, "None") && strings.Contains(content, "def ") && strings.Contains(content, ",")
	checkResult := strings.Contains(content, " else None") && strings.Contains(content, "def ")
	checkLookup := strings.Contains(content, ".get(") && strings.Contains(content, " is not None:")
	checkTuple := strings.Contains(content, "]") && strings.Contains(content, ",")
	checkTable := strings.Contains(content, "][") && strings.Contains(content, " is not None:")
	checkTransitions := strings.Contains(content, "][") && (strings.Contains(content, "[0][") || strings.Contains(content, "while "))
	checkNested := strings.Contains(content, "nonlocal ")
	checkZero := strings.Contains(content, "def ") && strings.Contains(content, "==") && strings.Contains(content, "return")
	if !checkNested && !checkZero && !checkPair && !checkInputs && !checkUnpack && !checkResult && !checkLookup && !checkTuple && !checkTable && !checkTransitions {
		return ""
	}
	var lookup, choices string
	const lineLimit = 2048
	lines := strings.SplitN(content, "\n", lineLimit+1)
	complete := len(lines) <= lineLimit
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
					return fmt.Sprintf("Check lines %d and %d. A tuple is immutable. An indexed write will fail if reached. Preserve indexed reads. After fixing that, check sign changes on return against stored values. For optional updates trace whether the unchanged candidate is still considered. ", i+1, j+1)
				}
			}
		}
		if checkLookup && lookup == "" && strings.Contains(stmt, ".get(") {
			if j, saved := nearbyCacheResult(lines, i, stmt); j > 0 {
				lookup = fmt.Sprintf("Check lines %d and %d. Can a cached None be mistaken for a missing entry and trigger repeated work? Verify a repeated infeasible case. ", i+1, j+1)
			} else if saved > 0 && choices == "" {
				choices = cachedChoiceReview(lines, i, saved)
			}
		}
	}
	if complete && checkNested {
		if hint := nestedWriteReview(lines); hint != "" {
			return hint
		}
	}
	if complete && checkUnpack {
		if hint := entryCaseReview(lines); hint != "" {
			return hint
		}
	}
	if checkZero {
		if hint := recursiveZeroReview(lines); hint != "" {
			return hint
		}
	}
	if checkUnpack {
		if hint := recursiveUnpackReview(lines); hint != "" {
			return hint
		}
	}
	if checkInputs && complete {
		if hint := requiredInputReview(lines); hint != "" {
			return hint
		}
	}
	if lookup != "" {
		return lookup
	}
	if checkResult {
		if hint := optionalResultReview(lines); hint != "" {
			return hint
		}
	}
	if complete && strings.Contains(content, "*") && strings.Contains(content, "-") {
		if hint := alternatingFactorReview(lines); hint != "" {
			return hint
		}
	}
	if checkPair {
		if hint := pairOrderReview(lines); hint != "" {
			return hint
		}
	}
	if choices == "" && checkTable {
		if hint := nestedAlternative(lines); hint != "" {
			return hint
		}
	}
	if choices == "" && checkTransitions {
		return pythonTransitionReview(lines)
	}
	return choices
}

var (
	pythonDef   = regexp.MustCompile(`^def[ \t]+([a-zA-Z_]\w*)\(`)
	resultCall  = regexp.MustCompile(`^([a-zA-Z_]\w*)\s*=\s*([a-zA-Z_]\w*)\(([^()#]*)\)$`)
	resultIndex = regexp.MustCompile(`^(?:return\s+|\w+\s*=\s*)\(?\s*([a-zA-Z_]\w*)\s*\[\d+\]`)
)

var (
	noneBinding     = regexp.MustCompile(`^([a-zA-Z_]\w*)\s*=\s*None$`)
	unpackCall      = regexp.MustCompile(`^(?:[a-zA-Z_]\w*\s*,\s*)+[a-zA-Z_]\w*\s*=\s*([a-zA-Z_]\w*)\([^()]*\)$`)
	simpleSignature = regexp.MustCompile(`^def [a-zA-Z_]\w*\(([a-zA-Z]\w*(?:,\s*[a-zA-Z]\w*){1,7})\):$`)
	inputName       = regexp.MustCompile(`\b[a-zA-Z_]\w*\b`)
)

// A loop can run out of legal choices. Only flag direct unpacking inside
// the same function that initializes and returns the nullable accumulator.
func recursiveUnpackReview(lines []string) string {
	var function, name string
	var depth, initLine, callLine int
	for i, line := range lines {
		raw, _, _ := strings.Cut(line, "#")
		stmt := strings.TrimSpace(raw)
		if stmt == "" {
			continue
		}
		if strings.Contains(raw, `"""`) || strings.Contains(raw, "'''") {
			return ""
		}
		if pythonIndent(raw) <= depth || strings.HasPrefix(stmt, "def ") {
			function, name, callLine = "", "", 0
			if m := pythonDef.FindStringSubmatch(stmt); m != nil {
				function, depth = m[1], pythonIndent(raw)
			}
			continue
		}
		if function == "" {
			continue
		}
		if m := noneBinding.FindStringSubmatch(stmt); m != nil {
			name, initLine, callLine = m[1], i+1, 0
		} else if name != "" && callLine == 0 {
			if m := unpackCall.FindStringSubmatch(stmt); m != nil && m[1] == function {
				callLine = i + 1
			}
		} else if callLine != 0 && stmt == "return "+name {
			return fmt.Sprintf("Check lines %d, %d and %d. Can all choices fail, leaving None? Trace that continuation before unpacking each recursive result. Preserve feasible alternatives. ", initLine, callLine, i+1)
		}
	}
	return ""
}

// Only inspect a complete, simple top-level function. Count even ambiguous
// references as uses. Keep identifiers out of the model-facing reminder.
func requiredInputReview(lines []string) string {
	m := simpleSignature.FindStringSubmatch(strings.TrimSpace(lines[0]))
	if m == nil {
		return ""
	}
	args := strings.Split(m[1], ",")
	if args[0] == "self" || args[0] == "cls" {
		return ""
	}
	unused := make(map[string]int, len(args))
	for i, arg := range args {
		unused[strings.TrimSpace(arg)] = i + 1
	}
	for _, line := range lines[1:] {
		raw, _, _ := strings.Cut(line, "#")
		if strings.TrimSpace(raw) == "" {
			continue
		}
		if pythonIndent(line) == 0 || strings.ContainsAny(raw, "'\"") {
			return ""
		}
		for _, word := range inputName.FindAllString(raw, -1) {
			delete(unused, word)
		}
		if len(unused) == 0 {
			return ""
		}
	}
	if len(unused) == 1 {
		for _, position := range unused {
			return fmt.Sprintf("Check argument %d on line 1. It appears unused. Can changing only this input change the required answer? Compare two such cases before editing. ", position)
		}
	}
	return ""
}

// Only question a simple recursive call in the same function as a nullable
// return. An immediate index is stronger evidence than alternative branches.
// Leave intervening guards and reassignments alone.
func optionalResultReview(lines []string) string {
	var function, prior string
	var depth, terminal, alternative int
	for i, line := range lines {
		raw, _, _ := strings.Cut(line, "#")
		stmt := strings.TrimSpace(raw)
		if stmt == "" {
			continue
		}
		if pythonIndent(raw) <= depth || strings.HasPrefix(stmt, "def ") {
			function, prior, terminal = "", "", 0
			if m := pythonDef.FindStringSubmatch(stmt); m != nil {
				function, depth = m[1], pythonIndent(raw)
			}
			continue
		}
		if function == "" {
			continue
		}
		if strings.HasPrefix(stmt, "return ") && strings.HasSuffix(stmt, " else None") {
			terminal = i + 1
			continue
		}
		if terminal == 0 {
			continue
		}
		call := resultCall.FindStringSubmatch(stmt)
		if call == nil || call[2] != function {
			continue
		}
		next := ""
		if i+1 < len(lines) && pythonIndent(lines[i+1]) == pythonIndent(raw) {
			next, _, _ = strings.Cut(lines[i+1], "#")
			next = strings.TrimSpace(next)
		}
		if index := resultIndex.FindStringSubmatch(next); index != nil && index[1] == call[1] && !strings.Contains(next, " if ") {
			return fmt.Sprintf("Check lines %d and %d. Can this call return None before indexing? Trace an infeasible continuation. Keep other valid alternatives available. ", terminal, i+2)
		}
		if comma := strings.LastIndexByte(call[3], ','); comma > 0 {
			args, flag := call[3][:comma], strings.TrimSpace(call[3][comma+1:])
			if flag == "True" || flag == "False" {
				if args == prior {
					alternative = i + 1
				}
			} else if strings.HasPrefix(next, "if "+call[1]+" is not None") {
				prior = args
			}
		}
	}
	if alternative > 0 {
		return fmt.Sprintf("Check alternatives near line %d. Compare acting now with saving the action for a better later opportunity. Does the contract require the first opportunity or only one overall? Test both before narrowing any guard. ", alternative)
	}
	return ""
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

// Prefer evidence of a possible cached miss. A write back to the same
// key in the same block only warrants a question about the computed value.
func nearbyCacheResult(lines []string, i int, stmt string) (none, saved int) {
	m := lookupBinding.FindStringSubmatch(stmt)
	if m == nil || i+1 >= len(lines) || strings.TrimSpace(lines[i+1]) != "if "+m[1]+" is not None:" {
		return 0, 0
	}
	indent := pythonIndent(lines[i])
	target := m[2] + "[" + m[3] + "]"
	for j := i + 2; j < min(i+97, len(lines)); j++ {
		raw, _, _ := strings.Cut(lines[j], "#")
		next := strings.TrimSpace(raw)
		if next == "" {
			continue
		}
		depth := pythonIndent(raw)
		if depth < indent || strings.HasPrefix(next, "def ") {
			break
		}
		if j < i+14 && (next == "return None" || strings.HasSuffix(next, " else None")) {
			return j, 0
		}
		if depth == indent && strings.HasPrefix(next, target) && itemWrite.MatchString(next) {
			saved = j
		}
		if saved != 0 && j >= i+13 {
			break
		}
	}
	return 0, saved
}

// Recognize only a simple final membership guard on the exact value
// appended on the next line. A disjunction can bypass that guard.
func guardedAppend(content string, start int, name string) bool {
	if start == 0 {
		return false
	}
	prev := content[:start-1]
	guard, _, _ := strings.Cut(prev[strings.LastIndexByte(prev, '\n')+1:], "#")
	line, _, _ := strings.Cut(content[start:], "\n")
	call, _, _ := strings.Cut(line, "#")
	args, ok := strings.CutPrefix(strings.TrimSpace(call), name+".append(")
	if !ok || !strings.HasSuffix(args, ")") || pythonIndent(line) <= pythonIndent(guard) {
		return false
	}
	item := strings.TrimSpace(strings.TrimSuffix(args, ")"))
	guard = strings.Join(strings.Fields(guard), " ")
	if !strings.HasPrefix(guard, "if ") || strings.Contains(guard, " or ") {
		return false
	}
	test := item + " not in " + name + ":"
	return guard == "if "+test || strings.HasSuffix(guard, " and "+test)
}

// Match two calls that differ only by a final flag argument. Do not copy
// expressions from the file into a reminder or assume a missing condition.
var stateCall = regexp.MustCompile(`^[\w, \t]+=[ \t]*([a-zA-Z_]\w*\([^()#]+,)[ \t]*(\w+)\)$`)

func cachedChoiceReview(lines []string, start, end int) string {
	var location string
	seen := make(map[string]bool)
	for i := start + 1; i < end; i++ {
		raw, _, _ := strings.Cut(lines[i], "#")
		call := stateCall.FindStringSubmatch(strings.TrimSpace(raw))
		if call == nil {
			continue
		}
		switch call[2] {
		case "1", "True", "0", "False":
			if !seen[call[1]] {
				continue
			}
			if location == "" {
				location = fmt.Sprintf("line %d", i+1)
			} else {
				location = fmt.Sprintf("%s and line %d", location, i+1)
				return flagReview(location)
			}
		default:
			if call[2][0] < '0' || call[2][0] > '9' {
				seen[call[1]] = true
			}
		}
	}
	if location != "" {
		return flagReview(location)
	}
	return fmt.Sprintf("Check the cached result at lines %d and %d. For optional transitions compare eligibility in the search and reconstruction. Try an ineligible move and a tie. Compare complete outcomes in the requested order. ", start+1, end+1)
}

func flagReview(location string) string {
	return "Check the alternative calls at " + location + ". An unused flag alone need not make a move legal. Compare prior and next state, including an unchanged state. Trace one forbidden move through the guard before scoring it. Check reconstruction uses the same rule. "
}

// A second lookup under the first lookup's success guard may skip a valid
// alternative. Only compare simple reads of the same table and row.
var tableRead = regexp.MustCompile(`^(\w+)\s*=\s*(\w+\[\w+\])\[(\w+)\]$`)

func nestedAlternative(lines []string) string {
	for i, line := range lines {
		if i+1 >= len(lines) || !strings.Contains(line, "][") {
			continue
		}
		raw, _, _ := strings.Cut(line, "#")
		first := tableRead.FindStringSubmatch(strings.TrimSpace(raw))
		if first == nil {
			continue
		}
		guard, _, _ := strings.Cut(lines[i+1], "#")
		indent := pythonIndent(guard)
		if indent != pythonIndent(line) || strings.TrimSpace(guard) != "if "+first[1]+" is not None:" {
			continue
		}
		for j := i + 2; j < min(i+14, len(lines)); j++ {
			raw, _, _ := strings.Cut(lines[j], "#")
			stmt := strings.TrimSpace(raw)
			if stmt == "" {
				continue
			}
			if pythonIndent(raw) <= indent || strings.HasPrefix(stmt, "def ") {
				break
			}
			next := tableRead.FindStringSubmatch(stmt)
			if next != nil && next[2] == first[2] && next[3] != first[3] {
				return fmt.Sprintf("Check lines %d and %d. The second state is only tried if the first exists. Trace a terminal row where only the second exists. Should these alternatives be independent? ", i+2, j+1)
			}
		}
	}
	return ""
}

// Point out a possible stale clock only near a guarded queue insertion.
var pairedTimes = regexp.MustCompile(`^\w+\s*=\s*(min|max)\(\s*min\([^()#]+\)\s*,\s*min\(`)

func queueProgress(content string, at int) string {
	lines := strings.Split(content[:at], "\n")
	for i := len(lines) - 2; i >= max(0, len(lines)-9); i-- {
		if m := pairedTimes.FindStringSubmatch(strings.TrimSpace(lines[i])); m != nil {
			if m[1] == "max" {
				return "Check progress. If both prerequisites must hold, the later time is necessary. Verify with either one delayed before changing the clock. "
			}
			return fmt.Sprintf("Check progress at line %d. Trace two iterations with prerequisites ready at 0 and 5, then swap their times. If both must hold, verify that each case advances to 5. If stuck, correct only the time selection. ", i+1)
		}
	}
	return "Trace progress if nothing is ready or all resources are busy. "
}

// Restrict these questions to simple two-dimensional state tables. A
// recurrence reading a predecessor can legitimately start at the next row.
var (
	initialRow    = regexp.MustCompile(`^(\w+)\[0\]\[\w+\]\s*=\s*[^=\s]`)
	nextRowLoop   = regexp.MustCompile(`^for (\w+) in range\(1,\s*\w+\):$`)
	currentRow    = regexp.MustCompile(`^[\w, \t]+\s*=\s*(\w+)\[(\w+)\]\[\w+\]$`)
	initialResult = regexp.MustCompile(`^(\w+)\s*=\s*\w+\[0\]\[\w+\]$`)
	returnPrefix  = regexp.MustCompile(`^return \[0\]\s*\+\s*(\w+)\[\w+\]`)
)

func pythonTransitionReview(lines []string) string {
	for i, line := range lines {
		raw, _, _ := strings.Cut(line, "#")
		stmt := strings.TrimSpace(raw)
		if strings.HasPrefix(stmt, "while ") && i+1 < len(lines) {
			if hint := reconstructionReview(lines, i); hint != "" {
				return hint
			}
		}
		if !strings.Contains(stmt, "[0][") {
			continue
		}
		if m := initialRow.FindStringSubmatch(stmt); m != nil && i+1 < len(lines) && pythonIndent(line) == pythonIndent(lines[i+1]) {
			loop := nextRowLoop.FindStringSubmatch(strings.TrimSpace(lines[i+1]))
			if loop == nil {
				continue
			}
			for j := i + 2; j < min(i+5, len(lines)); j++ {
				if pythonIndent(lines[j]) <= pythonIndent(line) {
					break
				}
				next := strings.TrimSpace(lines[j])
				if strings.HasPrefix(next, "for ") && strings.HasSuffix(next, ":") {
					continue
				}
				if read := currentRow.FindStringSubmatch(next); read != nil && read[1] == m[1] && read[2] == loop[1] {
					return fmt.Sprintf("Check lines %d and %d. Row zero is initialized but iteration starts at one and reads the current row. Trace the first reachable transition. Can the seed propagate? ", i+1, i+2)
				}
				break
			}
		}
		if m := initialResult.FindStringSubmatch(stmt); m != nil {
			for j := i + 1; j < min(i+6, len(lines)); j++ {
				if pythonIndent(lines[j]) < pythonIndent(line) {
					break
				}
				if pythonIndent(lines[j]) != pythonIndent(line) {
					continue
				}
				next := strings.TrimSpace(lines[j])
				if strings.HasPrefix(next, "if ") || next == "" {
					continue
				}
				if p := returnPrefix.FindStringSubmatch(next); p != nil && p[1] == m[1] {
					return fmt.Sprintf("Check the prefix at line %d. Derive the first output item for one legal move. Is the starting point an output item under this contract? ", j+1)
				}
				break
			}
		}
	}
	return ""
}

// Two branches may match the same optimum. Continuing immediately can
// discard a better suffix even if both branches append the same next item.
var branchAppend = regexp.MustCompile(`^(\w+)\.append\([^#]+\)$`)

func reconstructionReview(lines []string, start int) string {
	m := tableRead.FindStringSubmatch(strings.TrimSpace(lines[start+1]))
	if m == nil {
		return flaggedScoreReview(lines, start)
	}
	if pythonIndent(lines[start+1]) <= pythonIndent(lines[start]) {
		return ""
	}
	first := 0
	var sequence string
	end := min(len(lines), start+33)
	for i := start + 2; i+1 < end; i++ {
		s := strings.TrimSpace(lines[i])
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		indent := pythonIndent(lines[i])
		if indent <= pythonIndent(lines[start]) {
			break
		}
		if !strings.HasPrefix(s, "if ") || !strings.HasSuffix(s, " == "+m[1]+":") {
			continue
		}
		app := branchAppend.FindStringSubmatch(strings.TrimSpace(lines[i+1]))
		if app == nil || pythonIndent(lines[i+1]) <= indent {
			continue
		}
		for j := i + 2; j < min(i+7, end) && pythonIndent(lines[j]) > indent; j++ {
			if strings.TrimSpace(lines[j]) != "continue" || pythonIndent(lines[j]) != pythonIndent(lines[i+1]) {
				continue
			}
			if first == 0 {
				first, sequence = i+1, app[1]
			} else if sequence == app[1] {
				return scoreTieHint(first, i+1)
			}
			break
		}
	}
	return ""
}

func scoreTieHint(first, second int) string {
	return fmt.Sprintf("Check lines %d and %d. For a tie at the same next item, try opposite states with different tails. Compare complete sequences. For identical sequences check the remaining criteria in order. Reuse computed states. ", first, second)
}

var (
	scoreGuard     = regexp.MustCompile(`^if [^#]+ == ([a-zA-Z_]\w*):$`)
	flagAssignment = regexp.MustCompile(`^(\w+)\s*=\s*(True|False)$`)
)

// A reconstruction loop can commit by setting a flag and breaking out of
// the candidate scan. Only consider opposite assignments to the same flag
// under matching score guards within one nearby loop.
func flaggedScoreReview(lines []string, start int) string {
	var goal, flag, value string
	first, second, depth := 0, 0, 0
	for i := start + 1; i < min(start+33, len(lines)); i++ {
		raw, _, _ := strings.Cut(lines[i], "#")
		stmt := strings.TrimSpace(raw)
		if stmt == "" {
			continue
		}
		indent := pythonIndent(raw)
		if indent <= pythonIndent(lines[start]) || strings.HasPrefix(stmt, "def ") || strings.HasPrefix(stmt, "while ") {
			break
		}
		if depth == 0 {
			if strings.HasPrefix(stmt, "for ") && strings.HasSuffix(stmt, ":") {
				depth = indent
			}
			continue
		}
		if indent <= depth || strings.HasPrefix(stmt, "for ") {
			break
		}
		if stmt == "break" && first != 0 {
			if second != 0 && i-second <= 8 {
				return scoreTieHint(first, second)
			}
			break
		}
		if second != 0 || i+1 >= len(lines) || pythonIndent(lines[i+1]) <= indent {
			continue
		}
		guard := scoreGuard.FindStringSubmatch(stmt)
		if guard == nil {
			continue
		}
		assign := flagAssignment.FindStringSubmatch(strings.TrimSpace(lines[i+1]))
		if assign == nil {
			continue
		}
		if first == 0 {
			first, goal, flag, value = i+1, guard[1], assign[1], assign[2]
		} else if guard[1] == goal && assign[1] == flag && assign[2] != value {
			second = i + 1
		}
	}
	return ""
}

// A name that occurs only in a nonlocal declaration cannot have a
// corresponding outer binding. This is a conservative rename diagnostic,
// not a scope parser. Never echo identifiers in the reminder.
var nonlocalNames = regexp.MustCompile(`^nonlocal\s+([a-zA-Z_]\w*(?:\s*,\s*[a-zA-Z_]\w*)*)$`)

func nonlocalReview(content string) string {
	if strings.Contains(content, `"""`) || strings.Contains(content, "'''") {
		return ""
	}
	lines := strings.Split(content, "\n")
	counts := make(map[string]int)
	for i, line := range lines {
		raw, _, _ := strings.Cut(line, "#")
		lines[i] = strings.TrimSpace(raw)
		for _, word := range inputName.FindAllString(raw, -1) {
			counts[word]++
		}
	}
	for i, line := range lines {
		if m := nonlocalNames.FindStringSubmatch(line); m != nil {
			for j, name := range strings.Split(m[1], ",") {
				if counts[strings.TrimSpace(name)] == 1 {
					return fmt.Sprintf("\nCheck line %d, nonlocal name %d. No other occurrence found. If an inner assignment must update an outer result, use its current name in nonlocal. Deleting the stale name alone makes the assignment local. Trace what the outer function returns.", i+1, j+1)
				}
			}
		}
	}
	return ""
}

// Ask about order only when the comparison uses a pair constructed on
// the preceding line. The task determines which direction each field takes.
var (
	pairAssignment = regexp.MustCompile(`^([a-zA-Z_]\w*)\s*=\s*\([^,#]+,[^,#]+\)$`)
	pairSelection  = regexp.MustCompile(`^if\s+(\w+)\s+is\s+None\s+or\s+(\w+)(\[0\])?\s*[<>]\s*(\w+)(\[0\])?\s*(:| or\b)`)
)

func pairOrderReview(lines []string) string {
	if line, _ := pairOrderLine(lines, ""); line != 0 {
		return fmt.Sprintf("Check line %d with equal scores and different second fields. Does each field follow its requested direction? A whole tuple uses one direction for both. ", line)
	}
	return ""
}

// Return the one-based comparison line and whether it compares both fields at once.
func pairOrderLine(lines []string, incumbent string) (int, bool) {
	for i, line := range lines {
		if i == 0 || !strings.Contains(line, " is None or ") {
			continue
		}
		m := pairSelection.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil || (incumbent != "" && m[1] != incumbent) || m[1] != m[4] || m[3] != m[5] || pythonIndent(line) != pythonIndent(lines[i-1]) {
			continue
		}
		before, _, _ := strings.Cut(lines[i-1], "#")
		if a := pairAssignment.FindStringSubmatch(strings.TrimSpace(before)); a != nil && a[1] == m[2] {
			return i + 1, m[3] == ""
		}
	}
	return 0, false
}

var simpleWrite = regexp.MustCompile(`^([A-Za-z_]\w*)\s*=\s*[^=\s]`)

const scopeReviewPrefix = "Trace scope first. "

// Look for one outer initializer, a write in a nested function and a
// reference in the outer return. Any extra mention (parameter, nonlocal,
// local read, later overwrite) makes the evidence too weak.
func nestedWriteReview(lines []string) string {
	type binding struct{ init, write, count int }
	names := make(map[string]binding)
	outer, inner := 0, false
	for i, line := range lines {
		raw, _, _ := strings.Cut(line, "#")
		stmt := strings.TrimSpace(raw)
		if stmt == "" {
			continue
		}
		if strings.ContainsAny(raw, "'\";") {
			return ""
		}
		depth := pythonIndent(raw)
		if i == 0 {
			if depth != 0 || !pythonDef.MatchString(stmt) {
				return ""
			}
			continue
		}
		if outer == 0 {
			outer = depth
		}
		if depth < outer || depth == 0 {
			return ""
		}
		if depth == outer {
			inner = pythonDef.MatchString(stmt)
		}
		if m := simpleWrite.FindStringSubmatch(stmt); m != nil {
			b := names[m[1]]
			if depth == outer && b.init == 0 {
				b.init = i + 1
			} else if inner && b.init > 0 {
				b.write = i + 1
			}
			names[m[1]] = b
		}
		for _, word := range inputName.FindAllString(stmt, -1) {
			b, ok := names[word]
			if !ok {
				continue
			}
			b.count++
			names[word] = b
			if b.write != 0 && b.count == 3 && depth == outer && strings.HasPrefix(stmt, "return ") {
				return scopeReviewPrefix + fmt.Sprintf("Check lines %d, %d and %d. The inner assignment is local. If the returned value must change, include the assignment target of line %d in nonlocal. Removing a stale name alone leaves the initial value unchanged. ", b.init, b.write, i+1, b.write)
			}
		}
	}
	return ""
}

var (
	zeroGuard = regexp.MustCompile(`^if (\w+)\s*==\s*0:$`)
	emptyPair = regexp.MustCompile(`^return\s*\(\s*0\s*,\s*(?:\[\]|\(\))\s*\)$`)
)

// A zero budget can mean success or failure depending on what remains.
// Leave conditional returns and nonrecursive helpers alone.
func recursiveZeroReview(lines []string) string {
	for i, line := range lines {
		if i+3 >= len(lines) || !strings.HasPrefix(strings.TrimSpace(line), "def ") {
			continue
		}
		sig := strings.TrimSpace(line)
		fn := simpleSignature.FindStringSubmatch(sig)
		if fn == nil {
			continue
		}
		name, _, _ := strings.Cut(strings.TrimPrefix(sig, "def "), "(")
		first := i + 1
		for first < len(lines) && first < i+8 && (strings.TrimSpace(lines[first]) == "" || strings.HasPrefix(strings.TrimSpace(lines[first]), "#")) {
			first++
		}
		if first+2 >= len(lines) {
			continue
		}
		guard := zeroGuard.FindStringSubmatch(strings.TrimSpace(lines[first]))
		if guard == nil || guard[1] != strings.TrimSpace(strings.Split(fn[1], ",")[1]) || !emptyPair.MatchString(strings.TrimSpace(lines[first+1])) ||
			pythonIndent(lines[first]) <= pythonIndent(line) || pythonIndent(lines[first+1]) <= pythonIndent(lines[first]) {
			continue
		}
		// A branch that spends no budget may intentionally skip items.
		// Mention ties only when that branch supplies the competing result.
		end := min(i+64, len(lines))
		var incumbent string
		var start int
		recursive := false
		for j := first + 2; j < end; j++ {
			raw, _, _ := strings.Cut(lines[j], "#")
			stmt := strings.TrimSpace(raw)
			if stmt == "" {
				continue
			}
			if pythonIndent(raw) <= pythonIndent(line) || pythonDef.MatchString(stmt) {
				end = j
				break
			}
			if !strings.Contains(raw, " "+name+"(") {
				continue
			}
			recursive = true
			if call := resultCall.FindStringSubmatch(stmt); call != nil && call[2] == name {
				args := strings.Split(call[3], ",")
				if len(args) >= 2 && strings.TrimSpace(args[1]) == guard[1] {
					incumbent, start = call[1], j+1
				}
			}
		}
		if !recursive {
			continue
		}
		if incumbent != "" {
			if order, whole := pairOrderLine(lines[start:end], incumbent); order > 0 {
				if whole {
					return fmt.Sprintf("Check lines %d and %d. May input remain unprocessed at zero? Check line %d, which compares the whole tuple. Reversing it also reverses the score. Check the primary direction first, then compare second fields on equal scores. ", first+1, first+2, start+order)
				}
				return fmt.Sprintf("Check lines %d and %d. May input remain unprocessed at zero? If skipping is allowed, compare two sequences with equal scores at line %d. Does the smaller or larger one win, and which does the request require? ", first+1, first+2, start+order)
			}
		}
		return fmt.Sprintf("Check lines %d and %d. When the second argument reaches zero, can input remain unprocessed? Trace whether a partial solution is allowed before accepting it. ", first+1, first+2)
	}
	return ""
}

const entryReviewPrefix = "Trace the entry case first. "

// A positional argument may be a simple name, number, singleton list or
// subscript. A comma inside a collection would shift the argument index.
var (
	directEntry = regexp.MustCompile(`^([A-Za-z_]\w*)\(([^()#]*)\)$`)
	entryArg    = regexp.MustCompile(`^(?:-?\w+|\w*\[\w*\])$`)
	numericUse  = regexp.MustCompile(`\b([A-Za-z_]\w*)\s*[-+*/%]\s*\d+\b`)
)

// Follow a plain positional call immediately after a local definition. The
// use may be guarded or unreachable. Do not select a branch for the worker.
func missingArgumentReview(body []string, name string, params []string, stmt string, line int) string {
	call := directEntry.FindStringSubmatch(stmt)
	if call == nil || call[1] != name {
		return ""
	}
	args := strings.Split(call[2], ",")
	if len(args) != len(params) {
		return ""
	}
	for _, arg := range args {
		if !entryArg.MatchString(strings.TrimSpace(arg)) {
			return ""
		}
	}
	for k, arg := range args {
		if strings.TrimSpace(arg) != "None" {
			continue
		}
		param := strings.TrimSpace(params[k])
		for _, raw := range body {
			text, _, _ := strings.Cut(raw, "#")
			if use := numericUse.FindStringSubmatch(text); use != nil && use[1] == param {
				return entryReviewPrefix + fmt.Sprintf("Line %d passes None as argument %d. Follow the initial flags into the branch actually taken. Can arithmetic use None before the next call? Check every occurrence, including alternate branches. Preserve guarded paths. ", line, k+1)
			}
		}
	}
	return ""
}

// Prefer checking an unconditional score at zero or a missing initial
// argument over tie ordering. Only emit line and argument numbers.
func entryCaseReview(lines []string) string {
	for i, line := range lines {
		raw, _, _ := strings.Cut(line, "#")
		sig := simpleSignature.FindStringSubmatch(strings.TrimSpace(raw))
		if sig == nil {
			continue
		}
		name, _, _ := strings.Cut(strings.TrimPrefix(sig[0], "def "), "(")
		params := strings.Split(sig[1], ",")
		depth := pythonIndent(raw)
		for j := i + 1; j < min(i+65, len(lines)); j++ {
			body, _, _ := strings.Cut(lines[j], "#")
			stmt := strings.TrimSpace(body)
			if stmt == "" {
				continue
			}
			if strings.ContainsAny(body, "'\";") || strings.HasPrefix(stmt, "def ") || pythonIndent(body) < depth {
				break
			}
			if pythonIndent(body) == depth {
				if hint := missingArgumentReview(lines[i+1:j], name, params, stmt, j+1); hint != "" {
					return hint
				}
				break
			}
			if depth != 0 || j > i+8 || j+1 >= len(lines) || strings.TrimSpace(lines[j+1]) != "return [0]" || pythonIndent(lines[j+1]) <= pythonIndent(body) {
				continue
			}
			if z := zeroGuard.FindStringSubmatch(stmt); z != nil {
				for _, p := range params {
					if strings.TrimSpace(p) == z[1] {
						return entryReviewPrefix + fmt.Sprintf("At lines %d–%d, does zero satisfy every required condition, or is a score returned for an impossible result? Check against the request. ", j+1, j+2)
					}
				}
			}
		}
	}
	return ""
}

// Trace a sign factor used to accumulate a value and negated for the next
// iteration. Either sign can be correct, depending on the initial state.
var toggledFactor = regexp.MustCompile(`[+-]\s*([a-zA-Z_]\w*)\s*\*\s*\w+\[\w+\]\s*,\s*-([a-zA-Z_]\w*)\s*[,\])]`)

func alternatingFactorReview(lines []string) string {
	for i, line := range lines {
		stmt, _, _ := strings.Cut(line, "#")
		if strings.ContainsAny(stmt, "'\";") {
			continue
		}
		m := toggledFactor.FindStringSubmatch(stmt)
		if m != nil && m[1] == m[2] {
			return entryReviewPrefix + fmt.Sprintf("At line %d a multiplier is used and then negated. Substitute the actual initial values. If the total already includes a term, what sign does the next term get? Compare the first three contributions with the task. Recheck all three after any fix. ", i+1)
		}
	}
	return ""
}
