package routing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"routeforge/internal/backend/command"
	"routeforge/internal/domain"
)

const participantName = "policy-routing"
const routeProtocol = "186"

type Slot struct {
	UplinkID     string `json:"uplinkId"`
	IfName       string `json:"ifName"`
	PointToPoint bool   `json:"pointToPoint,omitempty"`
	Mark         int    `json:"mark"`
	Table        int    `json:"table"`
	Priority     int    `json:"priority"`
}

type ruleDocument struct {
	Priority int    `json:"priority"`
	Table    any    `json:"table"`
	FWMark   string `json:"fwmark"`
	Protocol any    `json:"protocol"`
}

type routeDocument struct {
	Destination string `json:"dst"`
	Gateway     string `json:"gateway"`
	Device      string `json:"dev"`
}
type snapshotSlot struct {
	Slot   Slot            `json:"slot"`
	Rule   bool            `json:"rule"`
	Routes []routeDocument `json:"routes"`
}
type participantSnapshot struct {
	Slots []snapshotSlot `json:"slots"`
}

type Participant struct {
	runner command.Runner
	slots  []Slot
	before []Slot
}

func NewParticipant(runner command.Runner, slots []Slot) *Participant {
	return &Participant{runner: runner, slots: append([]Slot(nil), slots...)}
}
func (p *Participant) Name() string { return participantName }

func BuildSlots(uplinks []domain.Uplink, interfaceNames map[string]string) []Slot {
	ordered := append([]domain.Uplink(nil), uplinks...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].ID < ordered[j].ID })
	result := make([]Slot, 0, len(ordered))
	for _, uplink := range ordered {
		if !uplink.Enabled {
			continue
		}
		ifname := domain.UplinkInterfaceName(uplink, interfaceNames[uplink.InterfaceID])
		if ifname == "" {
			continue
		}
		slot := domain.UplinkRoutingSlot(uplink.ID)
		result = append(result, Slot{UplinkID: uplink.ID, IfName: ifname, PointToPoint: uplink.Type == domain.UplinkPPPoE, Mark: 0x10000 + slot, Table: 10000 + slot, Priority: 11000 + slot})
	}
	return result
}

func (p *Participant) Snapshot(ctx context.Context) (json.RawMessage, error) {
	rules, err := p.rules(ctx)
	if err != nil {
		return nil, err
	}
	byPriority := make(map[int]Slot, len(p.slots))
	for _, slot := range p.slots {
		byPriority[slot.Priority] = slot
	}
	for _, rule := range rules {
		if slot, ok := managedSlot(rule); ok {
			if desired, exists := byPriority[slot.Priority]; exists {
				slot.UplinkID, slot.IfName = desired.UplinkID, desired.IfName
			}
			byPriority[slot.Priority] = slot
		}
	}
	p.before = p.before[:0]
	for _, slot := range byPriority {
		p.before = append(p.before, slot)
	}
	sort.Slice(p.before, func(i, j int) bool { return p.before[i].Priority < p.before[j].Priority })
	snapshot := participantSnapshot{Slots: make([]snapshotSlot, 0, len(p.before))}
	for _, slot := range p.before {
		entry := snapshotSlot{Slot: slot}
		for _, rule := range rules {
			if rule.Priority == slot.Priority {
				if !ownedRule(rule, slot) {
					return nil, fmt.Errorf("routing priority %d conflicts with an external rule", slot.Priority)
				}
				entry.Rule = true
			}
		}
		output, err := p.runner.Run(ctx, "ip", "-j", "route", "show", "table", strconv.Itoa(slot.Table))
		if err != nil {
			return nil, err
		}
		if len(output) > 0 {
			if err := json.Unmarshal(output, &entry.Routes); err != nil {
				return nil, fmt.Errorf("decode routing table %d: %w", slot.Table, err)
			}
		}
		if slot.IfName == "" {
			for _, route := range entry.Routes {
				if route.Device != "" {
					slot.IfName = route.Device
					entry.Slot.IfName = route.Device
					break
				}
			}
		}
		for _, route := range entry.Routes {
			if route.Device != "" && route.Device != slot.IfName {
				return nil, fmt.Errorf("routing table %d is used by an external route", slot.Table)
			}
		}
		snapshot.Slots = append(snapshot.Slots, entry)
	}
	return json.Marshal(snapshot)
}

func (p *Participant) Apply(ctx context.Context) error {
	for _, slot := range p.before {
		if err := p.deleteRule(ctx, slot); err != nil {
			return err
		}
		if _, err := p.runner.Run(ctx, "ip", "route", "flush", "table", strconv.Itoa(slot.Table)); err != nil {
			return err
		}
	}
	for _, slot := range p.slots {
		args := []string{"route", "add", "default"}
		if !slot.PointToPoint {
			gateway, err := p.defaultGateway(ctx, slot.IfName)
			if err != nil {
				return fmt.Errorf("resolve gateway for uplink %s: %w", slot.UplinkID, err)
			}
			args = append(args, "via", gateway)
		}
		args = append(args, "dev", slot.IfName, "table", strconv.Itoa(slot.Table), "protocol", routeProtocol)
		if _, err := p.runner.Run(ctx, "ip", args...); err != nil {
			return err
		}
		if _, err := p.runner.Run(ctx, "ip", "rule", "add", "priority", strconv.Itoa(slot.Priority), "fwmark", fmt.Sprintf("0x%x", slot.Mark), "lookup", strconv.Itoa(slot.Table), "protocol", routeProtocol); err != nil {
			return err
		}
	}
	return nil
}

func (p *Participant) Health(ctx context.Context) error {
	rules, err := p.rules(ctx)
	if err != nil {
		return err
	}
	for _, slot := range p.slots {
		found := false
		for _, rule := range rules {
			if ownedRule(rule, slot) {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("managed routing rule for uplink %s is absent", slot.UplinkID)
		}
		output, err := p.runner.Run(ctx, "ip", "-j", "route", "show", "table", strconv.Itoa(slot.Table), "default")
		if err != nil || !strings.Contains(string(output), slot.IfName) {
			return fmt.Errorf("managed routing table for uplink %s has no default route", slot.UplinkID)
		}
	}
	return nil
}

func (p *Participant) Restore(ctx context.Context, raw json.RawMessage) error {
	var snapshot participantSnapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return err
	}
	var result []error
	if rules, err := p.rules(ctx); err != nil {
		result = append(result, err)
	} else {
		for _, rule := range rules {
			if current, ok := managedSlot(rule); ok {
				result = append(result, p.deleteRule(ctx, current))
				_, flushErr := p.runner.Run(ctx, "ip", "route", "flush", "table", strconv.Itoa(current.Table))
				result = append(result, flushErr)
			}
		}
	}
	for _, entry := range snapshot.Slots {
		_, err := p.runner.Run(ctx, "ip", "route", "flush", "table", strconv.Itoa(entry.Slot.Table))
		result = append(result, err)
		for _, route := range entry.Routes {
			args := []string{"route", "add"}
			if route.Destination == "" {
				route.Destination = "default"
			}
			args = append(args, route.Destination)
			if route.Gateway != "" {
				args = append(args, "via", route.Gateway)
			}
			if route.Device != "" {
				args = append(args, "dev", route.Device)
			}
			args = append(args, "table", strconv.Itoa(entry.Slot.Table))
			_, err = p.runner.Run(ctx, "ip", args...)
			result = append(result, err)
		}
		if entry.Rule {
			_, err = p.runner.Run(ctx, "ip", "rule", "add", "priority", strconv.Itoa(entry.Slot.Priority), "fwmark", fmt.Sprintf("0x%x", entry.Slot.Mark), "lookup", strconv.Itoa(entry.Slot.Table), "protocol", routeProtocol)
			result = append(result, err)
		}
	}
	return errors.Join(result...)
}

func (p *Participant) rules(ctx context.Context) ([]ruleDocument, error) {
	output, err := p.runner.Run(ctx, "ip", "-j", "rule", "show")
	if err != nil {
		return nil, err
	}
	var rules []ruleDocument
	if err := json.Unmarshal(output, &rules); err != nil {
		return nil, err
	}
	return rules, nil
}

func (p *Participant) defaultGateway(ctx context.Context, ifname string) (string, error) {
	output, err := p.runner.Run(ctx, "ip", "-j", "route", "show", "default", "dev", ifname)
	if err != nil {
		return "", err
	}
	var routes []routeDocument
	if err := json.Unmarshal(output, &routes); err != nil {
		return "", err
	}
	for _, route := range routes {
		if route.Gateway != "" {
			return route.Gateway, nil
		}
	}
	return "", fmt.Errorf("no default gateway is installed on %s", ifname)
}
func (p *Participant) deleteRule(ctx context.Context, slot Slot) error {
	_, err := p.runner.Run(ctx, "ip", "rule", "del", "priority", strconv.Itoa(slot.Priority), "protocol", routeProtocol)
	if err != nil && !strings.Contains(strings.ToLower(err.Error()), "no such") {
		return err
	}
	return nil
}
func ownedRule(rule ruleDocument, slot Slot) bool {
	managed, ok := managedSlot(rule)
	return ok && managed.Priority == slot.Priority && managed.Table == slot.Table && managed.Mark == slot.Mark
}

func managedSlot(rule ruleDocument) (Slot, bool) {
	if fmt.Sprint(rule.Protocol) != routeProtocol {
		return Slot{}, false
	}
	table, err := strconv.Atoi(fmt.Sprint(rule.Table))
	if err != nil {
		return Slot{}, false
	}
	markValue := strings.Split(rule.FWMark, "/")[0]
	mark, err := strconv.ParseInt(markValue, 0, 32)
	if err != nil {
		return Slot{}, false
	}
	slot := table - 10000
	if slot < 0 || slot >= 10000 || rule.Priority != 11000+slot || int(mark) != 0x10000+slot {
		return Slot{}, false
	}
	return Slot{Mark: int(mark), Table: table, Priority: rule.Priority}, true
}
