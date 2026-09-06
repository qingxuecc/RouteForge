//go:build linux && m51packaging

package packaging_test

import (
	"io"
	"net"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

func (l *packageLab) startAndProbe() func() {
	l.t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		l.t.Fatal(err)
	}
	address := listener.Addr().String()
	listener.Close()
	command := exec.Command(l.binary(), "-listen", address, "-database", l.database(), "-secret-key", l.path("etc/routeforge/secret.key"))
	if err := command.Start(); err != nil {
		l.t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- command.Wait() }()
	var once sync.Once
	stop := func() {
		once.Do(func() {
			command.Process.Signal(syscall.SIGTERM)
			select {
			case <-done:
			case <-time.After(12 * time.Second):
				command.Process.Kill()
				<-done
			}
		})
	}
	l.t.Cleanup(stop)
	client := &http.Client{Timeout: time.Second}
	deadline := time.Now().Add(8 * time.Second)
	for {
		response, err := client.Get("http://" + address + "/")
		if err == nil {
			body, readErr := io.ReadAll(response.Body)
			response.Body.Close()
			if readErr != nil || response.StatusCode != 200 || !strings.Contains(string(body), `id="app"`) {
				l.t.Fatal("embedded Web response invalid")
			}
			break
		}
		if time.Now().After(deadline) {
			l.t.Fatal("packaged daemon did not serve Web")
		}
		time.Sleep(50 * time.Millisecond)
	}
	response, err := client.Get("http://" + address + "/api/v1/status")
	if err != nil {
		l.t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		l.t.Fatal("packaged API authentication missing")
	}
	response, err = client.Get("http://" + address + "/api/v1/setup/status")
	if err != nil {
		l.t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != http.StatusOK || !strings.Contains(string(body), `"initialized":false`) {
		l.t.Fatalf("packaged setup status invalid: status=%d body=%q err=%v", response.StatusCode, body, err)
	}
	return stop
}
