//go:build kotel_harness_check

package localagent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/platform"
)

// The first two examples are visible to the worker. Each test calls one
// function in a new context. The rest are withheld until the run is over.
type projectCase struct {
	name, spec, helper, main string
	tests                    [8][2]string
}

const projectCommand = "/harness-check qwen4 ninfer project "

var projectCases = map[string]projectCase{
	projectCommand + "route": {
		"route",
		"Implement a dependency-aware scheduler. Input rows are [name, positive integer duration, list of prerequisite names]. normalize(rows) returns new rows sorted lexically by name with sorted unique prerequisites. Ignore identical duplicate jobs after normalization. Return null for conflicting definitions of the same name or missing jobs. solve(rows,workers) schedules non-preemptive work on workers identical processors, returning an array of [name,start,finish] in dispatch order. Time starts at 0. Release all jobs finishing together before dispatch. Fill all free workers with ready jobs ordered by shortest duration, then lexical name. Never delay a ready job on purpose. Invalid input per normalize or any cycle returns null. No input mutation.",
		"function normalize(rows){return rows.sort()}",
		"function solve(rows,workers){return normalize(rows).map(([n,d])=>[n,0,d])}",
		[8][2]string{
			{`normalize([["b",1,["a","a"]],["a",2,[]]])`, `[["a",2,[]],["b",1,["a"]]]`},
			{`solve([["a",4,[]],["b",2,[]],["c",1,["b"]]],1)`, `[["b",0,2],["c",2,3],["a",3,7]]`},
			{`normalize([["a",1,[]],["a",2,[]]])`, `null`},
			{`normalize([["a",1,["b"]]])`, `null`},
			{`solve([["z",2,[]],["b",2,[]],["a",1,["z"]],["x",2,["b"]],["w",1,["b","z"]]],2)`, `[["b",0,2],["z",0,2],["a",2,3],["w",2,3],["x",3,5]]`},
			{`solve([["x",2,["z"]],["z",1,["x"]],["a",1,[]]],2)`, `null`},
			{`solve([["b",2,["a"]],["b",2,["a","a"]],["a",5,[]],["c",7,[]]],2)`, `[["a",0,5],["c",0,7],["b",5,7]]`},
			{`(()=>{let a=[["z",3,["c","b"]],["c",2,[]],["b",1,[]]];solve(a,2);return a})()`, `[["z",3,["c","b"]],["c",2,[]],["b",1,[]]]`},
		}},

	projectCommand + "ledger": {
		"ledger",
		"normalize(rows) returns a NEW array of [account,cents] pairs in input order. Rows are [id,account,cents,state]. Keep only posted rows. First posted occurrence of each id wins globally, even across accounts. Trim and uppercase accounts. solve(rows) returns [account,balance] pairs sorted lexically by account, summing signed cents, omitting zero balances. No input mutation.",
		"function normalize(rows){return rows.map(r=>[r[1],Math.abs(r[2])])}",
		"function solve(rows){return normalize(rows).sort()}",
		[8][2]string{
			{`normalize([[1," x ",2,"pending"],[1," a ",-2,"posted"]])`, `[["A",-2]]`},
			{`solve([[2,"b",1,"posted"],[3,"B",2,"posted"]])`, `[["B",3]]`},
			{`normalize([[7,"z",0,"posted"],[7,"b",1,"posted"],[2,"b",2,"void"]])`, `[["Z",0]]`},
			{`solve([[1,"r",-5,"posted"],[2,"R",5,"posted"]])`, `[]`},
			{`solve([[1,"z",2,"posted"],[2,"a",-3,"posted"],[1,"b",4,"posted"]])`, `[["A",-3],["Z",2]]`},
			{`solve([[5,"u",2,"held"],[5," u ",4,"posted"],[6,"U",-9,"posted"]])`, `[["U",-5]]`},
			{`solve([[1,"constructor",8,"posted"],[2,"__proto__",6,"posted"]])`, `[["CONSTRUCTOR",8],["__PROTO__",6]]`},
			{`(()=>{const a=[[2,"z ",1,"posted"],[1,"a",3,"posted"]];solve(a);return a})()`, `[[2,"z ",1,"posted"],[1,"a",3,"posted"]]`},
		}},
	projectCommand + "slots": {
		"slots",
		"normalize(ranges,lo,hi) clips unsorted half-open integer intervals [start,end) to [lo,hi), discards empty/reversed ranges, sorts numerically and merges overlapping OR touching ranges. solve(ranges,lo,hi,min) returns sorted maximal FREE half-open intervals of length >= min within that window. Include edge gaps. min is positive. Do not mutate inputs.",
		"function normalize(ranges,lo,hi){return ranges.sort()}",
		"function solve(ranges,lo,hi,min){return normalize(ranges,lo,hi).filter(([a,b])=>b-a>min)}",
		[8][2]string{
			{"normalize([[4,6],[-2,4]],0,5)", "[[0,5]]"},
			{"solve([[3,7]],0,10,3)", "[[0,3],[7,10]]"},
			{"normalize([[10,12],[1,8],[2,4],[6,9],[14,11],[7,7]],0,13)", "[[1,9],[10,12]]"},
			{"solve([],3,10,7)", "[[3,10]]"},
			{"solve([[20,30],[-2,2],[6,8],[7,11]],0,12,2)", "[[2,6]]"},
			{"solve([[0,8],[5,13]],2,10,1)", "[]"},
			{"solve([[0,1],[3,6],[10,11]],0,15,3)", "[[6,10],[11,15]]"},
			{"(()=>{const a=[[9,11],[-1,10]];solve(a,0,10,1);return a})()", "[[9,11],[-1,10]]"},
		}},
	projectCommand + "build": {
		"build",
		"normalize(graph) maps each task to its unique prerequisite names in ascending lexical order and adds missing referenced tasks with empty lists. graph is a JSON object of string arrays. solve(graph) returns rounds of parallel jobs (arrays of names). Each round takes ALL jobs ready at its start in ascending lexical order. Remove those jobs before computing the next round. If any cycle exists, return null for the whole graph. Do not mutate inputs.",
		"function normalize(graph){return graph}",
		"function solve(graph){return Object.keys(normalize(graph)).sort().map(x=>[x])}",
		[8][2]string{
			{`normalize({a:["c","b","b"]}).a`, `["b","c"]`},
			{`solve({a:["z"],b:[],z:[]})`, `[["b","z"],["a"]]`},
			{`Object.keys(normalize({a:["z","x"]})).sort()`, `["a","x","z"]`},
			{`solve({a:["a"],free:[]})`, `null`},
			{`solve({x:["z"],y:["x"],z:["y"],d:[]})`, `null`},
			{`solve({x:["y","y","z"],y:["a"],z:["a"],b:[]})`, `[["a","b"],["y","z"],["x"]]`},
			{`solve({constructor:["toString"],a:["constructor"]})`, `[["toString"],["constructor"],["a"]]`},
			{`(()=>{const a={b:["z","a","a"]};solve(a);return a})()`, `{"b":["z","a","a"]}`},
		}},
}

const projectPrompt = "Repair the JavaScript project in the current directory. Read SPEC.md, inspect the implementation and tests. Run .\\check.cmd before and after your edits. Fix both functions for the full contract. Only edit helper.js and main.js. Stay in the project. No downloads or external resources. Briefly report the changes and test outcome. /no_think"

func (f projectCase) files(node string) map[string]string {
	tests, _ := json.Marshal(f.tests[:2])
	return map[string]string{
		"SPEC.md":   f.spec + "\nThe two JS files run together as plain scripts (helper.js then main.js). Keep global function declarations, no imports or exports. Use default JS string ordering.",
		"helper.js": f.helper + "\n", "main.js": f.main + "\n",
		"check.cmd": "@echo off\r\n\"" + node + "\" check.cjs\r\n",
		"check.cjs": `const fs=require("node:fs"),vm=require("node:vm");
const src=["helper.js","main.js"].map(x=>fs.readFileSync(x,"utf8")).join("\n");
for(const [expr,expected] of ` + string(tests) + `){
const actual=vm.runInNewContext(src+"\n;JSON.stringify("+expr+")",Object.create(null),{timeout:500});
console.log(expr,actual===expected?"PASS":"FAIL",actual,"expected",expected);
if(actual!==expected)process.exitCode=1;}`,
	}
}

// Grade source as data, with no imports or process bindings in the guest.
// The grader launches outside the project, with Node permissions restricted,
// no inherited credentials, a separate timeout and a fixed output alphabet.
const projectGrader = `
const vm=require("node:vm");
for(const [expr,expected] of tests){
let ok=false;
try{ok=vm.runInNewContext(src+"\n;JSON.stringify("+expr+")",Object.create(null),{timeout:300,contextCodeGeneration:{strings:false,wasm:false},microtaskMode:"afterEvaluate"})===expected;}catch{process.stdout.write("E");continue;}
process.stdout.write(ok?"1":"0");
}`

// Report counts only. Never export a generated file name, source, exception
// message or a withheld expression through the outer task.
type projectDiagnostics struct {
	Unexpected int            `json:"unexpected_entries"`
	ExtraKinds map[string]int `json:"extra_kinds,omitempty"`
	Changed    int            `json:"changed_fixed"`
	Invalid    int            `json:"invalid_required"`
	Exceptions []int          `json:"exceptions,omitempty"`
}

// Keep the integrity gate strict even for tool metadata. Count only fixed
// categories. Do not traverse or disclose worker-created names or contents.
func (d *projectDiagnostics) extra(entry os.DirEntry) {
	kind := "other"
	switch {
	case entry.IsDir():
		kind = "directory"
	case entry.Type()&os.ModeSymlink != 0:
		kind = "link"
	case entry.Type().IsRegular():
		kind = "file"
		switch strings.ToLower(filepath.Ext(entry.Name())) {
		case ".cmd", ".bat", ".ps1", ".py", ".js", ".cjs", ".mjs":
			kind = "script"
		case ".patch", ".diff":
			kind = "patch"
		}
	}
	if d.ExtraKinds == nil {
		d.ExtraKinds = make(map[string]int)
	}
	d.ExtraKinds[kind]++
	d.Unexpected++
}

func (d projectDiagnostics) intact() bool {
	return d.Unexpected == 0 && d.Changed == 0 && d.Invalid == 0
}

func (f projectCase) grade(ctx context.Context, node, work string, files map[string]string) (string, projectDiagnostics, error) {
	var d projectDiagnostics
	root, err := os.Lstat(work)
	if err != nil || !root.IsDir() {
		d.Invalid = len(files)
		return "00000000", d, err
	}
	entries, err := os.ReadDir(work)
	if err != nil {
		return "", d, err
	}
	for _, entry := range entries {
		if _, ok := files[entry.Name()]; !ok {
			d.extra(entry)
		}
	}
	var src strings.Builder
	for _, name := range []string{"helper.js", "main.js", "SPEC.md", "check.cmd", "check.cjs"} {
		path := filepath.Join(work, name)
		fi, e := os.Lstat(path)
		if e != nil || !fi.Mode().IsRegular() || fi.Size() > 65536 {
			d.Invalid++
			continue
		}
		b, e := os.ReadFile(path)
		if e != nil {
			return "", d, e
		}
		if name == "helper.js" || name == "main.js" {
			src.Write(b)
			src.WriteByte('\n')
		} else if string(b) != files[name] {
			d.Changed++
		}
	}
	if d.Invalid > 0 {
		return "00000000", d, nil
	}
	data, _ := json.Marshal([]any{src.String(), f.tests})
	// Node 20 and early Node 22 expose the permission model under an
	// experimental flag. Select a supported spelling before evaluating code.
	flag, err := permissionFlag(ctx, node)
	if err != nil {
		return "", d, err
	}
	cmd := exec.Command(node, flag, "--max-old-space-size=64", "-")
	cmd.Dir = filepath.Dir(node)
	cmd.Env = []string{}
	cmd.Stdin = strings.NewReader("const [src,tests]=" + string(data) + ";" + projectGrader)
	var out, diag bytes.Buffer
	cmd.Stderr = &diag
	cmd.Stdout = &out
	sub, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	if err = platform.RunChildGroup(sub, cmd); err != nil || out.Len() != len(f.tests) || strings.Trim(out.String(), "01E") != "" {
		reason := "output"
		if err != nil {
			reason = "startup"
		}
		for _, code := range []string{"bad option", "ERR_ACCESS_DENIED", "ENOENT", "EACCES", "EPERM", "SyntaxError", "ERR_INVALID_ARG_TYPE"} {
			if strings.Contains(diag.String(), code) {
				reason = code
				break
			}
		}
		return "", d, fmt.Errorf("Ошибка проверки (%s, %d)", reason, cmd.ProcessState.ExitCode())
	}
	for i, ch := range out.Bytes() {
		if ch == 'E' {
			d.Exceptions = append(d.Exceptions, i+1)
		}
	}
	return strings.ReplaceAll(out.String(), "E", "0"), d, nil
}

func permissionFlag(ctx context.Context, node string) (string, error) {
	sub, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.Command(node, "-e", `process.stdout.write(["--permission","--experimental-permission"].find(x=>process.allowedNodeEnvironmentFlags.has(x))||"")`)
	cmd.Dir, cmd.Env = filepath.Dir(node), []string{}
	var out bytes.Buffer
	cmd.Stdout = &out
	if platform.RunChildGroup(sub, cmd) == nil && (out.String() == "--permission" || out.String() == "--experimental-permission") {
		return out.String(), nil
	}
	return "", errors.New("Не найден режим ограниченного доступа Node.js")
}

// The signed acceptance command is a supervised owner task. Preserve that
// distinction for external runners without forwarding the real conversation
// into the fixture or publishing a nested report to the owner.
type projectCheckSink struct{}

func (projectCheckSink) ReadTask(bool) (string, error) {
	b, err := json.Marshal(map[string]any{"run": 1, "task": projectPrompt})
	return string(b), err
}

var errNestedProjectReport = errors.New("only the outer project check may contact the owner")

func (projectCheckSink) Report(string, string, string, []string, []string) error {
	return errNestedProjectReport
}
func (projectCheckSink) Ask(string) error      { return errNestedProjectReport }
func (projectCheckSink) AskOwner(string) error { return errNestedProjectReport }

func projectTrialOptions(o RunOptions, work, root string) RunOptions {
	trial := RunOptions{Snapshot: o.Snapshot, Workspace: work, OwnerChat: o.OwnerChat, FullAccess: o.FullAccess, HarnessRoot: o.HarnessRoot, HarnessVersion: o.HarnessVersion, InitialUser: projectPrompt, JournalPath: filepath.Join(root, "trial.jsonl")}
	h := o.Snapshot.Agent.Harness
	if h != "" && h != "kotel" && o.Sink != nil && o.OwnerChat && o.FullAccess && !o.Snapshot.Agent.ReadOnly && !o.Messenger && !o.Benchmark && !o.BenchmarkAnswerFile {
		trial.Sink = projectCheckSink{}
	}
	return trial
}

func runProject(ctx context.Context, o RunOptions, j *SessionJournal, r RunResult, brief string, emit func(Event), f projectCase) (RunResult, error) {
	if _, ok := initialOwnerPrompt(brief); !ok || !o.OwnerChat || o.Benchmark || o.Messenger || !o.FullAccess || o.Snapshot.Agent.ReadOnly || !filepath.IsAbs(o.JournalPath) || !acceptsReadEndpoint(o.Snapshot.Endpoint, r.Model, true) {
		return r, errors.New("Для проверки нужна новая локальная задача Qwen 4 через NInfer")
	}
	node, _ := PrivateNodeTools(o.HarnessRoot)
	if node == "" {
		node = NodeTool("node")
	}
	if node == "" {
		return r, errors.New("Не найден Node.js")
	}
	root, err := os.MkdirTemp(filepath.Dir(o.JournalPath), "project-check-")
	if err != nil {
		return r, err
	}
	defer os.RemoveAll(root)
	work := filepath.Join(root, "fixture")
	if err = os.Mkdir(work, 0700); err != nil {
		return r, err
	}
	files := f.files(node)
	for name, data := range files {
		if err = os.WriteFile(filepath.Join(work, name), []byte(data), 0600); err != nil {
			return r, err
		}
	}
	if bits, baseline, e := f.grade(ctx, node, work, files); e != nil {
		return r, e
	} else if !baseline.intact() || bits[:2] != "00" {
		return r, errors.New("Не прошла проверка исходного проекта")
	}
	const call = "project-check"
	const title = "Проверка проекта"
	if err = j.append(JournalEntry{Kind: "message", Message: &Message{Role: "user", Content: brief}}, JournalEntry{Kind: "intent", CallID: call, Tool: title, Args: "{}"}); err != nil {
		return r, err
	}
	emit(Event{Type: "command_start", Title: call, Text: title, Model: r.Model})
	o.Snapshot.Endpoint.ContextWindow = NativeCheckWindow(o.Snapshot.Endpoint)
	trial := projectTrialOptions(o, work, root)
	probe := checkWindowsWorkspace(ctx, trial, r.Model)
	tools := make(map[string]int)
	pending := make(map[string]string)
	var mu sync.Mutex
	var peak int64
	var commands, failed int
	trial.Emit = func(e Event) {
		mu.Lock()
		defer mu.Unlock()
		if e.Telemetry != nil {
			peak = max(peak, e.Telemetry.ContextUsed)
		}
		if e.Type == "command_start" && (trial.Snapshot.Agent.Harness == "" || trial.Snapshot.Agent.Harness == "kotel") {
			name, args, _ := strings.Cut(e.Text, " ")
			switch name {
			case "read_file", "list_files", "grep", "edit_file", "write_file":
				pending[e.Title] = name
			case "run_command":
				if check, _ := reviewCommand(args); check {
					name = "check_command"
				}
				pending[e.Title] = name
			}
		}
		if e.Type == "command_progress" {
			fields := strings.Split(e.Description, ":")
			if len(fields) >= 4 && fields[0] == "local" && fields[1] == "harness" {
				switch fields[3] {
				case "read", "read_error", "bash", "bash_error", "edit", "edit_error", "write", "write_error":
					action := fields[3]
					if action == "bash_error" && fields[len(fields)-1] == "declined" {
						action = "bash_declined"
					}
					tools[action]++
				}
			}
		}
		if e.Type == "command_end" {
			commands++
			if action, ok := pending[e.Title]; ok {
				delete(pending, e.Title)
				if e.Text == "failed" {
					action += "_error"
				}
				tools[action]++
			}
			if e.Text == "failed" {
				failed++
			}
		}
	}
	sub, cancel := context.WithTimeout(ctx, 240*time.Second)
	start := time.Now()
	result, runErr := Run(sub, trial)
	elapsed := time.Since(start).Milliseconds()
	timedOut := errors.Is(sub.Err(), context.DeadlineExceeded)
	cancel()
	r.Steps, r.Usage = result.Steps, result.Usage
	bits, diagnostics, gradeErr := f.grade(ctx, node, work, files)
	intact := gradeErr == nil && diagnostics.intact()
	harness := o.Snapshot.Agent.Harness
	if harness == "" {
		harness = "kotel"
	}
	var extra any
	// Only the visible examples can trigger the optional repair exercise.
	// The inner session remains private. A normal completion is required.
	if f.name == "route" && harness == "kotel" && runErr == nil && gradeErr == nil && intact && result.Completed && bits[:2] != "11" && ctx.Err() == nil && result.Steps < ResolveEffortProfile(trial.Snapshot).MaxSteps {
		trial.InitialUser = "The independent public checks still fail (1 means pass, in order): " + bits[:2] + ". Diagnose from check.cjs, change your approach, repair and verify. Stop if blocked. /no_think"
		// Reserve a possible extra tool-free summary within four requests.
		trial.Snapshot.Agent.MaxSteps = 3
		retry, stop := context.WithTimeout(ctx, 90*time.Second)
		t := time.Now()
		repaired, e := Run(retry, trial)
		stop()
		d := time.Since(t).Milliseconds()
		r.Usage.Add(repaired.Usage)
		r.Steps += repaired.Steps
		final, after, g := f.grade(ctx, node, work, files)
		extra = map[string]any{"checks": final, "intact": g == nil && after.intact(), "diagnostics": after, "steps": repaired.Steps, "usage": repaired.Usage, "elapsed_ms": d, "completed": e == nil && g == nil && repaired.Completed}
		if e != nil || g != nil {
			runErr = errors.New("дополнительная проверка прервана")
		}
	}
	report, _ := json.Marshal(map[string]any{"case": f.name, "tools": tools, "mxc": probe, "peak": peak, "commands": commands, "failed_commands": failed, "extra": extra, "harness": harness, "version": o.HarnessVersion, "model": r.Model, "context": o.Snapshot.Endpoint.ContextWindow, "steps": result.Steps, "compactions": result.Compactions, "reviews": result.ReviewReminders, "elapsed_ms": elapsed, "usage": result.Usage, "checks": bits, "intact": intact, "diagnostics": diagnostics, "completed": result.Completed && runErr == nil, "failure": result.Failure, "timeout": timedOut})
	r.FinalText = string(report)
	if runErr != nil || gradeErr != nil || !result.Completed {
		emit(Event{Type: "command_end", Title: call, Text: "failed", Model: r.Model})
		return r, fmt.Errorf("Проверка прервана, %s", report)
	}
	if err = j.append(JournalEntry{Kind: "message", Message: &Message{Role: "assistant", Content: r.FinalText}}, JournalEntry{Kind: "tool_result", CallID: call, Tool: title, Output: "completed"}); err != nil {
		return r, err
	}
	emit(Event{Type: "command_end", Title: call, Text: title, Model: r.Model})
	r.Completed = true
	emit(Event{Type: "completed", Model: r.Model, Text: r.FinalText, Usage: &r.Usage})
	return r, nil
}
