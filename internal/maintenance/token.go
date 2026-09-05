package maintenance

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
)

// InitializeToken is idempotent and never replaces existing credentials.
func InitializeToken(path string) error {
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 4096 {
			return fmt.Errorf("existing admin token must be a private regular file (0600)")
		}
		value, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if len(strings.TrimSpace(string(value))) < 32 {
			return fmt.Errorf("existing admin token is too short; refusing to replace it")
		}
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	if _, err := file.WriteString(hex.EncodeToString(value) + "\n"); err != nil {
		return err
	}
	return file.Sync()
}
