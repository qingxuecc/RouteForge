//go:build linux

package main

import (
	"bufio"
	"crypto/subtle"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

func readPasswordFromTerminal(output io.Writer) (string, error) {
	terminal, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return "", fmt.Errorf("open terminal for password input: %w", err)
	}
	defer terminal.Close()
	state, err := unix.IoctlGetTermios(int(terminal.Fd()), unix.TCGETS)
	if err != nil {
		return "", fmt.Errorf("inspect terminal: %w", err)
	}
	hidden := *state
	hidden.Lflag &^= unix.ECHO
	if err := unix.IoctlSetTermios(int(terminal.Fd()), unix.TCSETS, &hidden); err != nil {
		return "", fmt.Errorf("disable terminal echo: %w", err)
	}
	defer unix.IoctlSetTermios(int(terminal.Fd()), unix.TCSETS, state) //nolint:errcheck -- best-effort terminal restoration
	reader := bufio.NewReaderSize(io.LimitReader(terminal, 4096), 256)
	first, err := promptPassword(reader, output, "New administrator password: ")
	if err != nil {
		return "", err
	}
	second, err := promptPassword(reader, output, "Confirm administrator password: ")
	if err != nil {
		return "", err
	}
	if subtle.ConstantTimeCompare([]byte(first), []byte(second)) != 1 {
		return "", fmt.Errorf("password confirmation does not match")
	}
	return first, nil
}

func promptPassword(reader *bufio.Reader, output io.Writer, prompt string) (string, error) {
	if _, err := fmt.Fprint(output, prompt); err != nil {
		return "", err
	}
	value, err := reader.ReadString('\n')
	if _, writeErr := fmt.Fprintln(output); writeErr != nil {
		return "", writeErr
	}
	if err != nil {
		return "", fmt.Errorf("read password: %w", err)
	}
	return strings.TrimSuffix(strings.TrimSuffix(value, "\n"), "\r"), nil
}
