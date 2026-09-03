package dnsmasq

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"routeforge/internal/backend/filetxn"
)

type participantRunner struct {
	calls [][]string
	err   error
}

func (r *participantRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	call := append([]string{name}, args...)
	r.calls = append(r.calls, call)
	return nil, r.err
}

func TestParticipantRestoresIncludeAndRestartsService(t *testing.T) {
	path := filepath.Join(t.TempDir(), "routeforge.conf")
	if err := os.WriteFile(path, []byte("# previous RouteForge config\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	runner := &participantRunner{}
	participant := NewParticipant(runner, path, "after\n")
	snapshot, err := participant.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("after\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := participant.Restore(context.Background(), snapshot); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "# previous RouteForge config\n" {
		t.Fatalf("restored content = %q", content)
	}
	if len(runner.calls) != 2 || runner.calls[0][0] != "dnsmasq" || runner.calls[1][1] != "restart" {
		t.Fatalf("calls = %#v", runner.calls)
	}
}

func TestParticipantApplyRestartsService(t *testing.T) {
	path := filepath.Join(t.TempDir(), "routeforge.conf")
	runner := &participantRunner{}
	participant := NewParticipant(runner, path, "interface=br-lan\n")
	if err := participant.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(runner.calls) != 2 || runner.calls[0][0] != "dnsmasq" || runner.calls[1][1] != "restart" {
		t.Fatalf("calls = %#v", runner.calls)
	}
}

func TestParticipantRejectsExecutableRestoreDirectiveBeforeMutation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "routeforge.conf")
	raw, err := json.Marshal(filetxn.Snapshot{
		Exists:  true,
		Content: []byte("dhcp-script=/tmp/untrusted\n"),
		Mode:    0o644,
	})
	if err != nil {
		t.Fatal(err)
	}
	runner := &participantRunner{}
	participant := NewParticipant(runner, path, "")
	if err := participant.Restore(context.Background(), raw); err == nil {
		t.Fatal("expected executable dnsmasq directive to be rejected")
	}
	if len(runner.calls) != 0 {
		t.Fatalf("restore ran commands before validation: %#v", runner.calls)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("restore wrote include before validation: %v", err)
	}
}

func TestParticipantHealthChecksContentAndService(t *testing.T) {
	path := filepath.Join(t.TempDir(), "routeforge.conf")
	if err := os.WriteFile(path, []byte("expected\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := &participantRunner{}
	participant := NewParticipant(runner, path, "expected\n")
	if err := participant.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(runner.calls) != 1 || runner.calls[0][1] != "is-active" {
		t.Fatalf("calls = %#v", runner.calls)
	}
}

type staticDialer struct{ connection net.Conn }

func (d staticDialer) DialContext(context.Context, string, string) (net.Conn, error) {
	return d.connection, nil
}

func TestDNSProbeAcceptsLocalNXDomainResponse(t *testing.T) {
	client, server := net.Pipe()
	defer server.Close()
	serverError := make(chan error, 1)
	go func() {
		defer server.Close()
		request := make([]byte, 512)
		length, err := server.Read(request)
		if err != nil {
			serverError <- err
			return
		}
		response := append([]byte(nil), request[:length]...)
		binary.BigEndian.PutUint16(response[2:4], 0x8183)
		_, err = server.Write(response)
		serverError <- err
	}()
	if err := probeDNSWithDialer(context.Background(), staticDialer{connection: client}, "10.10.1.1:53", "localhost.", time.Second); err != nil {
		t.Fatal(err)
	}
	if err := <-serverError; err != nil {
		t.Fatal(err)
	}
}

func TestDNSQueryRejectsInvalidLabel(t *testing.T) {
	if _, _, err := dnsQuery(strings.Repeat("a", 64) + ".example"); err == nil {
		t.Fatal("expected invalid DNS name to be rejected")
	}
}
