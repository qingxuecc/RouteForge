package qos

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"routeforge/internal/backend/command"
	"routeforge/internal/domain"
)

const participantName = "qos-cake"

type DesiredPolicy struct {
	Policy    domain.QoSPolicy
	WANIfName string
	IFBIfName string
}
type qdiscDocument struct {
	Kind   string `json:"kind"`
	Handle string `json:"handle"`
	Parent string `json:"parent"`
	Root   bool   `json:"root"`
}
type snapshotEntry struct {
	UplinkID      string   `json:"uplinkId"`
	WANIfName     string   `json:"wanIfName"`
	IFBIfName     string   `json:"ifbIfName"`
	IFBExisted    bool     `json:"ifbExisted"`
	WANHadCake    bool     `json:"wanHadCake"`
	IFBHadCake    bool     `json:"ifbHadCake"`
	WANHadIngress bool     `json:"wanHadIngress"`
	WANOptions    []string `json:"wanOptions,omitempty"`
	IFBOptions    []string `json:"ifbOptions,omitempty"`
}
type participantSnapshot struct {
	Entries []snapshotEntry `json:"entries"`
}

type Participant struct {
	runner  command.Runner
	desired []DesiredPolicy
	targets []DesiredPolicy
	cleanup []DesiredPolicy
}

func NewParticipant(runner command.Runner, policies []domain.QoSPolicy, uplinks []domain.Uplink, interfaceNames map[string]string) *Participant {
	uplinkByID := map[string]domain.Uplink{}
	for _, uplink := range uplinks {
		uplinkByID[uplink.ID] = uplink
	}
	result := make([]DesiredPolicy, 0, len(policies))
	targets := make([]DesiredPolicy, 0, len(uplinks))
	for _, uplink := range uplinks {
		wan := domain.UplinkInterfaceName(uplink, interfaceNames[uplink.InterfaceID])
		if wan != "" {
			targets = append(targets, DesiredPolicy{WANIfName: wan, IFBIfName: ifbName(uplink.ID), Policy: domain.QoSPolicy{UplinkID: uplink.ID}})
		}
	}
	for _, policy := range policies {
		uplink, exists := uplinkByID[policy.UplinkID]
		if !policy.Enabled || !exists || !uplink.Enabled {
			continue
		}
		wan := domain.UplinkInterfaceName(uplink, interfaceNames[uplink.InterfaceID])
		if wan == "" {
			continue
		}
		result = append(result, DesiredPolicy{Policy: policy, WANIfName: wan, IFBIfName: ifbName(policy.UplinkID)})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Policy.ID < result[j].Policy.ID })
	sort.Slice(targets, func(i, j int) bool { return targets[i].Policy.UplinkID < targets[j].Policy.UplinkID })
	return &Participant{runner: runner, desired: result, targets: targets}
}

func NewRestoreParticipant(runner command.Runner) *Participant { return &Participant{runner: runner} }
func (p *Participant) Name() string                            { return participantName }

func (p *Participant) Snapshot(ctx context.Context) (json.RawMessage, error) {
	p.cleanup = nil
	desiredByUplink := make(map[string]DesiredPolicy, len(p.desired))
	for _, desired := range p.desired {
		desiredByUplink[desired.Policy.UplinkID] = desired
	}
	snapshot := participantSnapshot{Entries: make([]snapshotEntry, 0, len(p.targets))}
	for _, target := range p.targets {
		desired, configuring := desiredByUplink[target.Policy.UplinkID]
		if !configuring {
			desired = target
		}
		ifbExists, err := p.ifbExists(ctx, desired.IFBIfName)
		if err != nil {
			return nil, err
		}
		// Without a desired policy, the owned IFB alias is the authority that
		// permits removing the paired CAKE/ingress objects. An arbitrary CAKE
		// handle on the WAN alone is never treated as RouteForge-owned.
		if !configuring && !ifbExists {
			continue
		}
		wanQDiscs, err := p.qdiscs(ctx, desired.WANIfName)
		if err != nil {
			return nil, err
		}
		wanCake, err := validateManagedQDiscs(wanQDiscs, true)
		if err != nil {
			return nil, fmt.Errorf("uplink %s: %w", desired.Policy.UplinkID, err)
		}
		wanIngress := false
		for _, qdisc := range wanQDiscs {
			if qdisc.Kind == "ingress" && qdisc.Handle == "ffff:" {
				wanIngress = true
			}
		}
		var wanOptions, ifbOptions []string
		if wanCake {
			wanOptions, err = p.cakeOptions(ctx, desired.WANIfName)
			if err != nil {
				return nil, err
			}
		}
		ifbCake := false
		if ifbExists {
			ifbQDiscs, err := p.qdiscs(ctx, desired.IFBIfName)
			if err != nil {
				return nil, err
			}
			ifbCake, err = validateManagedQDiscs(ifbQDiscs, false)
			if err != nil {
				return nil, err
			}
			if ifbCake {
				ifbOptions, err = p.cakeOptions(ctx, desired.IFBIfName)
				if err != nil {
					return nil, err
				}
			}
		}
		snapshot.Entries = append(snapshot.Entries, snapshotEntry{UplinkID: desired.Policy.UplinkID, WANIfName: desired.WANIfName, IFBIfName: desired.IFBIfName, IFBExisted: ifbExists, WANHadCake: wanCake, IFBHadCake: ifbCake, WANHadIngress: wanIngress, WANOptions: wanOptions, IFBOptions: ifbOptions})
		if !configuring {
			p.cleanup = append(p.cleanup, desired)
		}
	}
	return json.Marshal(snapshot)
}

func (p *Participant) Apply(ctx context.Context) error {
	for _, target := range p.cleanup {
		if _, err := p.runner.Run(ctx, "tc", "qdisc", "del", "dev", target.WANIfName, "root"); !missing(err) {
			return err
		}
		if _, err := p.runner.Run(ctx, "tc", "qdisc", "del", "dev", target.WANIfName, "ingress"); !missing(err) {
			return err
		}
		if _, err := p.runner.Run(ctx, "tc", "qdisc", "del", "dev", target.IFBIfName, "root"); !missing(err) {
			return err
		}
		if _, err := p.runner.Run(ctx, "ip", "link", "delete", target.IFBIfName, "type", "ifb"); !missing(err) {
			return err
		}
	}
	for _, desired := range p.desired {
		if _, err := p.runner.Run(ctx, "ip", "link", "show", "dev", desired.IFBIfName); err != nil {
			if _, err := p.runner.Run(ctx, "ip", "link", "add", desired.IFBIfName, "type", "ifb"); err != nil {
				return err
			}
			if _, err := p.runner.Run(ctx, "ip", "link", "set", "dev", desired.IFBIfName, "alias", "routeforge:qos:"+desired.Policy.UplinkID); err != nil {
				return err
			}
		}
		if _, err := p.runner.Run(ctx, "ip", "link", "set", "dev", desired.IFBIfName, "up"); err != nil {
			return err
		}
		if _, err := p.runner.Run(ctx, "tc", cakeArgs("replace", desired.WANIfName, desired.Policy.UploadKbit, desired.Policy)...); err != nil {
			return err
		}
		_, _ = p.runner.Run(ctx, "tc", "qdisc", "del", "dev", desired.WANIfName, "ingress")
		if _, err := p.runner.Run(ctx, "tc", "qdisc", "add", "dev", desired.WANIfName, "handle", "ffff:", "ingress"); err != nil {
			return err
		}
		if _, err := p.runner.Run(ctx, "tc", "filter", "replace", "dev", desired.WANIfName, "parent", "ffff:", "protocol", "all", "pref", "49152", "matchall", "action", "mirred", "egress", "redirect", "dev", desired.IFBIfName); err != nil {
			return err
		}
		if _, err := p.runner.Run(ctx, "tc", cakeArgs("replace", desired.IFBIfName, desired.Policy.DownloadKbit, desired.Policy)...); err != nil {
			return err
		}
	}
	return nil
}

func (p *Participant) Health(ctx context.Context) error {
	for _, desired := range p.desired {
		for _, name := range []string{desired.WANIfName, desired.IFBIfName} {
			qdiscs, err := p.qdiscs(ctx, name)
			if err != nil {
				return err
			}
			found := false
			for _, qdisc := range qdiscs {
				if qdisc.Kind == "cake" && qdisc.Handle == "1:" {
					found = true
				}
			}
			if !found {
				return fmt.Errorf("CAKE qdisc is absent on %s", name)
			}
		}
	}
	return nil
}

func (p *Participant) Restore(ctx context.Context, raw json.RawMessage) error {
	var snapshot participantSnapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return fmt.Errorf("decode QoS snapshot: %w", err)
	}
	var result []error
	for index := len(snapshot.Entries) - 1; index >= 0; index-- {
		entry := snapshot.Entries[index]
		_, err := p.runner.Run(ctx, "tc", "qdisc", "del", "dev", entry.WANIfName, "root")
		result = appendIgnoringMissing(result, err)
		_, err = p.runner.Run(ctx, "tc", "qdisc", "del", "dev", entry.WANIfName, "ingress")
		result = appendIgnoringMissing(result, err)
		_, err = p.runner.Run(ctx, "tc", "qdisc", "del", "dev", entry.IFBIfName, "root")
		result = appendIgnoringMissing(result, err)
		if entry.WANHadCake {
			_, err = p.runner.Run(ctx, "tc", append([]string{"qdisc", "replace", "dev", entry.WANIfName, "root", "handle", "1:", "cake"}, entry.WANOptions...)...)
			result = append(result, err)
		}
		if entry.IFBHadCake {
			_, err = p.runner.Run(ctx, "tc", append([]string{"qdisc", "replace", "dev", entry.IFBIfName, "root", "handle", "1:", "cake"}, entry.IFBOptions...)...)
			result = append(result, err)
		}
		if entry.WANHadIngress {
			_, err = p.runner.Run(ctx, "tc", "qdisc", "add", "dev", entry.WANIfName, "handle", "ffff:", "ingress")
			result = append(result, err)
			_, err = p.runner.Run(ctx, "tc", "filter", "replace", "dev", entry.WANIfName, "parent", "ffff:", "protocol", "all", "pref", "49152", "matchall", "action", "mirred", "egress", "redirect", "dev", entry.IFBIfName)
			result = append(result, err)
		}
		if !entry.IFBExisted {
			_, err = p.runner.Run(ctx, "ip", "link", "delete", entry.IFBIfName, "type", "ifb")
			result = appendIgnoringMissing(result, err)
		}
	}
	return errors.Join(result...)
}

func cakeArgs(operation, device string, rate int, policy domain.QoSPolicy) []string {
	args := []string{"qdisc", operation, "dev", device, "root", "handle", "1:", "cake", "bandwidth", strconv.Itoa(rate) + "Kbit", string(policy.Diffserv), "rtt", strconv.Itoa(policy.RTTMillis) + "ms", "overhead", strconv.Itoa(policy.LinkOverhead)}
	if policy.NAT {
		args = append(args, "nat")
	} else {
		args = append(args, "nonat")
	}
	if policy.ACKFilter {
		args = append(args, "ack-filter")
	} else {
		args = append(args, "no-ack-filter")
	}
	return args
}

func (p *Participant) qdiscs(ctx context.Context, device string) ([]qdiscDocument, error) {
	output, err := p.runner.Run(ctx, "tc", "-j", "qdisc", "show", "dev", device)
	if err != nil {
		return nil, err
	}
	var result []qdiscDocument
	if len(output) == 0 {
		return result, nil
	}
	if err := json.Unmarshal(output, &result); err != nil {
		return nil, err
	}
	return result, nil
}
func (p *Participant) cakeOptions(ctx context.Context, device string) ([]string, error) {
	output, err := p.runner.Run(ctx, "tc", "qdisc", "show", "dev", device)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(output), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[0] != "qdisc" || fields[1] != "cake" || fields[2] != "1:" {
			continue
		}
		for index, field := range fields {
			if field == "bandwidth" {
				return append([]string(nil), fields[index:]...), nil
			}
		}
	}
	return nil, fmt.Errorf("cannot capture RouteForge CAKE options on %s", device)
}
func (p *Participant) ifbExists(ctx context.Context, name string) (bool, error) {
	output, err := p.runner.Run(ctx, "ip", "-j", "-d", "link", "show", "dev", name)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "does not exist") || strings.Contains(strings.ToLower(err.Error()), "not found") {
			return false, nil
		}
		return false, err
	}
	if !strings.Contains(string(output), "routeforge:qos:") {
		return false, fmt.Errorf("IFB %s exists but is not owned by RouteForge", name)
	}
	return true, nil
}

func validateManagedQDiscs(qdiscs []qdiscDocument, wan bool) (bool, error) {
	found := false
	for _, qdisc := range qdiscs {
		if qdisc.Kind == "cake" && qdisc.Handle == "1:" {
			found = true
			continue
		}
		if wan && qdisc.Kind == "ingress" && qdisc.Handle == "ffff:" {
			continue
		}
		if qdisc.Kind == "noqueue" || qdisc.Kind == "mq" || qdisc.Kind == "pfifo_fast" {
			continue
		}
		if qdisc.Root || qdisc.Parent == "root" {
			return false, fmt.Errorf("external root qdisc %s must be removed explicitly", qdisc.Kind)
		}
	}
	return found, nil
}

func ifbName(id string) string {
	digest := sha256.Sum256([]byte(id))
	return "rfi" + hex.EncodeToString(digest[:5])
}
func appendIgnoringMissing(values []error, err error) []error {
	if missing(err) {
		return values
	}
	return append(values, err)
}

func missing(err error) bool {
	return err == nil || strings.Contains(strings.ToLower(err.Error()), "no such") || strings.Contains(strings.ToLower(err.Error()), "cannot find") || strings.Contains(strings.ToLower(err.Error()), "not found")
}
