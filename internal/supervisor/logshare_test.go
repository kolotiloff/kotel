package supervisor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRedactLog(t *testing.T) {
	in := strings.Join([]string{
		"session 0f8fad5b-d9cb-469f-a165-70867728950e started",
		"code am1:eyJhIjoiYiJ9.Zm9vYmFy:abc sent",
		"fingerprint 3a7bd3e2360a3d29eea436fcfb7e44c735d117c42d1c1835420b6b9942dd4f1b",
		"Authorization: Bearer sk-abcdefghijklmnopqrstuvwxyz0123456789ABCD",
		"token=abc123 password: hunter2",
		"key eyJhbGciOiJIUzI1NiJ9eyJzdWIiOiIxMjM0NTY3ODkwIn0abcdefghij",
		"папка /Users/owner/Projects/agent-messenger/internal осталась",
		"задача task-0123456789abcdef готова",
		"Authorization: Basic dXNlcjpwYXNz",
		"proxy-authorization: Digest username=bob, response=6629fae49393a053",
		"access_token=ya29Xq refresh_token: 1RfT9 device_key=dk77Q",
		`{"session_id": "s3ss10n", "client_secret": "cl1entS", "api_key":"ak9K"} password=pw4Me`,
		"blob dGhpcy9pcy9h/YmFzZTY0+c3RyaW5n/d2l0aC9zbGFzaGVz/YW5k+cGx1cw==",
		"jwt eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0In0.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV",
		"proxy https://alice:s3cr3tP@proxy.example.com:8080/path",
		"код подтверждения 482913, code: 739105",
		"версия 2.4.1, 12 файлов, порт 8080, exit code 2, PID 123456",
	}, "\n")
	out := redactLog(in)
	for _, secret := range []string{"0f8fad5b", "eyJhIjoiYiJ9", "3a7bd3e2360a", "sk-abcdef", "abc123", "hunter2", "eyJhbGciOiJIUzI1NiJ9",
		"dXNlcjpwYXNz", "bob", "6629fae4", "ya29Xq", "1RfT9", "dk77Q", "s3ss10n", "cl1entS", "ak9K", "pw4Me",
		"dGhpcy9pcy9h", "YmFzZTY0", "d2l0aC9zbGFzaGVz", "SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV", "alice", "s3cr3tP",
		"482913", "739105"} {
		if strings.Contains(out, secret) {
			t.Fatalf("%q left in:\n%s", secret, out)
		}
	}
	for _, kept := range []string{"/Users/owner/Projects/agent-messenger/internal", "task-0123456789abcdef", "started", "готова",
		"proxy.example.com:8080/path", "версия 2.4.1, 12 файлов, порт 8080, exit code 2, PID 123456"} {
		if !strings.Contains(out, kept) {
			t.Fatalf("%q lost:\n%s", kept, out)
		}
	}
}

func TestLogTail(t *testing.T) {
	root := t.TempDir()
	if _, err := logTail(root, 10); err == nil {
		t.Fatal("no log must be an error")
	}
	old := filepath.Join(root, "background-1.log")
	_ = os.WriteFile(old, []byte("старый\n"), 0o600)
	past := time.Now().Add(-time.Hour)
	_ = os.Chtimes(old, past, past)
	var b strings.Builder
	for i := 1; i <= 300; i++ {
		b.WriteString("строка ")
		b.WriteString(strings.Repeat("x", i%7))
		b.WriteString("\n")
	}
	b.WriteString("последняя\n")
	_ = os.WriteFile(filepath.Join(root, "background-2.log"), []byte(b.String()), 0o600)
	got, err := logTail(root, 5)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	if len(lines) != 5 || lines[4] != "последняя" || strings.Contains(got, "старый") {
		t.Fatalf("tail %q", got)
	}
	// A newer empty log (a client that just started) is skipped; only
	// empty logs give a reason instead of an empty answer.
	empty := filepath.Join(root, "background-3.log")
	_ = os.WriteFile(empty, nil, 0o600)
	if got, err := logTail(root, 5); err != nil || !strings.HasSuffix(got, "последняя\n") {
		t.Fatalf("with an empty newer log %q %v", got, err)
	}
	only := t.TempDir()
	_ = os.WriteFile(filepath.Join(only, "background-1.log"), nil, 0o600)
	if _, err := logTail(only, 5); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("empty log: %v", err)
	}
	_ = os.Remove(empty)
	// A huge log is read from its end only, within the byte limit.
	_ = os.WriteFile(filepath.Join(root, "background-2.log"), []byte(strings.Repeat(strings.Repeat("я", 500)+"\n", 2000)+"конец\n"), 0o600)
	got, err = logTail(root, 1000)
	if err != nil || len(got) > maxLogBytes || !strings.HasSuffix(got, "конец\n") || !strings.HasPrefix(got, "я") {
		t.Fatalf("big tail %d %v %q", len(got), err, got[:20])
	}
}

func TestLogTailReadsOnlyClientFiles(t *testing.T) {
	root := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("background-notes.log", "unrelated")
	if _, err := logTail(root, 1); err == nil {
		t.Error("returned a file the client did not create")
	}
	if err := os.Symlink(filepath.Join(root, "background-notes.log"), filepath.Join(root, "background-27.log")); err == nil {
		if _, err := logTail(root, 1); err == nil {
			t.Error("followed a background symlink")
		}
		if err := os.Symlink(filepath.Join(root, "background-notes.log"), filepath.Join(root, "events.log")); err != nil {
			t.Fatal(err)
		}
		if _, err := logTail(root, 1); err == nil {
			t.Error("followed a journal symlink")
		}
	}
	write("background-31.log", "исправно\n")
	if got, err := logTail(root, 1); err != nil || got != "исправно\n" {
		t.Errorf("expected the client log, err=%v", err)
	}
}

func TestLogTailOmitsOversizedFragments(t *testing.T) {
	root := t.TempDir()
	for _, size := range []int{maxLogBytes, 5 * maxLogBytes} {
		for _, end := range []string{"", "\n"} {
			raw := "Authorization: " + strings.Repeat(" ", size) + "omit-this-fragment" + end
			if err := os.WriteFile(filepath.Join(root, "background-41.log"), []byte(raw), 0600); err != nil {
				t.Fatal(err)
			}
			if got, err := logTail(root, 10); err != nil || got == "" || strings.Contains(redactLog(got), "omit-this-fragment") {
				t.Errorf("expected an omission for %d, err=%v", size, err)
			}
		}
	}
}

func TestLastLinesBoundaries(t *testing.T) {
	for _, tc := range []struct {
		input string
		count int
		want  string
	}{
		{"one\ntwo\n", 1, "two\n"}, {"one\ntwo", 1, "two"}, {"one\n\n", 1, "\n"},
		{"один\nдва\n", 10, "один\nдва\n"}, {"a\nb\nc", 2, "b\nc"},
		{"a\nb", 0, ""}, {"", -1, ""}, {"a\n", 1, "a\n"},
		{strings.Repeat("a", maxLogBytes) + "\nlast", 2, "last"},
		{strings.Repeat("a", maxLogBytes), 1, strings.Repeat("a", maxLogBytes)},
	} {
		if got := lastLines(tc.input, tc.count); got != tc.want {
			t.Fatalf("%d bytes, %d lines: got %d bytes, want %d", len(tc.input), tc.count, len(got), len(tc.want))
		}
	}
}
