//go:build !linux

package main

import (
	"fmt"
	"io"
)

func readPasswordFromTerminal(io.Writer) (string, error) {
	return "", fmt.Errorf("protected terminal password entry is only supported on Linux")
}
