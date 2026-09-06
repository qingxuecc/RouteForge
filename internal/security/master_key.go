package security

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
)

// LoadOrCreateMasterKey creates a root-only regular key file on first start.
// Symlinks and permissive existing files are rejected before reading.
func LoadOrCreateMasterKey(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("create master key directory: %w", err)
		}
		key := make([]byte, chachaKeySize)
		if _, err := rand.Read(key); err != nil {
			return nil, fmt.Errorf("generate master key: %w", err)
		}
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return nil, fmt.Errorf("create master key: %w", err)
		}
		if _, err := file.Write(key); err != nil {
			file.Close()
			return nil, fmt.Errorf("write master key: %w", err)
		}
		if err := file.Sync(); err != nil {
			file.Close()
			return nil, fmt.Errorf("sync master key: %w", err)
		}
		if err := file.Close(); err != nil {
			return nil, err
		}
		return key, nil
	}
	if err != nil {
		return nil, fmt.Errorf("inspect master key: %w", err)
	}
	return readMasterKey(path, info)
}

func LoadMasterKey(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("inspect master key: %w", err)
	}
	return readMasterKey(path, info)
}

func readMasterKey(path string, info os.FileInfo) ([]byte, error) {
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
		return nil, errorsNewInvalidKeyFile()
	}
	key, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read master key: %w", err)
	}
	if len(key) != chachaKeySize {
		return nil, fmt.Errorf("master key must contain exactly %d bytes", chachaKeySize)
	}
	return key, nil
}

const chachaKeySize = 32

func errorsNewInvalidKeyFile() error {
	return fmt.Errorf("master key must be a regular file with mode 0600")
}
