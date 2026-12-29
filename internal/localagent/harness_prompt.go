package localagent

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
	"github.com/kolotiloff/agent-messenger/internal/datasize"
	"github.com/kolotiloff/agent-messenger/internal/reportfields"
)

func datasetHarness(opts RunOptions) bool {
	return opts.Benchmark && opts.BenchmarkAnswerFile && opts.FullAccess && !opts.Messenger && !opts.Snapshot.Agent.ReadOnly
}

// Older installed CLIs keep their original command line and configuration.
func compactDatasetHarness(opts RunOptions, minimum string) bool {
	order, known := buildinfo.CompareVersions(opts.HarnessVersion, minimum)
	return datasetHarness(opts) && known && order >= 0
}

func reportAttachments(opts RunOptions) bool {
	return opts.Sink != nil && !opts.OwnerChat && !opts.Benchmark && !opts.Messenger
}

var reportImageInstruction = "Kotel sends your final reply as the task report. " + reportImagePathsInstruction

var reportImagePathsInstruction = "Only when requested, attach up to 4 project images (" + datasize.MB(reportfields.MaxImageBytes) + " each) by adding a final line with KOTEL_IMAGES followed by a JSON array of project-relative paths, e.g. KOTEL_IMAGES [\"out/view.png\"].\n"

const imageMarker = "KOTEL_IMAGES "

func splitHarnessImages(text string) (string, []string, error) {
	trimmed := strings.TrimSpace(text)
	n := strings.LastIndexByte(trimmed, '\n') + 1
	raw, ok := strings.CutPrefix(trimmed[n:], imageMarker)
	if !ok {
		return text, nil, nil
	}
	var images []string
	body := strings.TrimSpace(trimmed[:n])
	if body == "" || json.Unmarshal([]byte(raw), &images) != nil || len(images) == 0 || len(images) > 4 {
		return "", nil, errors.New("expected report text followed by KOTEL_IMAGES and a JSON array of 1 to 4 image paths")
	}
	return body, images, nil
}

func externalPrompt(opts RunOptions, history []Message, user string) (string, error) {
	adapter, ok := HarnessPackages[opts.Snapshot.Agent.Harness]
	if !ok {
		return "", unknownHarness
	}
	var b strings.Builder
	if instructions := strings.TrimSpace(opts.Snapshot.Agent.Instructions); instructions != "" {
		b.WriteString(instructions + "\n")
	}
	if datasetHarness(opts) {
		tool, exercise := adapter.exercise(user)
		user = exercise
		b.WriteString("Submit the requested JSON by calling the " + tool + " tool to create answer.json in the current working directory. Use the exact directory from your environment. A chat reply alone is not a submission. After the write succeeds, reply briefly.\n")
	}
	if (opts.OwnerChat || opts.Sink != nil) && !opts.Benchmark && !opts.Messenger {
		b.WriteString("Include all requested results in the final reply in the requested format. Intermediate messages and tool outputs are not part of the reply.\n")
	}
	if reportAttachments(opts) {
		b.WriteString(reportImageInstruction)
	}
	if (adapter.includeProjectSkills || opts.OwnerChat) && !opts.Benchmark && !opts.Messenger {
		// Keep safe mode. Describe project skills as files within the workspace,
		// without importing configuration, hooks or user-global directories.
		if skills := projectSkillPrompt(opts.Workspace); skills != "" {
			b.WriteString(skills + "\n")
		}
	}
	if opts.OwnerChat && !opts.Benchmark && !opts.Messenger {
		dir := filepath.ToSlash(opts.Workspace)
		mode := opts.Snapshot.Endpoint.Mode
		hint := ""
		if adapter.pathHint != nil {
			hint = adapter.pathHint(mode, dir)
		}
		if hint == "" {
			hint = "Use the current working directory as the project root. Pass relative paths to file tools. Do not invent an absolute path. "
		}
		b.WriteString(hint)
		b.WriteString("Follow the owner's output format. Omit tool-added line numbers when quoting file contents.\n")
	}
	if len(history) > 0 {
		prior, err := json.Marshal(history)
		if err != nil {
			return "", err
		}
		b.WriteString("Previous conversation for context only:\n")
		b.Write(prior)
		b.WriteString("\nRespond to the current request. Follow the latest follow_up, answer or owner_notes.\n")
	}
	b.WriteString(user)
	return b.String(), nil
}

// A drive path with forward slashes can be copied into tool JSON without
// backslash escapes. Only give the extra prefix to a local managed server.
func managedDrivePrefix(mode, dir string) string {
	if mode == EndpointModeManaged && len(dir) >= 3 && dir[1:3] == ":/" && !strings.ContainsAny(dir, "\r\n") {
		prefix, _ := json.Marshal(strings.TrimRight(dir, "/") + "/")
		return string(prefix)
	}
	return ""
}
