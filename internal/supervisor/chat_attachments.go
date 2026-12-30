package supervisor

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
)

func chatAttachments(folder string, paths []string) ([]broker.ChatImage, error) {
	if len(paths) < 1 || len(paths) > 4 || folder == "" {
		return nil, core.ErrRejected
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	const maxSource = 16 << 20
	remaining := broker.MaxChatAttachmentBytes
	var attachments []broker.ChatImage
	for _, path := range paths {
		if !filepath.IsLocal(path) || path == "." {
			return nil, errors.New("Choose a file inside the project folder.")
		}
		info, err := root.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > maxSource {
			return nil, fmt.Errorf("Attachment %q must be an accessible regular file of at most 16 MB.", path)
		}
		file, err := root.Open(path)
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(file, maxSource+1))
		file.Close()
		if err != nil || len(data) > maxSource {
			return nil, fmt.Errorf("Unable to read attachment %q.", path)
		}
		attachment, err := broker.PrepareChatAttachment(filepath.Base(path), data, remaining)
		if err != nil {
			return nil, fmt.Errorf("Attachment %q does not fit the chat's 112 KiB total limit.", path)
		}
		remaining -= len(attachment.Data)
		attachments = append(attachments, attachment)
	}
	return attachments, nil
}

func chatAttachmentResult(folder string, q core.CoordinationRequest, attachments []broker.ChatImage) (map[string]any, error) {
	type fileInfo struct {
		Index int    `json:"index"`
		Name  string `json:"name"`
		Size  int    `json:"size"`
	}
	if q.Index < 0 || q.Index > len(attachments) || q.SaveAs != "" && q.Index == 0 {
		return nil, core.ErrRejected
	}
	var pictures []broker.ChatImage
	var files []fileInfo
	out := map[string]any{"seq": q.Seq, "attachmentCount": len(attachments)}
	for i, attachment := range attachments {
		if q.Index != 0 && q.Index != i+1 {
			continue
		}
		if q.SaveAs != "" {
			if err := saveChatAttachment(folder, q.SaveAs, attachment.Data); err != nil {
				return nil, err
			}
			out["saved"] = q.SaveAs
		} else if attachment.Name == "" {
			pictures = append(pictures, attachment)
		} else {
			files = append(files, fileInfo{i + 1, attachment.Name, len(attachment.Data)})
		}
	}
	if len(pictures) > 0 {
		out["images"] = pictures
		out["imageCount"] = len(pictures)
	}
	if len(files) > 0 {
		out["files"] = files
	}
	return out, nil
}

func saveChatAttachment(folder, path string, data []byte) error {
	if folder == "" || !filepath.IsLocal(path) || path == "." {
		return errors.New("Choose a new file path inside the project folder.")
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return err
	}
	defer root.Close()
	file, err := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		_ = root.Remove(path)
		return err
	}
	return nil
}

func (s *Supervisor) coordinatorChatFolder(project string) (string, error) {
	projects, err := s.store.Projects()
	if err != nil {
		return "", err
	}
	for _, p := range projects {
		if p.Name == project && p.Folder != "" {
			return p.Folder, nil
		}
	}
	return "", core.ErrRejected
}
