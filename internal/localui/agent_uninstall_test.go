package localui

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The removal script asks first, removes the native install's launcher and
// versions folder, and leaves the sign-in folder alone.
func TestUninstallScriptRemovesOnlyTheProgram(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the PowerShell variant is not run here")
	}
	for _, fixture := range []struct {
		provider, command, folder, link, extra string
	}{
		{"claude", "claude", ".local/share/claude", "versions/1.0/claude", ""},
		{"codex", "codex", ".codex/packages/standalone", "current/bin/codex", "codex-code-mode-host"},
		{"cursor", "cursor-agent", ".local/share/cursor-agent", "versions/1.0/cursor-agent", "agent"},
	} {
		t.Run(fixture.provider, func(t *testing.T) {
			home := t.TempDir()
			folder := filepath.Join(home, fixture.folder)
			target := filepath.Join(folder, fixture.link)
			versions := filepath.Dir(target)
			bin := filepath.Join(home, ".local", "bin")
			profile := filepath.Join(home, "."+fixture.provider)
			for _, d := range []string{versions, bin, profile} {
				if err := os.MkdirAll(d, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(target, []byte("#!/bin/sh\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, filepath.Join(bin, fixture.command)); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(profile, "settings.json"), []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			if fixture.extra != "" {
				extraTarget := target
				if fixture.provider == "codex" {
					extraTarget = filepath.Join(versions, fixture.extra)
					if err := os.WriteFile(extraTarget, []byte("#!/bin/sh\n"), 0o700); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.Symlink(extraTarget, filepath.Join(bin, fixture.extra)); err != nil {
					t.Fatal(err)
				}
			}
			script, argv := uninstallScript(runtime.GOOS, fixture.provider, dir, filepath.Join(bin, fixture.command))
			script = strings.ReplaceAll(script, "/opt/homebrew/bin /usr/local/bin", shellLine([]string{filepath.Join(dir, "no-global-tools")}, nil))
			if err := os.WriteFile(filepath.Join(dir, "uninstall.sh"), []byte(script), 0o600); err != nil {
				t.Fatal(err)
			}
			run := func(answer string) string {
				cmd := exec.Command(argv[0], argv[1:]...)
				cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin"}
				cmd.Stdin = strings.NewReader(answer + "\n")
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("%v: %s", err, out)
				}
				return string(out)
			}
			if out := run("n"); !strings.Contains(out, "ничего не удалено") {
				t.Fatalf("refusal: %s", out)
			}
			if _, err := os.Lstat(filepath.Join(bin, fixture.command)); err != nil {
				t.Fatal("removed after a refusal")
			}
			if out := run("y"); !strings.Contains(out, "CLI удалён") {
				t.Fatalf("removal: %s", out)
			}
			if _, err := os.Lstat(filepath.Join(bin, fixture.command)); !os.IsNotExist(err) {
				t.Fatal("launcher kept")
			}
			if fixture.extra != "" {
				if _, err := os.Lstat(filepath.Join(bin, fixture.extra)); !os.IsNotExist(err) {
					t.Fatal("companion launcher kept")
				}
			}
			if _, err := os.Stat(folder); !os.IsNotExist(err) {
				t.Fatal("versions folder kept")
			}
			if _, err := os.Stat(filepath.Join(profile, "settings.json")); err != nil {
				t.Fatal("sign-in folder touched")
			}
			if out := run("y"); !strings.Contains(out, "удалять нечего") {
				t.Fatalf("second run: %s", out)
			}
		})
	}
}

// The Windows script never opens a web page and asks before removing.
func TestUninstallScriptWindowsAsks(t *testing.T) {
	for _, p := range []string{"claude", "codex", "cursor"} {
		script, _ := uninstallScript("windows", p, `C:\x`, `C:\x\a.exe`)
		if !strings.Contains(script, "Read-Host") || strings.Contains(script, "Start-Process") || strings.Contains(script, "http") {
			t.Fatalf("%s: %s", p, script)
		}
	}
}

// A Windows fixture uses the same file layout as the standalone installers,
// without touching the runner's user profile or using a package manager.
func TestWindowsUninstallNative(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("requires Windows PowerShell and directory junctions")
	}
	for _, fixture := range []struct{ label, provider string }{
		{"claude", "claude"}, {"codex", "codex"}, {"cursor", "cursor"}, {"legacy-cursor", "cursor"},
	} {
		t.Run(fixture.label, func(t *testing.T) {
			provider := fixture.provider
			home := t.TempDir()
			local := filepath.Join(home, "AppData", "Local")
			t.Setenv("USERPROFILE", home)
			t.Setenv("LOCALAPPDATA", local)
			t.Setenv("CODEX_HOME", "")
			t.Setenv("CODEX_INSTALL_DIR", "")
			bin := filepath.Join(home, ".local", "bin")
			folder := filepath.Join(home, ".local", "share", "claude")
			name := provider
			switch provider {
			case "codex":
				folder = filepath.Join(home, ".codex", "packages", "standalone")
				bin = filepath.Join(local, "Programs", "OpenAI", "Codex", "bin")
			case "cursor":
				bin = filepath.Join(local, "cursor-agent")
				folder = bin
				name = "cursor-agent"
			}
			fileDir := bin
			extension := ".exe"
			names := append([]string{name}, map[string][]string{"codex": {"codex-code-mode-host"}, "cursor": {"agent"}}[provider]...)
			if fixture.label == "legacy-cursor" {
				name, extension = "agent", ".cmd"
				names = []string{name}
			}
			if provider == "codex" {
				fileDir = filepath.Join(folder, "current", "bin")
				if err := os.MkdirAll(filepath.Dir(bin), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			for _, path := range []string{fileDir, folder} {
				if err := os.MkdirAll(path, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			for _, cli := range names {
				if err := os.WriteFile(filepath.Join(fileDir, cli+extension), []byte("fixture"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			settings := filepath.Join(home, "."+provider+"-settings.json")
			if err := os.WriteFile(settings, []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
			script, argv := uninstallScript(runtime.GOOS, provider, home, filepath.Join(bin, name+extension))
			if provider == "codex" {
				cmd := exec.Command(argv[0], "-NoProfile", "-Command", "New-Item -ItemType Junction -Path $env:KOTEL_TEST_JUNCTION -Target $env:KOTEL_TEST_TARGET | Out-Null")
				cmd.Env = append(os.Environ(), "KOTEL_TEST_JUNCTION="+bin, "KOTEL_TEST_TARGET="+fileDir)
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("junction: %v: %s", err, out)
				}
			}
			// Make the test use the installer locations even when the host
			// also has an agent on its actual user or machine PATH.
			script = windowsFixturePATH(script)
			path := filepath.Join(home, "uninstall.ps1")
			if err := os.WriteFile(path, []byte("\ufeff"+script), 0o600); err != nil {
				t.Fatal(err)
			}
			for _, answer := range []string{"n", "y"} {
				cmd := exec.Command(argv[0], append([]string{"-NoProfile"}, argv[1:]...)...)
				cmd.Env = append(os.Environ(), "PATH="+filepath.Join(home, "empty-path"))
				cmd.Stdin = strings.NewReader(answer + "\r\n")
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("%v: %s", err, out)
				}
				t.Logf("answer %s: %s", answer, out)
				_, err = os.Lstat(filepath.Join(bin, name+extension))
				if answer == "n" && err != nil || answer == "y" && !os.IsNotExist(err) {
					t.Fatalf("after %s: %v", answer, err)
				}
			}
			if _, err := os.Lstat(folder); !os.IsNotExist(err) {
				t.Fatal("installation folder kept")
			}
			if provider == "codex" {
				if _, err := os.Lstat(bin); !os.IsNotExist(err) {
					t.Fatal("junction kept")
				}
			}
			if _, err := os.Stat(settings); err != nil {
				t.Fatal("settings touched", err)
			}
		})
	}
}

// A package manager can exit successfully without removing this copy.
// Use a private prefix including spaces and a relative launcher symlink.
func TestUninstallRequiresConfirmedRemoval(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX terminal fixture")
	}
	home := t.TempDir()
	bin := filepath.Join(home, "test prefix", "bin")
	npm := filepath.Join(home, "test prefix", "lib", "node_modules")
	program := filepath.Join(npm, "@openai", "codex", "bin", "codex.js")
	for _, d := range []string{bin, filepath.Dir(program)} {
		if err := os.MkdirAll(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(program, []byte("#!/bin/sh\nexit 9\n"), 0700); err != nil {
		t.Fatal(err)
	}
	cli := filepath.Join(bin, "codex")
	if err := os.Symlink("../lib/node_modules/@openai/codex/bin/codex.js", cli); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "npm"), []byte("#!/bin/sh\ncase \"$1\" in root) echo \"$TEST_NPM\";; uninstall) echo called >> \"$HOME/log\";; *) exit 1;;esac\n"), 0700); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	script, argv := uninstallScript(runtime.GOOS, "codex", dir, cli)
	if err := os.WriteFile(filepath.Join(dir, "uninstall.sh"), []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = []string{"HOME=" + home, "PATH=" + bin + ":/usr/bin:/bin", "TEST_NPM=" + npm}
	cmd.Stdin = strings.NewReader("y\n")
	out, err := cmd.CombinedOutput()
	if calls, _ := os.ReadFile(filepath.Join(home, "log")); string(calls) != "called\n" {
		t.Fatalf("unexpected uninstall: %s", out)
	}
	if err == nil || strings.Contains(string(out), "CLI удалён") {
		t.Fatalf("reported success for unchanged launcher: %s", out)
	}
	if _, err := os.Stat(cli); err != nil {
		t.Fatal(err)
	}
}

func TestUninstallRequiresMatchingHomebrew(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX terminal fixture")
	}
	home := t.TempDir()
	prefix := filepath.Join(home, "selected prefix")
	other := filepath.Join(home, "other prefix")
	bin := filepath.Join(prefix, "bin")
	target := filepath.Join(prefix, "Caskroom", "codex", "1", "codex")
	for _, d := range []string{bin, filepath.Dir(target), other} {
		if err := os.MkdirAll(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(target, []byte("#!/bin/sh\nexit 9\n"), 0700); err != nil {
		t.Fatal(err)
	}
	cli := filepath.Join(bin, "codex")
	if err := os.Symlink("../Caskroom/codex/1/codex", cli); err != nil {
		t.Fatal(err)
	}
	brew := `#!/bin/sh
case "$1" in
 --prefix) echo "$TEST_PREFIX";;
 uninstall) echo "$2" >> "$HOME/log"; rm -f "$TEST_PREFIX/bin/$2";;
 *) exit 1;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "brew"), []byte(brew), 0700); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{other, prefix} {
		dir := t.TempDir()
		script, argv := uninstallScript(runtime.GOOS, "codex", dir, cli)
		if err := os.WriteFile(filepath.Join(dir, "uninstall.sh"), []byte(script), 0600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Env = []string{"HOME=" + home, "PATH=" + bin + ":/usr/bin:/bin", "TEST_PREFIX=" + root}
		cmd.Stdin = strings.NewReader("y\n")
		out, err := cmd.CombinedOutput()
		calls, _ := os.ReadFile(filepath.Join(home, "log"))
		result, _ := os.ReadFile(filepath.Join(dir, "result"))
		if root == other {
			if err == nil || len(calls) != 0 || string(result) != "changed\n" {
				t.Fatalf("different prefix: calls=%q result=%q: %s", calls, result, out)
			}
		} else if err != nil || string(calls) != "codex\n" || string(result) != "removed\n" {
			t.Fatalf("matching prefix: calls=%q result=%q: %s", calls, result, out)
		}
	}
}

func TestUninstallTerminalReceiptsMatchSelection(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX CLI fixture")
	}
	root := t.TempDir()
	home := filepath.Join(root, "owner's home")
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	cli := filepath.Join(bin, "codex")
	other := filepath.Join(root, "another copy", "codex")
	if err := os.MkdirAll(filepath.Dir(other), 0700); err != nil {
		t.Fatal(err)
	}
	for _, item := range []string{cli, other} {
		if err := os.WriteFile(item, []byte("#!/bin/sh\nexit 8\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	var command []string
	old := startTerminalFunc
	startTerminalFunc = func(argv, env []string) error { command = argv; return nil }
	t.Cleanup(func() { startTerminalFunc = old })
	s := &agentSetup{root: root}
	attempt := func(selection, want, answer string) string {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"provider": "codex", "cli": selection})
		w := httptest.NewRecorder()
		s.uninstall(w, json.NewDecoder(bytes.NewReader(body)))
		var st setupState
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &st) != nil || st.State != "unknown" || st.ID == "" {
			t.Fatalf("before confirmation %d %+v", w.Code, st)
		}
		cmd := exec.Command(command[0], command[1:]...)
		cmd.Env = []string{"HOME=" + home, "PATH=" + bin + ":/bin:/usr/bin"}
		cmd.Stdin = strings.NewReader(answer + "\n")
		out, err := cmd.CombinedOutput()
		if err != nil && want != "changed" {
			t.Fatalf("%s %v", out, err)
		}
		for _, result := range s.list() {
			if result.Action == "uninstall" && result.Provider == "codex" {
				if result.ID != st.ID || result.State != want {
					t.Fatalf("wrong receipt: %+v %s", result, out)
				}
				return st.ID
			}
		}
		t.Fatal("lost removal result")
		return ""
	}
	stale := attempt(other, "changed", "y")
	attempt(cli, "cancelled", "n")
	for _, item := range []string{cli, other} {
		if _, err := os.Stat(item); err != nil {
			t.Fatal(err)
		}
	}
	last := attempt(cli, "removed", "y")
	if _, err := os.Stat(cli); !os.IsNotExist(err) {
		t.Fatal("selected executable still present")
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal("removed an unrelated copy", err)
	}
	if err := os.WriteFile(filepath.Join(s.dir("codex", "uninstall-"+stale), "result"), []byte("failed\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, result := range s.list() {
		if result.Action == "uninstall" && (result.ID != last || result.State != "removed") {
			t.Fatal(result)
		}
	}
}
