package platform

import (
	"errors"
	"os"
	"path/filepath"
)

const windowSetupFile = "window-setup"

// Builds with the wizard disabled wrote "pending". Those installations
// already have a profile and must not be prompted when they upgrade.
const windowSetupAvailable = "available-v1"
const windowDefaultModelFile = "window-default-model"

// MarkFreshWindowSetup records that this data root did not have an installed
// queue before the first client run. Existing and migrated roots keep their UI.
func MarkFreshWindowSetup(root, queue string) error {
	if _, err := os.Stat(queue); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	path := filepath.Join(root, windowSetupFile)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = f.WriteString(windowSetupAvailable)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return SyncDir(root)
}

func WindowSetupPending(root string) bool {
	raw, err := ReadFile(filepath.Join(root, windowSetupFile))
	return err == nil && string(raw) == windowSetupAvailable
}

// DismissWindowSetup records a lasting opt-out without altering project data.
func DismissWindowSetup(root string) error {
	return WritePrivateFile(filepath.Join(root, windowSetupFile), []byte("done"))
}

func WindowDefaultModel(root string) string {
	raw, _ := ReadFile(filepath.Join(root, windowDefaultModelFile))
	return string(raw)
}

func SetWindowDefaultModel(root, model string) error {
	return WritePrivateFile(filepath.Join(root, windowDefaultModelFile), []byte(model))
}
