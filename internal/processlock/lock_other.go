//go:build !linux

package processlock

import (
	"errors"
	"os"
)

var ErrBusy = errors.New("database is in use; stop RouteForge before maintenance")

func Acquire(string) (*os.File, error) {
	return nil, errors.New("RouteForge daemon and offline maintenance require Linux file locking")
}
