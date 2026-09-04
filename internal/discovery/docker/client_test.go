package docker

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestClientDiscoversNetworksContainersAndPublishedPorts(t *testing.T) {
	httpClient := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		switch request.URL.Path {
		case "/version":
			return jsonResponse(http.StatusOK, `{"Version":"28.3.3","ApiVersion":"1.51","Os":"linux","Arch":"amd64"}`), nil
		case "/networks":
			return jsonResponse(http.StatusOK, `[
				{"Id":"abcdef012345abcdef012345","Name":"z-internal","Driver":"bridge","Scope":"local","Internal":true,"Attachable":false,"IPAM":{"Config":[{"Subnet":"172.30.0.0/16","Gateway":"172.30.0.1"},{"Subnet":"fd00::/64","Gateway":"fd00::1"}]}},
				{"Id":"123456789abc123456789abc","Name":"bridge","Driver":"bridge","Scope":"local","Internal":false,"Attachable":false,"IPAM":{"Config":[{"Subnet":"172.17.0.0/16","Gateway":"172.17.0.1"}]}}
			]`), nil
		case "/containers/json":
			if request.URL.Query().Get("all") != "1" {
				t.Fatalf("all query = %q", request.URL.Query().Get("all"))
			}
			return jsonResponse(http.StatusOK, `[
				{"Id":"container-b","Names":["/web"],"Image":"nginx:latest","State":"running","Status":"Up 2 hours","Ports":[{"IP":"0.0.0.0","PrivatePort":80,"PublicPort":8080,"Type":"tcp"},{"PrivatePort":443,"Type":"tcp"}],"NetworkSettings":{"Networks":{"bridge":{"NetworkID":"123456789abc123456789abc","IPAddress":"172.17.0.2","GlobalIPv6Address":""}}}},
				{"Id":"container-a","Names":["/database"],"Image":"postgres:18","State":"exited","Status":"Exited (0)","Ports":[{"IP":"127.0.0.1","PrivatePort":5432,"PublicPort":5432,"Type":"tcp"}],"NetworkSettings":{"Networks":{"z-internal":{"NetworkID":"abcdef012345abcdef012345","IPAddress":"172.30.0.2","GlobalIPv6Address":""}}}}
			]`), nil
		default:
			return jsonResponse(http.StatusNotFound, `{}`), nil
		}
	})}

	client := newClient(httpClient, "http://docker")
	fixedNow := time.Date(2026, 9, 3, 12, 0, 0, 0, time.UTC)
	client.now = func() time.Time { return fixedNow }
	inventory, err := client.Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !inventory.Available || inventory.Engine.Version != "28.3.3" || !inventory.ObservedAt.Equal(fixedNow) {
		t.Fatalf("inventory metadata = %#v", inventory)
	}
	if len(inventory.Networks) != 2 || inventory.Networks[0].Name != "bridge" || len(inventory.Networks[1].IPv4Subnets) != 1 {
		t.Fatalf("networks = %#v", inventory.Networks)
	}
	if inventory.Networks[0].InterfaceName != "docker0" || inventory.Networks[1].InterfaceName != "br-abcdef012345" {
		t.Fatalf("network interface names = %#v", inventory.Networks)
	}
	if len(inventory.Containers) != 2 || inventory.Containers[0].Names[0] != "database" || inventory.Containers[1].Networks[0].Name != "bridge" {
		t.Fatalf("containers = %#v", inventory.Containers)
	}
	if len(inventory.PublishedPorts) != 2 || inventory.PublishedPorts[0].Exposure != "loopback" || inventory.PublishedPorts[1].Exposure != "all_interfaces" {
		t.Fatalf("published ports = %#v", inventory.PublishedPorts)
	}
}

func TestClientClassifiesVersionEndpointFailureAsUnavailable(t *testing.T) {
	httpClient := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return jsonResponse(http.StatusServiceUnavailable, `{}`), nil
	})}
	_, err := newClient(httpClient, "http://docker").Discover(context.Background())
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("error = %v, want ErrUnavailable", err)
	}
}

func TestClientRejectsMalformedDiscoveryResponse(t *testing.T) {
	httpClient := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.URL.Path == "/version" {
			return jsonResponse(http.StatusOK, `{"Version":"28.3.3"}`), nil
		}
		return jsonResponse(http.StatusOK, `not-json`), nil
	})}

	_, err := newClient(httpClient, "http://docker").Discover(context.Background())
	if err == nil || errors.Is(err, ErrUnavailable) {
		t.Fatalf("error = %v, want discovery response error", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}
