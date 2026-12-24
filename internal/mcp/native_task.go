package mcp

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

// A native worker receives a private, short-lived loopback capability instead
// of the project database or a task receipt. Only this CLI's stdio is relayed.
func nativeTask(endpoint string) error {
	return relayNativeTask(endpoint, os.Stdin, os.Stdout)
}

func relayNativeTask(endpoint string, in io.Reader, out io.Writer) error {
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Scheme != "http" || u.User != nil || u.Port() == "" || u.Path == "" || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("invalid worker address")
	}
	client := http.Client{Timeout: localagent.NativeToolWait + time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	scan := bufio.NewScanner(in)
	scan.Buffer(nil, 4<<20)
	for scan.Scan() {
		resp, err := client.Post(endpoint, "application/json", bytes.NewReader(scan.Bytes()))
		if err != nil {
			return errors.New("project tools disconnected")
		}
		_, err = io.Copy(out, io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if err != nil || resp.StatusCode != 200 {
			return errors.New("project tools unavailable")
		}
	}
	return scan.Err()
}
