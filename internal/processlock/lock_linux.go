//go:build linux

package processlock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

var ErrBusy = errors.New("database is in use; stop RouteForge before maintenance")

// Acquire serializes daemon lifetimes and offline maintenance. The lock file
// must not be unlinked after unlock: another process may already hold its inode.
func Acquire(databasePath string) (*os.File, error) {
	if databasePath == "" || strings.HasPrefix(databasePath, "file:") || strings.Contains(databasePath, "?") {
		return nil, fmt.Errorf("database must be a filesystem path, not a SQLite URI or DSN")
	}
	path, err := filepath.Abs(databasePath)
	if err != nil {
		return nil, err
	}
	if resolved, resolveErr := filepath.EvalSymlinks(path); resolveErr == nil {
		path = resolved
	} else if !errors.Is(resolveErr, os.ErrNotExist) {
		return nil, resolveErr
	} else {
		directory, err := filepath.EvalSymlinks(filepath.Dir(path))
		if err != nil {
			return nil, err
		}
		path = filepath.Join(directory, filepath.Base(path))
	}
	fd, err := unix.Open(path+".lock", unix.O_CREAT|unix.O_RDWR|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, fmt.Errorf("open database lock: %w", err)
	}
	file := os.NewFile(uintptr(fd), path+".lock")
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		file.Close()
		return nil, fmt.Errorf("database lock must be a regular file")
	}
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		file.Close()
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, ErrBusy
		}
		return nil, err
	}
	return file, nil
}
