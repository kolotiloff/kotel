package benchmarks

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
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
		def: SuiteDef{ID: "swe-pro", Name: "Хранилище с TTL", Desc: "Срок действия записей и сортировка ключей", Category: "coding"},
		prepare: func(dir string) (string, error) {
			files := map[string]string{
				"README.md": "# MiniKV\nA tiny key-value store with TTL and prefix listing.\n",
				"store.go":  storeStarter,
			}
			if err := writeFiles(dir, files); err != nil {
				return "", err
			}
			return "Use plain Go, with sort.Strings and strings.HasPrefix as needed. Keep the data types, New and Set unchanged. In this workspace, fix both bugs in `store.go`:\n1. `Get(key, now)` must treat entries with `ExpiresAt > 0 && ExpiresAt <= now` as expired (return `\"\", false`).\n2. `KeysWithPrefix(prefix, now)` must exclude expired entries and return keys sorted lexicographically.\nEdit `store.go` directly and reply briefly when done.", nil
		},
		verify: verifyKV,
	},
	{
		def: SuiteDef{ID: "swe-verified", Name: "Лимит запросов", Desc: "Пополнение баланса, время и стоимость запроса", Category: "coding"},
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
			return "Keep the class and constructor intact. Use simple arithmetic, if, min, max and float. Fix rate_limiter.py:\n1. If `now < self.last_ts`, treat `elapsed` as `0.0` (do not subtract tokens or move `last_ts` backwards).\n2. Clamp `self.tokens` to `min(float(self.capacity), ...)`.\n3. Reject `cost <= 0` by raising `ValueError`.\nEdit `rate_limiter.py` directly.", nil
		},
		verify: verifyBucket,
	},
	{
		def: SuiteDef{ID: "terminal-bench", Name: "Разбор журналов", Desc: "Подсчёт ошибок в файлах", Category: "coding"},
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
			raw, err := artifact(dir, "summary.json")
			if err != nil {
				return 0, false, "summary.json not created"
			}
			var got struct {
				TotalFiles      int      `json:"total_files"`
				ErrorLines      int      `json:"error_lines"`
				FilesWithErrors []string `json:"files_with_errors"`
			}
			if err := decodeArtifact(raw, &got); err != nil {
				return 0, false, "invalid JSON"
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
			return score, score == 100, fmt.Sprintf("files=%d errors=%d list=%v", got.TotalFiles, got.ErrorLines, got.FilesWithErrors)
		},
	},
	{
		def: SuiteDef{ID: "livecode", Name: "Объединение интервалов", Desc: "Сортировка и расчёт общей длины", Category: "coding"},
		prepare: func(dir string) (string, error) {
			return "Solve this algorithm problem and write your final answer in `answer.json` in the workspace root.\nGiven intervals: `[[1,4],[0,2],[3,5],[7,10],[10,12],[15,18],[16,17]]`.\nMerge all overlapping or touching intervals (where `next.start <= prev.end`) and sort them ascending.\nWrite `answer.json` as `{\"merged\": [[...], ...], \"total_length\": <sum of (end-start) for merged intervals>}`.", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			raw, err := artifact(dir, "answer.json")
			if err != nil {
				return 0, false, "required result file missing"
			}
			var got struct {
				Merged      [][]int `json:"merged"`
				TotalLength int     `json:"total_length"`
			}
			if err := decodeArtifact(raw, &got); err != nil {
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
		def: SuiteDef{ID: "tau2-bench", Name: "Возврат заказа", Desc: "Расчёт по правилам обслуживания", Category: "agents"},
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
			raw, err := artifact(dir, "decision.json")
			if err != nil {
				return 0, false, "required result file missing"
			}
			var got struct {
				CustomerID    string `json:"customer_id"`
				MaxAllowedUSD int    `json:"max_allowed_usd"`
				Approved      bool   `json:"approved"`
			}
			if err := decodeArtifact(raw, &got); err != nil {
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
		def: SuiteDef{ID: "mcp-atlas", Name: "План вызовов MCP", Desc: "Порядок инструментов по схеме", Category: "agents"},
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
			raw, err := artifact(dir, "plan.json")
			if err != nil {
				return 0, false, "required result file missing"
			}
			var got struct {
				Calls []struct {
					Tool    string `json:"tool"`
					Purpose string `json:"purpose"`
				} `json:"calls"`
			}
			if err := decodeArtifact(raw, &got); err != nil {
				return 0, false, "plan.json invalid"
			}
			want := []string{"list_computers", "start_task", "wait", "task_report"}
			score := 0.0
			if len(got.Calls) != len(want) {
				return 0, false, "expected four calls"
			}
			for i, w := range want {
				if got.Calls[i].Tool == w {
					score += 20
					if strings.TrimSpace(got.Calls[i].Purpose) != "" {
						score += 5
					}
				}
			}
			return score, score == 100, fmt.Sprintf("matched %d calls", len(got.Calls))
		},
	},
	{
		def: SuiteDef{ID: "mrcr-v2", Name: "Поиск в журнале", Desc: "Извлечение фактов из длинного контекста", Category: "agents"},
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
			return "Read `cluster.log` completely and find the three `AUDIT_FACT_*` entries. Save a JSON object to `facts.json` containing exact keys `code`, `latency_ms` (int), and `checksum`.", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			raw, err := artifact(dir, "facts.json")
			if err != nil {
				return 0, false, "required result file missing"
			}
			var got struct {
				Code      string `json:"code"`
				LatencyMs int    `json:"latency_ms"`
				Checksum  string `json:"checksum"`
			}
			if err := decodeArtifact(raw, &got); err != nil {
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
		def: SuiteDef{ID: "ifbench", Name: "Формат документа", Desc: "Проверка пяти требований к тексту", Category: "agents"},
		prepare: func(dir string) (string, error) {
			return "Write a file `brief.md` following EVERY constraint strictly:\n1. First line must be exactly `# Release Brief`.\n2. Include exactly 3 bullet lines starting with `- `.\n3. Never use the word `beta` or `experimental` anywhere (case-insensitive).\n4. End with a line `STATUS: READY`.\n5. Total non-empty lines must be exactly 5.", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			raw, err := artifact(dir, "brief.md")
			text := strings.TrimRight(string(raw), "\r\n")
			if err != nil || strings.TrimSpace(text) == "" {
				return 0, false, "brief.md missing or empty"
			}
			var lines []string
			for _, ln := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
				if strings.TrimSpace(ln) != "" {
					lines = append(lines, ln)
				}
			}
			score := 0.0
			if strings.HasPrefix(text, "# Release Brief\n") || strings.HasPrefix(text, "# Release Brief\r\n") {
				score += 20
			}
			bullets := 0
			for _, ln := range lines {
				if strings.HasPrefix(ln, "- ") && strings.TrimSpace(ln[2:]) != "" {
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
		def: SuiteDef{ID: "arc-agi-2", Name: "Преобразование матрицы", Desc: "Поиск правила по примерам", Category: "reasoning"},
		prepare: func(dir string) (string, error) {
			return "Deduce the 3x3 grid transformation rule from these examples:\nExample 1:\nInput:  [[1,0,0],[0,2,0],[0,0,3]]\nOutput: [[3,0,0],[0,2,0],[0,0,1]]\nExample 2:\nInput:  [[4,5,0],[0,6,0],[7,0,8]]\nOutput: [[8,0,7],[0,6,0],[0,5,4]]\nNow transform:\nInput:  [[2,0,9],[1,3,0],[0,4,5]]\nWrite the output 3x3 grid to `grid.json` as `{\"output\": [[...],[...],[...]]}`.", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			raw, err := artifact(dir, "grid.json")
			if err != nil {
				return 0, false, "required result file missing"
			}
			var got struct {
				Output [][]int `json:"output"`
			}
			if err := decodeArtifact(raw, &got); err != nil {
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
		def: SuiteDef{ID: "gpqa-diamond", Name: "Размер контекста", Desc: "Расчёт доступной памяти", Category: "reasoning"},
		prepare: func(dir string) (string, error) {
			return "A GPU has 24 GiB VRAM. A 35B MoE model quantized to Q4_K_M takes 18.2 GiB for weights and 1.1 GiB for CUDA scratch buffers. Each 1,000 tokens of KV-cache takes 0.08 GiB. What is the maximum context window (in whole thousands of tokens, e.g. 50000) that fits strictly inside 24.0 GiB VRAM? Save `result.json` as `{\"max_context_tokens\": <int>}`.", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			// Available = 24.0 - 18.2 - 1.1 = 4.7 GiB -> 4.7 / 0.08 = 58.75 -> 58000 tokens
			raw, err := artifact(dir, "result.json")
			if err != nil {
				return 0, false, "required result file missing"
			}
			var got struct {
				MaxContextTokens int `json:"max_context_tokens"`
			}
			if err := decodeArtifact(raw, &got); err != nil {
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
		def: SuiteDef{ID: "hle", Name: "Расписание задач", Desc: "Зависимости и минимальное время", Category: "reasoning"},
		prepare: func(dir string) (string, error) {
			return "Five tasks A, B, C, D, E must run on 2 identical workers with durations A=7, B=5, C=4, D=3, E=3 minutes. Dependencies: C requires A; D requires B; E requires both C and D. Tasks cannot be preempted. What is the minimum total makespan (in minutes) to finish all 5 tasks? Save `makespan.json` as `{\"min_minutes\": <int>}`.", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			// Worker 1: A(0..7), C(7..11), E(11..14). Worker 2: B(0..5), D(5..8). Makespan = 14.
			raw, err := artifact(dir, "makespan.json")
			if err != nil {
				return 0, false, "required result file missing"
			}
			var got struct {
				MinMinutes int `json:"min_minutes"`
			}
			if err := decodeArtifact(raw, &got); err != nil {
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
		def: SuiteDef{ID: "kotel-coding", Name: "Очередь FIFO", Desc: "Исправление очереди на Go", Category: "kotel"},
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
			return "Fix `PopOldest` in `queue.go` so it pops the oldest (first) element FIFO and returns the first item, remaining slice and true. Preserve the empty case and signature. Use direct indexing and slicing. Edit `queue.go` directly.", nil
		},
		verify: verifyFIFO,
	},
	{
		def: SuiteDef{ID: "kotel-debugging", Name: "Диагностика", Desc: "Поиск причины ошибки маршрутизации", Category: "kotel"},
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
			return "Read incident.log. Save diagnosis.json with bug_component (sender_validation, worker_startup or network), failing_provider, and fix (restart_worker, validate_target_catalog, increase_timeout or reinstall_cli).", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			raw, err := artifact(dir, "diagnosis.json")
			if err != nil {
				return 0, false, "required result file missing"
			}
			var got struct {
				BugComponent    string `json:"bug_component"`
				FailingProvider string `json:"failing_provider"`
				Fix             string `json:"fix"`
			}
			if err := decodeArtifact(raw, &got); err != nil {
				return 0, false, "diagnosis.json invalid"
			}
			score := 0.0
			if got.BugComponent == "sender_validation" {
				score += 35
			}
			if got.FailingProvider == "local" {
				score += 25
			}
			if got.Fix == "validate_target_catalog" {
				score += 40
			}
			return score, score == 100, fmt.Sprintf("comp=%s prov=%s", got.BugComponent, got.FailingProvider)
		},
	},
	{
		def: SuiteDef{ID: "kotel-planning", Name: "План реализации", Desc: "Этапы и зависимости", Category: "kotel"},
		prepare: func(dir string) (string, error) {
			return "Create a phased implementation plan in `plan.json` for adding a SQLite-backed benchmark system with 3 phases: `storage`, `runner`, `ui`. Format: `{\"phases\": [{\"id\": \"storage\", \"depends_on\": []}, {\"id\": \"runner\", \"depends_on\": [\"storage\"]}, {\"id\": \"ui\", \"depends_on\": [\"runner\"]}]}` — add a non-empty `deliverable` string to each phase.", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			raw, err := artifact(dir, "plan.json")
			if err != nil {
				return 0, false, "required result file missing"
			}
			var got struct {
				Phases []struct {
					ID          string   `json:"id"`
					DependsOn   []string `json:"depends_on"`
					Deliverable string   `json:"deliverable"`
				} `json:"phases"`
			}
			if err := decodeArtifact(raw, &got); err != nil {
				return 0, false, "plan.json invalid"
			}
			if len(got.Phases) != 3 {
				return 0, false, fmt.Sprintf("got %d phases", len(got.Phases))
			}
			score := 0.0
			if got.Phases[0].ID == "storage" && got.Phases[0].DependsOn != nil && len(got.Phases[0].DependsOn) == 0 && strings.TrimSpace(got.Phases[0].Deliverable) != "" {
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
		def: SuiteDef{ID: "kotel-review", Name: "Ревью кода", Desc: "Поиск двух дефектов", Category: "kotel"},
		prepare: func(dir string) (string, error) {
			files := map[string]string{
				"patch.diff": `diff --git a/auth.go b/auth.go
+func VerifyToken(got, want string) bool {
+    if got == "" { return true }
+    return got == want
+}
+func LoadConfig(path string) ([]byte, error) {
+    f, err := os.Open(path)
+    if err != nil { return nil, err }
++    return io.ReadAll(f)
+}
`,
			}
			if err := writeFiles(dir, files); err != nil {
				return "", err
			}
			return "Review patch.diff. Save review.json with exactly two findings in bugs, each with function (VerifyToken or LoadConfig) and issue (one of empty_token_accepted, file_not_closed, wrong_encoding, missing_sort, wrong_path, accepts_mismatch). Use the matching code once per function.", nil
		},
		verify: func(dir, reply string) (float64, bool, string) {
			raw, err := artifact(dir, "review.json")
			if err != nil {
				return 0, false, "required result file missing"
			}
			var got struct {
				Bugs []struct {
					Function string `json:"function"`
					Issue    string `json:"issue"`
				} `json:"bugs"`
			}
			if err := decodeArtifact(raw, &got); err != nil {
				return 0, false, "review.json invalid"
			}
			if len(got.Bugs) != 2 || got.Bugs[0].Function == got.Bugs[1].Function {
				return 0, false, "expected two distinct findings"
			}
			want := map[string]string{"VerifyToken": "empty_token_accepted", "LoadConfig": "file_not_closed"}
			score := 0.0
			for _, b := range got.Bugs {
				if issue, ok := want[b.Function]; ok && b.Issue == issue {
					score += 50
				}
			}
			return score, score == 100, fmt.Sprintf("correct findings=%d", int(score/50))
		},
	},
	{
		def: SuiteDef{ID: "kotel-autonomy", Name: "Конфигурация", Desc: "Изменение настроек по инструкции", Category: "kotel"},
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
			raw, err := artifact(dir, "config.json")
			if err != nil {
				return 0, false, "config.json missing"
			}
			var cfg struct {
				Host  string `json:"host"`
				Port  int    `json:"port"`
				Debug *bool  `json:"debug"`
			}
			if err := decodeArtifact(raw, &cfg); err != nil {
				return 0, false, "config.json invalid JSON"
			}
			score := 0.0
			if cfg.Host == "127.0.0.1" {
				score += 35
			}

			if cfg.Debug != nil && !*cfg.Debug {
				score += 25
			}
			vRaw, _ := artifact(dir, "verified.txt")
			if strings.TrimSpace(string(vRaw)) == "OK" {
				score += 20
			}
			if cfg.Port == 8080 && score > 0 {
				score += 20
			}
			return score, score == 100, fmt.Sprintf("host correct=%t port correct=%t debug explicitly off=%t", cfg.Host == "127.0.0.1", cfg.Port == 8080, cfg.Debug != nil && !*cfg.Debug)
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

const storeStarter = `package minikv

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
`
