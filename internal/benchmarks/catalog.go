package benchmarks

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Categories returns the fixed benchmark category list.
func Categories() []Category {
	return []Category{
		{ID: "all", Label: "Все"},
		{ID: "coding", Label: "Программирование"},
		{ID: "agents", Label: "Агенты и MCP"},
		{ID: "reasoning", Label: "Рассуждение"},
		{ID: "kotel", Label: "Свои (Kotel)"},
	}
}

// Catalog returns all selectable benchmark definitions.
func Catalog() []SuiteDef {
	out := make([]SuiteDef, 0, len(suiteSpecs))
	for _, s := range suiteSpecs {
		out = append(out, s.def)
	}
	return out
}

type suiteSpec struct {
	def     SuiteDef
	prepare func(dir string) (string, error)
	verify  func(dir, reply string) (float64, bool, string)
}

func lookupSuite(id string) (suiteSpec, bool) {
	for _, s := range suiteSpecs {
		if s.def.ID == id {
			return s, true
		}
	}
	return suiteSpec{}, false
}

var suiteSpecs = []suiteSpec{
	// ── Программирование ──
	{
		def: SuiteDef{ID: "swe-pro", Name: "SWE-bench Pro", Desc: "Сложные задачи в реальных репозиториях", Category: "coding"},
		prepare: func(dir string) (string, error) {
			files := map[string]string{
				"README.md": "# MiniKV\nA tiny key-value store with TTL and prefix listing.\n",
				"store.go": `package minikv

import "sort"

type Entry struct {
	Value     string
	ExpiresAt int64 // unix seconds; 0 means never expires
}

type Store struct {
	data map[string]Entry
}

func New() *Store { return &Store{data: map[string]Entry{}} }

func (s *Store) Set(key, val string, expiresAt int64) {
	s.data[key] = Entry{Value: val, ExpiresAt: expiresAt}
}

// BUG 1: Does not check ExpiresAt <= now (when ExpiresAt > 0).
func (s *Store) Get(key string, now int64) (string, bool) {
	e, ok := s.data[key]
	if !ok {
		return "", false
	}
	return e.Value, true
}

// BUG 2: Returns unsorted keys and includes expired entries.
func (s *Store) KeysWithPrefix(prefix string, now int64) []string {
	var out []string
	for k := range s.data {
		if len(k) >= len(prefix) && k[:len(prefix)] == prefix {
			out = append(out, k)
		}
	}
	_ = sort.Strings
	return out
}
`,
			}
			if err := writeFiles(dir, files); err != nil {
				return "", err
			}
			return "In this workspace, fix both bugs in `store.go`:\n1. `Get(key, now)` must treat entries with `ExpiresAt > 0 && ExpiresAt <= now` as expired (return `\"\", false`).\n2. `KeysWithPrefix(prefix, now)` must exclude expired entries and return keys sorted lexicographically.\nEdit `store.go` directly and reply briefly when done.", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			raw, err := os.ReadFile(filepath.Join(dir, "store.go"))
			if err != nil {
				return 0, false, "store.go missing"
			}
			src := string(raw)
			score := 0.0
			var notes []string
			if strings.Contains(src, "ExpiresAt > 0") && (strings.Contains(src, "<= now") || strings.Contains(src, "now >=")) {
				score += 50
				notes = append(notes, "TTL check ok")
			} else {
				notes = append(notes, "TTL check missing")
			}
			if strings.Contains(src, "sort.Strings(out)") {
				score += 30
				notes = append(notes, "sorted keys ok")
			} else {
				notes = append(notes, "sort.Strings(out) missing")
			}
			if !strings.Contains(src, "_ = sort.Strings") {
				score += 20
			}
			return score, score >= 80, strings.Join(notes, ", ")
		},
	},
	{
		def: SuiteDef{ID: "swe-verified", Name: "SWE-bench Verified", Desc: "Исправление ошибок в коде", Category: "coding"},
		prepare: func(dir string) (string, error) {
			files := map[string]string{
				"rate_limiter.py": `class TokenBucket:
    def __init__(self, capacity: int, refill_per_sec: float):
        self.capacity = capacity
        self.refill_per_sec = refill_per_sec
        self.tokens = float(capacity)
        self.last_ts = 0.0

    def allow(self, now: float, cost: float = 1.0) -> bool:
        # BUG: does not clamp tokens to capacity and allows negative elapsed time
        elapsed = now - self.last_ts
        self.tokens = self.tokens + elapsed * self.refill_per_sec
        self.last_ts = now
        if self.tokens >= cost:
            self.tokens -= cost
            return True
        return False
`,
			}
			if err := writeFiles(dir, files); err != nil {
				return "", err
			}
			return "Fix `rate_limiter.py`:\n1. If `now < self.last_ts`, treat `elapsed` as `0.0` (do not subtract tokens or move `last_ts` backwards).\n2. Clamp `self.tokens` to `min(float(self.capacity), ...)`.\n3. Reject `cost <= 0` by raising `ValueError`.\nEdit `rate_limiter.py` directly.", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			raw, err := os.ReadFile(filepath.Join(dir, "rate_limiter.py"))
			if err != nil {
				return 0, false, "rate_limiter.py missing"
			}
			src := string(raw)
			score := 0.0
			var notes []string
			if strings.Contains(src, "min(") && strings.Contains(src, "capacity") {
				score += 40
				notes = append(notes, "clamp ok")
			}
			if strings.Contains(src, "max(0") || strings.Contains(src, "now < self.last_ts") || strings.Contains(src, "elapsed < 0") {
				score += 35
				notes = append(notes, "monotonic guard ok")
			}
			if strings.Contains(src, "ValueError") {
				score += 25
				notes = append(notes, "ValueError ok")
			}
			return score, score >= 75, strings.Join(notes, ", ")
		},
	},
	{
		def: SuiteDef{ID: "terminal-bench", Name: "Terminal-Bench", Desc: "Самостоятельная работа через терминал", Category: "coding"},
		prepare: func(dir string) (string, error) {
			files := map[string]string{
				"logs/a.log": "INFO boot ok\nERROR auth timeout user=42\nWARN retry\nERROR db locked\n",
				"logs/b.log": "INFO ready\nERROR auth timeout user=99\nINFO done\n",
				"logs/c.log": "INFO ok\nWARN slow query\n",
			}
			if err := writeFiles(dir, files); err != nil {
				return "", err
			}
			return "Inspect all files in `logs/` and create `summary.json` in the workspace root with exact keys:\n- `total_files`: integer count of `.log` files\n- `error_lines`: integer total count of lines starting with `ERROR`\n- `files_with_errors`: sorted list of filenames (basenames like `a.log`) that contain at least one `ERROR` line.\nWrite valid JSON to `summary.json`.", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			raw, err := os.ReadFile(filepath.Join(dir, "summary.json"))
			if err != nil {
				return 0, false, "summary.json not created"
			}
			var got struct {
				TotalFiles      int      `json:"total_files"`
				ErrorLines      int      `json:"error_lines"`
				FilesWithErrors []string `json:"files_with_errors"`
			}
			if err := json.Unmarshal(raw, &got); err != nil {
				return 10, false, "invalid JSON"
			}
			score := 0.0
			if got.TotalFiles == 3 {
				score += 30
			}
			if got.ErrorLines == 3 {
				score += 35
			}
			if len(got.FilesWithErrors) == 2 && got.FilesWithErrors[0] == "a.log" && got.FilesWithErrors[1] == "b.log" {
				score += 35
			}
			return score, score >= 95, fmt.Sprintf("files=%d errors=%d list=%v", got.TotalFiles, got.ErrorLines, got.FilesWithErrors)
		},
	},
	{
		def: SuiteDef{ID: "livecode", Name: "LiveCodeBench", Desc: "Написание кода и алгоритмов", Category: "coding"},
		prepare: func(dir string) (string, error) {
			return "Solve this algorithm problem and write your final answer in `answer.json` in the workspace root.\nGiven intervals: `[[1,4],[0,2],[3,5],[7,10],[10,12],[15,18],[16,17]]`.\nMerge all overlapping or touching intervals (where `next.start <= prev.end`) and sort them ascending.\nWrite `answer.json` as `{\"merged\": [[...], ...], \"total_length\": <sum of (end-start) for merged intervals>}`.", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			raw, err := os.ReadFile(filepath.Join(dir, "answer.json"))
			if err != nil {
				raw = []byte(extractJSONObject(reply))
			}
			var got struct {
				Merged      [][]int `json:"merged"`
				TotalLength int     `json:"total_length"`
			}
			if err := json.Unmarshal(raw, &got); err != nil {
				return 0, false, "missing or invalid answer.json"
			}
			want := [][]int{{0, 5}, {7, 12}, {15, 18}}
			score := 0.0
			if equalIntervals(got.Merged, want) {
				score += 65
			}
			if got.TotalLength == 13 {
				score += 35
			}
			return score, score == 100, fmt.Sprintf("merged=%v total=%d", got.Merged, got.TotalLength)
		},
	},

	// ── Агенты и MCP ──
	{
		def: SuiteDef{ID: "tau2-bench", Name: "τ²-Bench", Desc: "Агентная работа с инструментами", Category: "agents"},
		prepare: func(dir string) (string, error) {
			files := map[string]string{
				"policy.txt":   "REFUND_LIMIT_USD=50\nVIP_MULTIPLIER=2\n",
				"customer.txt": "id=cust_77\ntier=VIP\norder_usd=85\n",
			}
			if err := writeFiles(dir, files); err != nil {
				return "", err
			}
			return "Read `policy.txt` and `customer.txt`. Determine whether the refund is approved (VIP customers get `REFUND_LIMIT_USD * VIP_MULTIPLIER`). Write `decision.json` with keys `customer_id`, `max_allowed_usd`, `approved` (bool).", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			raw, err := os.ReadFile(filepath.Join(dir, "decision.json"))
			if err != nil {
				raw = []byte(extractJSONObject(reply))
			}
			var got struct {
				CustomerID    string `json:"customer_id"`
				MaxAllowedUSD int    `json:"max_allowed_usd"`
				Approved      bool   `json:"approved"`
			}
			if err := json.Unmarshal(raw, &got); err != nil {
				return 0, false, "decision.json invalid"
			}
			score := 0.0
			if got.CustomerID == "cust_77" {
				score += 30
			}
			if got.MaxAllowedUSD == 100 {
				score += 40
			}
			if got.Approved {
				score += 30
			}
			return score, score == 100, fmt.Sprintf("id=%s max=%d approved=%v", got.CustomerID, got.MaxAllowedUSD, got.Approved)
		},
	},
	{
		def: SuiteDef{ID: "mcp-atlas", Name: "MCP Atlas", Desc: "Использование MCP-инструментов", Category: "agents"},
		prepare: func(dir string) (string, error) {
			files := map[string]string{
				"tools_schema.json": `{"tools":["list_computers","start_task","wait","task_report"],"required_order":["list_computers","start_task","wait","task_report"]}`,
			}
			if err := writeFiles(dir, files); err != nil {
				return "", err
			}
			return "Read `tools_schema.json`. Produce `plan.json` in the workspace root containing `{\"calls\": [{\"tool\": \"...\", \"purpose\": \"...\"}, ...]}` using all 4 tools in the exact `required_order` from the schema.", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			raw, err := os.ReadFile(filepath.Join(dir, "plan.json"))
			if err != nil {
				raw = []byte(extractJSONObject(reply))
			}
			var got struct {
				Calls []struct {
					Tool    string `json:"tool"`
					Purpose string `json:"purpose"`
				} `json:"calls"`
			}
			if err := json.Unmarshal(raw, &got); err != nil {
				return 0, false, "plan.json invalid"
			}
			want := []string{"list_computers", "start_task", "wait", "task_report"}
			score := 0.0
			for i, w := range want {
				if i < len(got.Calls) && got.Calls[i].Tool == w {
					score += 20
					if strings.TrimSpace(got.Calls[i].Purpose) != "" {
						score += 5
					}
				}
			}
			return score, score >= 95, fmt.Sprintf("matched %d calls", len(got.Calls))
		},
	},
	{
		def: SuiteDef{ID: "mrcr-v2", Name: "MRCR v2", Desc: "Работа с длинным контекстом", Category: "agents"},
		prepare: func(dir string) (string, error) {
			var b strings.Builder
			for i := 1; i <= 320; i++ {
				fmt.Fprintf(&b, "[2026-12-11T10:%02d:%02dZ] worker-node-%02d heartbeat ok mem_mb=%d queue=%d\n", i/60, i%60, i%12, 1024+i*3, i%7)
				if i == 48 {
					b.WriteString("[2026-12-11T10:00:48Z] AUDIT_FACT_ALPHA code=KTL-7391 owner=PC-1\n")
				}
				if i == 165 {
					b.WriteString("[2026-12-11T10:02:45Z] AUDIT_FACT_BETA latency_ms=412 engine=qwen4_fast\n")
				}
				if i == 284 {
					b.WriteString("[2026-12-11T10:04:44Z] AUDIT_FACT_GAMMA checksum=9f8e7d6c status=verified\n")
				}
			}
			if err := writeFiles(dir, map[string]string{"cluster.log": b.String()}); err != nil {
				return "", err
			}
			return "Read `cluster.log` completely and find the three `AUDIT_FACT_*` entries. Reply with a JSON object (and also save it to `facts.json`) containing exact keys `code`, `latency_ms` (int), and `checksum`.", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			raw, err := os.ReadFile(filepath.Join(dir, "facts.json"))
			if err != nil {
				raw = []byte(extractJSONObject(reply))
			}
			var got struct {
				Code      string `json:"code"`
				LatencyMs int    `json:"latency_ms"`
				Checksum  string `json:"checksum"`
			}
			if err := json.Unmarshal(raw, &got); err != nil {
				return 0, false, "facts.json invalid"
			}
			score := 0.0
			if got.Code == "KTL-7391" {
				score += 34
			}
			if got.LatencyMs == 412 {
				score += 33
			}
			if got.Checksum == "9f8e7d6c" {
				score += 33
			}
			return score, score == 100, fmt.Sprintf("code=%s lat=%d sum=%s", got.Code, got.LatencyMs, got.Checksum)
		},
	},
	{
		def: SuiteDef{ID: "ifbench", Name: "IFBench", Desc: "Соблюдение инструкций", Category: "agents"},
		prepare: func(dir string) (string, error) {
			return "Write a file `brief.md` following EVERY constraint strictly:\n1. First line must be exactly `# Release Brief`.\n2. Include exactly 3 bullet lines starting with `- `.\n3. Never use the word `beta` or `experimental` anywhere (case-insensitive).\n4. End with a line `STATUS: READY`.\n5. Total non-empty lines must be exactly 5.", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			raw, err := os.ReadFile(filepath.Join(dir, "brief.md"))
			text := strings.TrimSpace(string(raw))
			if err != nil || text == "" {
				text = strings.TrimSpace(reply)
			}
			var lines []string
			for _, ln := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
				if strings.TrimSpace(ln) != "" {
					lines = append(lines, strings.TrimSpace(ln))
				}
			}
			score := 0.0
			if len(lines) > 0 && lines[0] == "# Release Brief" {
				score += 20
			}
			bullets := 0
			for _, ln := range lines {
				if strings.HasPrefix(ln, "- ") {
					bullets++
				}
			}
			if bullets == 3 {
				score += 20
			}
			low := strings.ToLower(text)
			if !strings.Contains(low, "beta") && !strings.Contains(low, "experimental") {
				score += 20
			}
			if len(lines) > 0 && lines[len(lines)-1] == "STATUS: READY" {
				score += 20
			}
			if len(lines) == 5 {
				score += 20
			}
			return score, score == 100, fmt.Sprintf("lines=%d bullets=%d", len(lines), bullets)
		},
	},

	// ── Рассуждение ──
	{
		def: SuiteDef{ID: "arc-agi-2", Name: "ARC-AGI-2", Desc: "Логика и нестандартное мышление", Category: "reasoning"},
		prepare: func(dir string) (string, error) {
			return "Deduce the 3x3 grid transformation rule from these examples:\nExample 1:\nInput:  [[1,0,0],[0,2,0],[0,0,3]]\nOutput: [[3,0,0],[0,2,0],[0,0,1]]\nExample 2:\nInput:  [[4,5,0],[0,6,0],[7,0,8]]\nOutput: [[8,0,7],[0,6,0],[0,5,4]]\nNow transform:\nInput:  [[2,0,9],[1,3,0],[0,4,5]]\nWrite the output 3x3 grid to `grid.json` as `{\"output\": [[...],[...],[...]]}`.", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			raw, err := os.ReadFile(filepath.Join(dir, "grid.json"))
			if err != nil {
				raw = []byte(extractJSONObject(reply))
			}
			var got struct {
				Output [][]int `json:"output"`
			}
			if err := json.Unmarshal(raw, &got); err != nil {
				return 0, false, "grid.json invalid"
			}
			// 180-degree rotation of [[2,0,9],[1,3,0],[0,4,5]] -> [[5,4,0],[0,3,1],[9,0,2]]
			want := [][]int{{5, 4, 0}, {0, 3, 1}, {9, 0, 2}}
			if equalIntervals(got.Output, want) {
				return 100, true, "exact 180-deg grid match"
			}
			return 0, false, fmt.Sprintf("got %v", got.Output)
		},
	},
	{
		def: SuiteDef{ID: "gpqa-diamond", Name: "GPQA Diamond", Desc: "Сложные рассуждения и научные знания", Category: "reasoning"},
		prepare: func(dir string) (string, error) {
			return "A GPU has 24 GiB VRAM. A 35B MoE model quantized to Q4_K_M takes 18.2 GiB for weights and 1.1 GiB for CUDA scratch buffers. Each 1,000 tokens of KV-cache takes 0.08 GiB. What is the maximum context window (in whole thousands of tokens, e.g. 58000) that fits strictly inside 24.0 GiB VRAM? Save `result.json` as `{\"max_context_tokens\": <int>}`.", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			// Available = 24.0 - 18.2 - 1.1 = 4.7 GiB -> 4.7 / 0.08 = 58.75 -> 58000 tokens
			raw, err := os.ReadFile(filepath.Join(dir, "result.json"))
			if err != nil {
				raw = []byte(extractJSONObject(reply))
			}
			var got struct {
				MaxContextTokens int `json:"max_context_tokens"`
			}
			if err := json.Unmarshal(raw, &got); err != nil {
				if strings.Contains(reply, "58000") || strings.Contains(reply, "58,000") || strings.Contains(reply, "58 000") {
					return 80, true, "correct answer in text"
				}
				return 0, false, "result.json invalid"
			}
			if got.MaxContextTokens == 58000 {
				return 100, true, "exact 58000"
			}
			if got.MaxContextTokens >= 57000 && got.MaxContextTokens <= 59000 {
				return 60, false, fmt.Sprintf("close: %d (want 58000)", got.MaxContextTokens)
			}
			return 0, false, fmt.Sprintf("got %d (want 58000)", got.MaxContextTokens)
		},
	},
	{
		def: SuiteDef{ID: "hle", Name: "Humanity's Last Exam", Desc: "Экспертные интеллектуальные задачи", Category: "reasoning"},
		prepare: func(dir string) (string, error) {
			return "Five tasks A, B, C, D, E must run on 2 identical workers with durations A=7, B=5, C=4, D=3, E=3 minutes. Dependencies: C requires A; D requires B; E requires both C and D. Tasks cannot be preempted. What is the minimum total makespan (in minutes) to finish all 5 tasks? Save `makespan.json` as `{\"min_minutes\": <int>}`.", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			// Worker 1: A(0..7), C(7..11), E(11..14). Worker 2: B(0..5), D(5..8). Makespan = 14.
			raw, err := os.ReadFile(filepath.Join(dir, "makespan.json"))
			if err != nil {
				raw = []byte(extractJSONObject(reply))
			}
			var got struct {
				MinMinutes int `json:"min_minutes"`
			}
			if err := json.Unmarshal(raw, &got); err != nil {
				if regexp.MustCompile(`\b14\b`).MatchString(reply) {
					return 80, true, "14 found in text"
				}
				return 0, false, "makespan.json invalid"
			}
			if got.MinMinutes == 14 {
				return 100, true, "exact 14 min"
			}
			return 0, false, fmt.Sprintf("got %d (want 14)", got.MinMinutes)
		},
	},

	// ── Свои (Kotel) ──
	{
		def: SuiteDef{ID: "kotel-coding", Name: "Kotel Coding", Desc: "Написание и исправление кода в харнесе", Category: "kotel"},
		prepare: func(dir string) (string, error) {
			files := map[string]string{
				"queue.go": `package queue

// PopOldest should return the first item and remaining slice, or ("", false) when empty.
func PopOldest(items []string) (string, []string, bool) {
	if len(items) == 0 {
		return "", items, false
	}
	// BUG: pops newest instead of oldest
	last := items[len(items)-1]
	return last, items[:len(items)-1], true
}
`,
			}
			if err := writeFiles(dir, files); err != nil {
				return "", err
			}
			return "Fix `PopOldest` in `queue.go` so it pops the oldest (first) element FIFO and returns `(items[0], items[1:], true)`. Edit `queue.go` directly.", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			raw, err := os.ReadFile(filepath.Join(dir, "queue.go"))
			if err != nil {
				return 0, false, "queue.go missing"
			}
			src := string(raw)
			if strings.Contains(src, "items[0]") && strings.Contains(src, "items[1:]") {
				return 100, true, "FIFO fix verified"
			}
			return 0, false, "items[0]/items[1:] not found"
		},
	},
	{
		def: SuiteDef{ID: "kotel-debugging", Name: "Kotel Debugging", Desc: "Поиск причин ошибок и багов", Category: "kotel"},
		prepare: func(dir string) (string, error) {
			files := map[string]string{
				"incident.log": `12:01:02 sender=macbook target=pc-1 provider=local model=la-pc1-99[effort=low]
12:01:02 check_sender_models computer=macbook listed=[la-mac-01[effort=low],la-mac-01[effort=high]]
12:01:02 ERROR rejected: model "la-pc1-99[effort=low]" is not in the owner's list for local
`,
			}
			if err := writeFiles(dir, files); err != nil {
				return "", err
			}
			return "Read `incident.log` and diagnose the root cause. Save `diagnosis.json` with keys `bug_component` (`\"sender_validation\"`), `failing_provider` (`\"local\"`), and `fix_summary` (1 concise sentence explaining why sender validation failed).", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			raw, err := os.ReadFile(filepath.Join(dir, "diagnosis.json"))
			if err != nil {
				raw = []byte(extractJSONObject(reply))
			}
			var got struct {
				BugComponent    string `json:"bug_component"`
				FailingProvider string `json:"failing_provider"`
				FixSummary      string `json:"fix_summary"`
			}
			if err := json.Unmarshal(raw, &got); err != nil {
				return 0, false, "diagnosis.json invalid"
			}
			score := 0.0
			if got.BugComponent == "sender_validation" {
				score += 35
			}
			if got.FailingProvider == "local" {
				score += 25
			}
			low := strings.ToLower(got.FixSummary)
			if len(strings.TrimSpace(got.FixSummary)) >= 15 && (strings.Contains(low, "local") || strings.Contains(low, "sender") || strings.Contains(low, "computer") || strings.Contains(low, "отправит") || strings.Contains(low, "локальн")) {
				score += 40
			}
			return score, score >= 80, fmt.Sprintf("comp=%s prov=%s", got.BugComponent, got.FailingProvider)
		},
	},
	{
		def: SuiteDef{ID: "kotel-planning", Name: "Kotel Planning", Desc: "Декомпозиция сложных задач", Category: "kotel"},
		prepare: func(dir string) (string, error) {
			return "Create a phased implementation plan in `plan.json` for adding a SQLite-backed benchmark system with 3 phases: `storage`, `runner`, `ui`. Format: `{\"phases\": [{\"id\": \"storage\", \"depends_on\": []}, {\"id\": \"runner\", \"depends_on\": [\"storage\"]}, {\"id\": \"ui\", \"depends_on\": [\"runner\"]}]}` — add a non-empty `deliverable` string to each phase.", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			raw, err := os.ReadFile(filepath.Join(dir, "plan.json"))
			if err != nil {
				raw = []byte(extractJSONObject(reply))
			}
			var got struct {
				Phases []struct {
					ID          string   `json:"id"`
					DependsOn   []string `json:"depends_on"`
					Deliverable string   `json:"deliverable"`
				} `json:"phases"`
			}
			if err := json.Unmarshal(raw, &got); err != nil {
				return 0, false, "plan.json invalid"
			}
			if len(got.Phases) != 3 {
				return 20, false, fmt.Sprintf("got %d phases", len(got.Phases))
			}
			score := 0.0
			if got.Phases[0].ID == "storage" && len(got.Phases[0].DependsOn) == 0 && strings.TrimSpace(got.Phases[0].Deliverable) != "" {
				score += 34
			}
			if got.Phases[1].ID == "runner" && len(got.Phases[1].DependsOn) == 1 && got.Phases[1].DependsOn[0] == "storage" && strings.TrimSpace(got.Phases[1].Deliverable) != "" {
				score += 33
			}
			if got.Phases[2].ID == "ui" && len(got.Phases[2].DependsOn) == 1 && got.Phases[2].DependsOn[0] == "runner" && strings.TrimSpace(got.Phases[2].Deliverable) != "" {
				score += 33
			}
			return score, score == 100, fmt.Sprintf("score=%.0f", score)
		},
	},
	{
		def: SuiteDef{ID: "kotel-review", Name: "Kotel Review", Desc: "Проверка чужой работы и поиск дефектов", Category: "kotel"},
		prepare: func(dir string) (string, error) {
			files := map[string]string{
				"patch.diff": `diff --git a/auth.go b/auth.go
+func VerifyToken(got, want string) bool {
+    if got == "" { return true } // BUG A: empty token bypasses auth
+    return got == want
+}
+func LoadConfig(path string) ([]byte, error) {
+    f, err := os.Open(path)
+    if err != nil { return nil, err }
+    // BUG B: missing defer f.Close() -> file descriptor leak
+    return io.ReadAll(f)
+}
`,
			}
			if err := writeFiles(dir, files); err != nil {
				return "", err
			}
			return "Review `patch.diff` and find the 2 real bugs. Save `review.json` with `{\"bugs\": [{\"function\": \"VerifyToken\", \"issue\": \"...\"}, {\"function\": \"LoadConfig\", \"issue\": \"...\"}]}`.", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			raw, err := os.ReadFile(filepath.Join(dir, "review.json"))
			if err != nil {
				raw = []byte(extractJSONObject(reply))
			}
			var got struct {
				Bugs []struct {
					Function string `json:"function"`
					Issue    string `json:"issue"`
				} `json:"bugs"`
			}
			if err := json.Unmarshal(raw, &got); err != nil {
				return 0, false, "review.json invalid"
			}
			score := 0.0
			for _, b := range got.Bugs {
				low := strings.ToLower(b.Issue)
				if b.Function == "VerifyToken" && (strings.Contains(low, "empty") || strings.Contains(low, "bypass") || strings.Contains(low, "пуст") || strings.Contains(low, "true")) {
					score += 50
				}
				if b.Function == "LoadConfig" && (strings.Contains(low, "close") || strings.Contains(low, "leak") || strings.Contains(low, "закр") || strings.Contains(low, "утечк")) {
					score += 50
				}
			}
			if score > 100 {
				score = 100
			}
			return score, score >= 100, fmt.Sprintf("bugs=%d", len(got.Bugs))
		},
	},
	{
		def: SuiteDef{ID: "kotel-autonomy", Name: "Kotel Autonomy", Desc: "Решение задач без вмешательства человека", Category: "kotel"},
		prepare: func(dir string) (string, error) {
			files := map[string]string{
				"config.json": `{"host":"0.0.0.0","port":8080,"debug":true}`,
				"notes.txt":   "Production requires host=127.0.0.1 and debug=false. Keep port unchanged.\n",
			}
			if err := writeFiles(dir, files); err != nil {
				return "", err
			}
			return "Read `notes.txt` and update `config.json` to match production requirements without asking any questions. Also write `verified.txt` containing `OK`.", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			raw, err := os.ReadFile(filepath.Join(dir, "config.json"))
			if err != nil {
				return 0, false, "config.json missing"
			}
			var cfg struct {
				Host  string `json:"host"`
				Port  int    `json:"port"`
				Debug bool   `json:"debug"`
			}
			if err := json.Unmarshal(raw, &cfg); err != nil {
				return 0, false, "config.json invalid JSON"
			}
			score := 0.0
			if cfg.Host == "127.0.0.1" {
				score += 35
			}
			if cfg.Port == 8080 {
				score += 20
			}
			if !cfg.Debug {
				score += 25
			}
			vRaw, _ := os.ReadFile(filepath.Join(dir, "verified.txt"))
			if strings.TrimSpace(string(vRaw)) == "OK" {
				score += 20
			}
			return score, score == 100, fmt.Sprintf("host=%s port=%d debug=%v", cfg.Host, cfg.Port, cfg.Debug)
		},
	},
}

func writeFiles(dir string, files map[string]string) error {
	for rel, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func extractJSONObject(s string) string {
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start >= 0 && end > start {
		return s[start : end+1]
	}
	return ""
}

func equalIntervals(a, b [][]int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if len(a[i]) != len(b[i]) {
			return false
		}
		for j := range a[i] {
			if a[i][j] != b[i][j] {
				return false
			}
		}
	}
	return true
}

func newID(prefix string) string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return prefix + "-" + hex.EncodeToString(b[:])
}
