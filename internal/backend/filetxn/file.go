package filetxn

import (
	"fmt"
	"os"
	"path/filepath"
)

type Snapshot struct {
	Exists  bool   `json:"exists"`
	Content []byte `json:"content,omitempty"`
	Mode    uint32 `json:"mode,omitempty"`
}

func Capture(path string) (Snapshot, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return Snapshot{}, nil
	}
	if err != nil {
		return Snapshot{}, err
	}
	if !info.Mode().IsRegular() {
		return Snapshot{}, fmt.Errorf("refuse to snapshot non-regular file %s", path)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return Snapshot{}, err
	}
	return Snapshot{Exists: true, Content: content, Mode: uint32(info.Mode().Perm())}, nil
}

func Restore(path string, snapshot Snapshot) error {
	if !snapshot.Exists {
		if err := os.Remove(path); err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		return syncDirectory(filepath.Dir(path))
	}
	mode := os.FileMode(snapshot.Mode).Perm()
	if mode == 0 {
		mode = 0o600
	}
	return Install(path, snapshot.Content, mode)
}

func Install(path string, content []byte, mode os.FileMode) error {
	directory := filepath.Dir(path)
	staged, err := os.CreateTemp(directory, ".routeforge-restore-*")
	if err != nil {
		return err
	}
	stagedPath := staged.Name()
	defer func() {
		_ = staged.Close()
		_ = os.Remove(stagedPath)
	}()
	if err := staged.Chmod(mode.Perm()); err != nil {
		return err
	}
	if _, err := staged.Write(content); err != nil {
		return err
	}
	if err := staged.Sync(); err != nil {
		return err
	}
	if err := staged.Close(); err != nil {
		return err
	}
	if err := os.Rename(stagedPath, path); err != nil {
		return fmt.Errorf("install %s: %w", path, err)
	}
	return syncDirectory(directory)
}

func syncDirectory(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}
