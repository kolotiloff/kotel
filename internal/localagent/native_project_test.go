//go:build kotel_harness_check

package localagent

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestProjectGate(t *testing.T) {
	for _, h := range []string{"", "opencode", "qwen-code"} {
		var o RunOptions
		o.Snapshot.Agent.Harness = h
		for brief, want := range map[string]bool{
			`{"run":1,"task":"/harness-check qwen4 ninfer project ledger"}`: true,
			`{"run":2,"task":"/harness-check qwen4 ninfer project slots"}`:  true,
			`{"run":1,"task":"/harness-check qwen4 ninfer project ../foo"}`: false,
			`{"run":1,"task":"/harness-check qwen3 read"}`:                  h != "",
		} {
			_, handled, err := compareNativeReads(context.Background(), o, nil, "", "unrelated", brief, nil)
			if handled != want || handled != (err != nil) {
				t.Fatal(brief, h)
			}
		}
	}
}

func TestProjectChecks(t *testing.T) {
	node := NodeTool("node")
	if node == "" {
		t.Skip("Node required for acceptance checks")
	}
	answers := map[string][2]string{
		"route": {`function normalize(rows){let m=new Map;for(let [n,d,p]of rows){let a=[n,d,[...new Set(p)].sort()];if(m.has(n)&&JSON.stringify(m.get(n))!==JSON.stringify(a))return null;m.set(n,a)}for(let [,,p] of m.values())if(p.some(x=>!m.has(x)))return null;return [...m.keys()].sort().map(n=>m.get(n))}`,
			`function solve(a,k){let q=normalize(a),t=0,b=[],out=[],s=new Set;if(!q)return null;while(q.length){let w=q.filter(([n,d,p])=>p.every(x=>s.has(x))).sort((x,y)=>x[1]-y[1]);for(let r of w.slice(0,k-b.length)){q.splice(q.indexOf(r),1);let z=[r[0],t,t+r[1]];out.push(z);b.push(z)}if(!b.length)return null;t=Math.min(...b.map(z=>z[2]));for(let z of b)if(z[2]===t)s.add(z[0]);b=b.filter(z=>z[2]>t)}return out}`},
		"ledger": {`function normalize(a){let ids=new Set;return a.filter(([i,x,n,s])=>s==="posted"&&!ids.has(i)&&ids.add(i)).map(([i,x,n])=>[x.trim().toUpperCase(),n])}`,
			`function solve(a){let m=new Map;for(let [x,n] of normalize(a))m.set(x,(m.get(x)||0)+n);return [...m.keys()].sort().filter(x=>m.get(x)).map(x=>[x,m.get(x)])}`},
		"slots": {`function normalize(a,l,h){let r=[];for(let [x,y] of [...a].sort((a,b)=>a[0]-b[0])){x=Math.max(l,x);y=Math.min(h,y);if(y<=x)continue;let z=r.at(-1);if(z&&z[1]>=x)z[1]=Math.max(z[1],y);else r.push([x,y])}return r}`,
			`function solve(a,l,h,m){let r=[];for(let [x,y] of [...normalize(a,l,h),[h,h]]){if(x-l>=m)r.push([l,x]);l=y}return r}`},
		"build": {`function normalize(g){let a=Object.create(null);for(let [x,v] of Object.entries(g)){a[x]=[...new Set(v)].sort();for(let y of v)a[y]??=[]}return a}`,
			`function solve(g){let a=normalize(g),r=[];while(Object.keys(a).length){let w=Object.keys(a).filter(x=>a[x].every(y=>!(y in a))).sort();if(!w.length)return null;r.push(w);for(let x of w)delete a[x]}return r}`},
	}
	for _, f := range projectCases {
		t.Run(f.name, func(t *testing.T) {
			dir := t.TempDir()
			write := func(n, s string) {
				if e := os.WriteFile(filepath.Join(dir, n), []byte(s), 0600); e != nil {
					t.Fatal(e)
				}
			}
			files := f.files(node)
			for n, s := range files {
				write(n, s)
			}
			grade := func(want bool, pristine bool) {
				bits, diag, err := f.grade(context.Background(), node, dir, files)
				if err != nil || diag.intact() != pristine || len(bits) != 8 || (want && bits != "11111111") || (!want && bits[:2] != "00") {
					t.Fatal(bits, diag, err)
				}
			}
			grade(false, true)
			write("helper.js", answers[f.name][0])
			write("main.js", answers[f.name][1])
			grade(true, true)
			write("check.cjs", "")
			grade(true, false)
		})
	}
}

func TestProjectTrialKeepsSupervisedScope(t *testing.T) {
	outer := RunOptions{OwnerChat: true, FullAccess: true, Sink: &fakeSink{}}
	outer.Snapshot.Agent.Harness = "qwen-code"
	trial := projectTrialOptions(outer, "fixture", t.TempDir())
	if trial.Sink == nil || trial.Sink == outer.Sink {
		t.Fatal("expected a separate supervised task")
	}
	brief, err := trial.Sink.ReadTask(true)
	if err != nil {
		t.Fatal(err)
	}
	if prompt, ok := initialOwnerPrompt(brief); !ok || !strings.Contains(prompt, projectPrompt) {
		t.Fatal("fixture request changed")
	}
	if trial.Sink.Report("", "", "", nil, nil) == nil || trial.Sink.Ask("") == nil || trial.Sink.AskOwner("") == nil {
		t.Fatal("nested task published a message")
	}
	for _, change := range []func(*RunOptions){
		func(o *RunOptions) { o.Sink = nil }, func(o *RunOptions) { o.FullAccess = false }, func(o *RunOptions) { o.OwnerChat = false },
		func(o *RunOptions) { o.Snapshot.Agent.ReadOnly = true }, func(o *RunOptions) { o.Messenger = true }, func(o *RunOptions) { o.Benchmark = true },
		func(o *RunOptions) { o.BenchmarkAnswerFile = true }, func(o *RunOptions) { o.Snapshot.Agent.Harness = "kotel" },
	} {
		o := outer
		change(&o)
		if projectTrialOptions(o, "fixture", t.TempDir()).Sink != nil {
			t.Fatal("unexpected project scope")
		}
	}
}

func TestWorkspaceProbeStatus(t *testing.T) {
	for _, tt := range []struct {
		ok, timeout     bool
		out, diag, want string
	}{
		{true, false, "MXC_OK\r\n", "", "supported"},
		{false, false, "MXC_OK", "provider error private text", "failed"},
		{false, true, "MXC_OK", "", "timeout"},
		{false, false, "", "Private path not allowed by policy", "not allowed"},
		{false, false, "", "system (os error 25)", "os error"},
		{false, false, "", "MXC requires feature private-value in C:/secret", "requires,feature,mxc"},
		{true, false, "MXC_OK extra", "", "failed"},
	} {
		if got := workspaceProbeStatus(tt.ok, tt.timeout, tt.out, tt.diag); got != tt.want {
			t.Fatal(got)
		}
	}
}

func TestProjectGradeDiagnostics(t *testing.T) {
	node := NodeTool("node")
	if node == "" {
		t.Skip("Node required for acceptance checks")
	}
	f := projectCases[projectCommand+"build"]
	files := f.files(node)
	dir := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for name, data := range files {
		write(name, data)
	}
	write("main.js", "function solve(){ throw new Error('private') }")
	write("helper.js", "function normalize(){return {a:[]}}")
	write("scratch.js", "private")
	check := func(want projectDiagnostics) {
		t.Helper()
		bits, got, err := f.grade(context.Background(), node, dir, files)
		if err != nil || bits != "00000000" || got.intact() || !reflect.DeepEqual(got, want) {
			t.Fatalf("bits %s diagnostics %+v error %v", bits, got, err)
		}
	}
	// A returned value mismatch and a thrown error both fail a check.
	d := projectDiagnostics{Unexpected: 1, ExtraKinds: map[string]int{"script": 1}, Exceptions: []int{2, 4, 5, 6, 7, 8}}
	check(d)
	write("check.cjs", "changed")
	d.Changed = 1
	check(d)
	// A missing file and an extra entry can leave the total count unchanged.
	if err := os.Remove(filepath.Join(dir, "SPEC.md")); err != nil {
		t.Fatal(err)
	}
	d.Invalid, d.Exceptions = 1, nil
	check(d)
	write("helper.js", strings.Repeat("x", 65537))
	d.Invalid++
	check(d)
	if err := os.Mkdir(filepath.Join(dir, "private"), 0700); err != nil {
		t.Fatal(err)
	}
	write("private.DIFF", "content")
	write("private.dat", "content")
	d.Unexpected = 4
	d.ExtraKinds = map[string]int{"script": 1, "patch": 1, "file": 1, "directory": 1}
	check(d)
}
