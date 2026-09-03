package networkmanager

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strings"
)

type HealthConfig struct {
	InterfaceMACs       map[string]string
	LANBridge           string
	LANCIDR             string
	WANIfName           string
	WANGateway          string
	RequireDefaultRoute bool
}

func (p *Participant) Health(ctx context.Context) error {
	active, err := listConnectionNames(ctx, p.runner, true)
	if err != nil {
		return err
	}
	activeSet := stringSet(active)
	for _, profile := range p.profiles {
		if !activeSet[profile.ID] {
			return fmt.Errorf("connection %s is not active", profile.ID)
		}
	}
	if err := p.checkInterfaceIdentities(ctx); err != nil {
		return err
	}
	if p.health.LANBridge != "" || p.health.LANCIDR != "" {
		if err := p.checkLANAddress(ctx); err != nil {
			return err
		}
	}
	if p.health.RequireDefaultRoute {
		if err := p.checkWANDefaultRoute(ctx); err != nil {
			return err
		}
	}
	return nil
}

type linkDocument struct {
	IfName           string `json:"ifname"`
	Address          string `json:"address"`
	PermanentAddress string `json:"permaddr"`
}

func (p *Participant) checkInterfaceIdentities(ctx context.Context) error {
	names := make([]string, 0, len(p.health.InterfaceMACs))
	for name := range p.health.InterfaceMACs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		output, err := p.runner.Run(ctx, "ip", "-j", "link", "show", "dev", name)
		if err != nil {
			return fmt.Errorf("inspect interface identity for %s: %w", name, err)
		}
		var links []linkDocument
		if err := json.Unmarshal(output, &links); err != nil {
			return fmt.Errorf("decode interface identity for %s: %w", name, err)
		}
		matched := false
		for _, link := range links {
			if link.IfName != name {
				continue
			}
			actual := link.PermanentAddress
			if actual == "" {
				actual = link.Address
			}
			parsed, err := net.ParseMAC(actual)
			matched = err == nil && strings.EqualFold(parsed.String(), p.health.InterfaceMACs[name])
			break
		}
		if !matched {
			return fmt.Errorf("interface %s no longer matches managed MAC %s", name, p.health.InterfaceMACs[name])
		}
	}
	return nil
}

type addressDocument struct {
	IfName   string `json:"ifname"`
	AddrInfo []struct {
		Family    string `json:"family"`
		Local     string `json:"local"`
		PrefixLen int    `json:"prefixlen"`
	} `json:"addr_info"`
}

func (p *Participant) checkLANAddress(ctx context.Context) error {
	want, err := netip.ParsePrefix(p.health.LANCIDR)
	if err != nil || !want.Addr().Is4() || p.health.LANBridge == "" {
		return fmt.Errorf("invalid LAN health expectation %q on %q", p.health.LANCIDR, p.health.LANBridge)
	}
	output, err := p.runner.Run(ctx, "ip", "-j", "address", "show", "dev", p.health.LANBridge)
	if err != nil {
		return fmt.Errorf("inspect LAN bridge %s: %w", p.health.LANBridge, err)
	}
	var links []addressDocument
	if err := json.Unmarshal(output, &links); err != nil {
		return fmt.Errorf("decode LAN bridge address state: %w", err)
	}
	for _, link := range links {
		if link.IfName != p.health.LANBridge {
			continue
		}
		for _, address := range link.AddrInfo {
			if address.Family == "inet" && address.Local == want.Addr().String() && address.PrefixLen == want.Bits() {
				return nil
			}
		}
	}
	return fmt.Errorf("LAN bridge %s does not hold expected address %s", p.health.LANBridge, want)
}

type routeDocument struct {
	Destination string `json:"dst"`
	Gateway     string `json:"gateway"`
	Device      string `json:"dev"`
}

func (p *Participant) checkWANDefaultRoute(ctx context.Context) error {
	if p.health.WANIfName == "" {
		return fmt.Errorf("missing WAN interface health expectation")
	}
	output, err := p.runner.Run(ctx, "ip", "-j", "route", "show", "default", "dev", p.health.WANIfName)
	if err != nil {
		return fmt.Errorf("inspect WAN default route on %s: %w", p.health.WANIfName, err)
	}
	var routes []routeDocument
	if err := json.Unmarshal(output, &routes); err != nil {
		return fmt.Errorf("decode WAN default route state: %w", err)
	}
	for _, route := range routes {
		if route.Destination != "default" || (route.Device != "" && route.Device != p.health.WANIfName) {
			continue
		}
		if p.health.WANGateway == "" || route.Gateway == p.health.WANGateway {
			return nil
		}
	}
	return fmt.Errorf("WAN %s has no expected default route (observed %s)", p.health.WANIfName, strings.TrimSpace(string(output)))
}
