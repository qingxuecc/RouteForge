package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"routeforge/internal/domain"
)

var ErrUnavailable = errors.New("Docker Engine is unavailable")

const maximumResponseSize = 16 << 20

type Client struct {
	httpClient *http.Client
	baseURL    string
	now        func() time.Time
}

func NewUnixClient(socketPath string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	dialer := &net.Dialer{Timeout: timeout}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", socketPath)
		},
	}
	return newClient(&http.Client{Transport: transport, Timeout: timeout}, "http://docker")
}

func newClient(httpClient *http.Client, baseURL string) *Client {
	return &Client{httpClient: httpClient, baseURL: strings.TrimRight(baseURL, "/"), now: time.Now}
}

func (c *Client) Discover(ctx context.Context) (domain.DockerInventory, error) {
	var version versionResponse
	if err := c.get(ctx, "/version", &version); err != nil {
		return domain.DockerInventory{}, fmt.Errorf("read Docker Engine version: %w", err)
	}
	var networks []networkResponse
	if err := c.get(ctx, "/networks", &networks); err != nil {
		return domain.DockerInventory{}, fmt.Errorf("list Docker networks: %w", err)
	}
	var containers []containerResponse
	if err := c.get(ctx, "/containers/json?all=1", &containers); err != nil {
		return domain.DockerInventory{}, fmt.Errorf("list Docker containers: %w", err)
	}
	return inventory(version, networks, containers, c.now().UTC()), nil
}

func (c *Client) get(ctx context.Context, path string, result any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return err
	}
	response, err := c.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("%w: Docker Engine returned HTTP %d", ErrUnavailable, response.StatusCode)
	}
	payload, err := io.ReadAll(io.LimitReader(response.Body, maximumResponseSize+1))
	if err != nil {
		return fmt.Errorf("read Docker Engine response: %w", err)
	}
	if len(payload) > maximumResponseSize {
		return fmt.Errorf("Docker Engine response exceeds %d bytes", maximumResponseSize)
	}
	if err := json.Unmarshal(payload, result); err != nil {
		return fmt.Errorf("decode Docker Engine response: %w", err)
	}
	return nil
}
