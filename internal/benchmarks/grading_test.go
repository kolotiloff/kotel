package benchmarks

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func exercise(t *testing.T, id string) (string, suiteSpec) {
	t.Helper()
	d := t.TempDir()
	spec, ok := lookupSuite(id)
	if !ok {
		t.Fatal(id)
	}
	if _, err := spec.prepare(d); err != nil {
		t.Fatal(err)
	}
	return d, spec
}
func checkAnswer(t *testing.T, d string, spec suiteSpec, want bool, reply string) {
	t.Helper()
	score, ok, reason := spec.verify(d, reply)
	if ok != want || ok != (score == 100) || score < 0 {
		t.Fatalf("%s score %v passed %v: %s", spec.def.ID, score, ok, reason)
	}
}

func TestGradingRejectsCommentsAndChecksBehavior(t *testing.T) {
	for _, tc := range []struct {
		id, file, comment string
		repair            func(string) string
	}{
		{"kotel-coding", "queue.go", "// items[0], items[1:]", func(s string) string {
			s = strings.ReplaceAll(s, "items[len(items)-1]", "items[0]")
			s = strings.ReplaceAll(s, "items[:len(items)-1]", "items[1:]")
			return strings.ReplaceAll(s, "items", "queue")
		}},
		{"swe-pro", "store.go", "// ExpiresAt > 0 && ExpiresAt <= now, sort.Strings(out)", func(s string) string {
			s = strings.Replace(s, "if !ok {", "if !ok || (e.ExpiresAt > 0 && now >= e.ExpiresAt) {", 1)
			s = strings.Replace(s, "for k := range s.data {", "for k, v := range s.data { if v.ExpiresAt > 0 && v.ExpiresAt <= now { continue }", 1)
			return strings.Replace(s, "_ = sort.Strings", "sort.Strings(out)", 1)
		}},
		{"swe-verified", "rate_limiter.py", "# min(capacity, amount), max(0,elapsed), ValueError", func(s string) string {
			return s[:strings.Index(s, "        # BUG")] + `        if cost <= 0:
            raise ValueError("invalid cost")
        elapsed = max(0.0, now - self.last_ts)
        self.tokens = min(float(self.capacity), self.tokens + elapsed * self.refill_per_sec)
        self.last_ts = max(self.last_ts, now)
        if self.tokens >= cost:
            self.tokens -= cost
            return True
        return False
`
		}},
	} {
		t.Run(tc.id, func(t *testing.T) {
			d, s := exercise(t, tc.id)
			raw, err := artifact(d, tc.file)
			if err != nil {
				t.Fatal(err)
			}
			save := func(source string) {
				t.Helper()
				if err := writeFiles(d, map[string]string{tc.file: source}); err != nil {
					t.Fatal(err)
				}
			}
			save(string(raw) + "\n" + tc.comment + "\n")
			checkAnswer(t, d, s, false, "")
			src := tc.repair(string(raw))
			save(src)
			checkAnswer(t, d, s, true, "")
			switch tc.id {
			case "swe-pro":
				save(strings.Replace(src, "func New()", "func Removed()", 1))
				checkAnswer(t, d, s, false, "")
				save(strings.Replace(src, "Value: val,", `Value: "",`, 1))
				checkAnswer(t, d, s, false, "")
				save(strings.Replace(src, "if v.ExpiresAt > 0 && v.ExpiresAt <= now { continue }", "_ = v", 1))
				checkAnswer(t, d, s, false, "")
				src = strings.Replace(src, "for k, v := range s.data { if v.ExpiresAt > 0 && v.ExpiresAt <= now { continue }", "for k := range s.data { if _, ok := s.Get(k, now); !ok {continue}", 1)
				src = strings.Replace(src, "var out []string", "out := make([]string, 0, len(s.data))", 1)
				save(src)
				checkAnswer(t, d, s, true, "")
			case "swe-verified":
				save(strings.Replace(src, "max(self.last_ts, now)", "now", 1))
				checkAnswer(t, d, s, false, "")
				save(strings.Replace(src, "cost <= 0", "cost < 0", 1))
				checkAnswer(t, d, s, false, "")
			case "kotel-coding":
				save(strings.Replace(src, "len(queue) == 0", "len(queue) <= 1", 1))
				checkAnswer(t, d, s, false, "")
			}
		})
	}
}

func TestStructuredChecksRequireArtifacts(t *testing.T) {
	for _, tc := range []struct{ id, file, wrong, right string }{
		{"gpqa-diamond", "result.json", "58000 is wrong. The answer is 63000.", `{"max_context_tokens":58000}`},
		{"hle", "makespan.json", "14 is wrong. It takes 15.", `{"min_minutes":14}`},
		{"terminal-bench", "summary.json", "{}", `{"total_files":3,"error_lines":3,"files_with_errors":["a.log","b.log"]}`},
		{"livecode", "answer.json", "{}", `{"merged":[[0,5],[7,12],[15,18]],"total_length":13}`},
		{"tau2-bench", "decision.json", "{}", `{"customer_id":"cust_77","max_allowed_usd":100,"approved":true}`},
		{"mcp-atlas", "plan.json", "{}", `{"calls":[{"tool":"list_computers","purpose":"select"},{"tool":"start_task","purpose":"start"},{"tool":"wait","purpose":"observe"},{"tool":"task_report","purpose":"inspect"}]}`},
		{"mrcr-v2", "facts.json", "{}", `{"code":"KTL-7391","latency_ms":412,"checksum":"9f8e7d6c"}`},
		{"ifbench", "brief.md", "# Release Brief\n- a\n- b\n- c\nSTATUS: READY", "# Release Brief\n- a\n- b\n- c\nSTATUS: READY\n"},
		{"arc-agi-2", "grid.json", "{}", `{"output":[[5,4,0],[0,3,1],[9,0,2]]}`},
		{"kotel-debugging", "diagnosis.json", "{}", `{"bug_component":"sender_validation","failing_provider":"local","fix":"validate_target_catalog"}`},
		{"kotel-planning", "plan.json", "{}", `{"phases":[{"id":"storage","depends_on":[],"deliverable":"DB"},{"id":"runner","depends_on":["storage"],"deliverable":"Run"},{"id":"ui","depends_on":["runner"],"deliverable":"UI"}]}`},
		{"kotel-review", "review.json", `{"bugs":[{"function":"LoadConfig","issue":"file_not_closed"},{"function":"LoadConfig","issue":"file_not_closed"}]}`, `{"bugs":[{"function":"LoadConfig","issue":"file_not_closed"},{"function":"VerifyToken","issue":"empty_token_accepted"}]}`},
		{"kotel-autonomy", "config.json", `{"host":"127.0.0.1","port":8080}`, `{"host":"127.0.0.1","port":8080,"debug":false}`},
	} {
		t.Run(tc.id, func(t *testing.T) {
			d, s := exercise(t, tc.id)
			checkAnswer(t, d, s, false, tc.wrong)
			checkAnswer(t, d, s, false, tc.right)
			write := func(answer string) {
				if err := writeFiles(d, map[string]string{tc.file: answer, "verified.txt": "OK"}); err != nil {
					t.Fatal(err)
				}
			}
			if tc.id != "ifbench" {
				write(tc.wrong)
				checkAnswer(t, d, s, false, tc.right)
			}
			write(tc.right)
			checkAnswer(t, d, s, true, "")
			write(tc.right + tc.right)
			checkAnswer(t, d, s, false, "")
		})
	}
}

func TestGradingDoesNotExecuteCodeOrFollowLinks(t *testing.T) {
	d, s := exercise(t, "kotel-coding")
	raw, _ := artifact(d, "queue.go")
	if err := writeFiles(d, map[string]string{"queue.go": string(raw) + "\nfunc init(){ panic(\"unexpected\") }\n"}); err != nil {
		t.Fatal(err)
	}
	score, ok, _ := s.verify(d, "")
	if ok || score != unsupportedScore {
		t.Fatal(score)
	}
	path := filepath.Join(d, "result.json")
	if os.Symlink(filepath.Join(d, "queue.go"), path) == nil {
		if _, err := artifact(d, "result.json"); err == nil {
			t.Fatal("symlink accepted")
		}
	}
	for _, bad := range []string{`{"port":1,"port":2}`, `{"port":null}`, `{"port":1,"Port":2}`} {
		if decodeArtifact([]byte(bad), &map[string]int{}) == nil {
			t.Fatal(bad)
		}
	}
}

func TestVersionOneMigrationAndUnscoredSyntax(t *testing.T) {
	d := t.TempDir()
	db, err := OpenStore(d)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.CreateRun(Run{ID: "old", Status: "completed"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.db.Exec("ALTER TABLE benchmark_runs DROP COLUMN grader_version"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db, err = OpenStore(d)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	old, ok, err := db.GetRun("old")
	if err != nil || !ok || old.GraderVersion != 1 {
		t.Fatal(old, err)
	}
	r := NewRunner(db, t.TempDir(), func(_ context.Context, in TrialInput) TrialOutput {
		return TrialOutput{Err: writeFiles(in.Workspace, map[string]string{"queue.go": "package queue\nfunc init(){}\n"})}
	})
	_, err = r.Start(StartRunRequest{Participants: []Participant{{ID: "pc"}}, BenchmarkIDs: []string{"kotel-coding"}})
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	runs, err := db.ListRuns(50, false)
	if err != nil || len(runs) != 2 {
		t.Fatal(err)
	}
	if runs[0].GraderVersion != 3 || runs[1].GraderVersion != 1 || runs[0].Status != "failed" || len(runs[0].Scores) != 0 || len(runs[0].Errors) != 1 {
		t.Fatal(runs)
	}
}
