package dnsmasq

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"net"
	"strings"
	"time"
)

func probeDNS(ctx context.Context, address, name string, timeout time.Duration) error {
	return probeDNSWithDialer(ctx, &net.Dialer{}, address, name, timeout)
}

type dnsDialer interface {
	DialContext(context.Context, string, string) (net.Conn, error)
}

func probeDNSWithDialer(ctx context.Context, dialer dnsDialer, address, name string, timeout time.Duration) error {
	query, id, err := dnsQuery(name)
	if err != nil {
		return err
	}
	connection, err := dialer.DialContext(ctx, "udp4", address)
	if err != nil {
		return err
	}
	defer connection.Close()
	deadline := time.Now().Add(timeout)
	if contextDeadline, ok := ctx.Deadline(); ok && contextDeadline.Before(deadline) {
		deadline = contextDeadline
	}
	if err := connection.SetDeadline(deadline); err != nil {
		return err
	}
	if _, err := connection.Write(query); err != nil {
		return err
	}
	response := make([]byte, 4096)
	length, err := connection.Read(response)
	if err != nil {
		return err
	}
	if length < 12 || binary.BigEndian.Uint16(response[:2]) != id {
		return fmt.Errorf("invalid DNS response")
	}
	flags := binary.BigEndian.Uint16(response[2:4])
	if flags&0x8000 == 0 {
		return fmt.Errorf("packet is not a DNS response")
	}
	if code := flags & 0x000f; code != 0 && code != 3 {
		return fmt.Errorf("DNS response code %d", code)
	}
	return nil
}

func dnsQuery(name string) ([]byte, uint16, error) {
	name = strings.TrimSuffix(strings.TrimSpace(name), ".")
	if name == "" {
		return nil, 0, fmt.Errorf("DNS probe name is empty")
	}
	var random [2]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, 0, err
	}
	id := binary.BigEndian.Uint16(random[:])
	message := make([]byte, 12, 64)
	binary.BigEndian.PutUint16(message[0:2], id)
	binary.BigEndian.PutUint16(message[2:4], 0x0100)
	binary.BigEndian.PutUint16(message[4:6], 1)
	for _, label := range strings.Split(name, ".") {
		if len(label) == 0 || len(label) > 63 {
			return nil, 0, fmt.Errorf("invalid DNS probe name %q", name)
		}
		message = append(message, byte(len(label)))
		message = append(message, label...)
	}
	message = append(message, 0, 0, 1, 0, 1)
	return message, id, nil
}
