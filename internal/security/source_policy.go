package security

import (
	"fmt"
	"net"
	"net/netip"
	"strings"
)

type SourcePolicy struct {
	setupTrusted []netip.Prefix
	proxies      []netip.Prefix
}

func NewSourcePolicy(setupTrusted, trustedProxies []string) (SourcePolicy, error) {
	setup, err := parsePrefixes(setupTrusted)
	if err != nil {
		return SourcePolicy{}, fmt.Errorf("setup trusted CIDRs: %w", err)
	}
	proxies, err := parsePrefixes(trustedProxies)
	if err != nil {
		return SourcePolicy{}, fmt.Errorf("trusted proxy CIDRs: %w", err)
	}
	return SourcePolicy{setupTrusted: setup, proxies: proxies}, nil
}

func DefaultSourcePolicy() SourcePolicy {
	policy, _ := NewSourcePolicy([]string{"127.0.0.0/8", "::1/128"}, nil)
	return policy
}

func (p SourcePolicy) Resolve(remoteAddress, forwardedFor string) string {
	peer := addressFromRemote(remoteAddress)
	if !containsPrefix(p.proxies, peer) {
		return peer.String()
	}
	values := strings.Split(forwardedFor, ",")
	chain := make([]netip.Addr, 0, len(values))
	for _, value := range values {
		candidate, err := netip.ParseAddr(strings.TrimSpace(value))
		if err != nil {
			return peer.String()
		}
		chain = append(chain, candidate.Unmap())
	}
	for index := len(chain) - 1; index >= 0; index-- {
		if !containsPrefix(p.proxies, chain[index]) || index == 0 {
			return chain[index].String()
		}
	}
	return peer.String()
}

func (p SourcePolicy) AllowsSetup(source string) bool {
	address, err := netip.ParseAddr(source)
	return err == nil && containsPrefix(p.setupTrusted, address.Unmap())
}

func parsePrefixes(values []string) ([]netip.Prefix, error) {
	result := make([]netip.Prefix, 0, len(values))
	for _, value := range values {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(value))
		if err != nil {
			return nil, fmt.Errorf("invalid CIDR %q", value)
		}
		result = append(result, prefix.Masked())
	}
	return result, nil
}

func addressFromRemote(remoteAddress string) netip.Addr {
	host, _, err := net.SplitHostPort(remoteAddress)
	if err != nil {
		host = remoteAddress
	}
	address, err := netip.ParseAddr(host)
	if err != nil {
		return netip.IPv4Unspecified()
	}
	return address.Unmap()
}

func containsPrefix(prefixes []netip.Prefix, address netip.Addr) bool {
	for _, prefix := range prefixes {
		if prefix.Contains(address) {
			return true
		}
	}
	return false
}
