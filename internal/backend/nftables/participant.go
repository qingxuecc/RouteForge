package nftables

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"routeforge/internal/backend/command"
)

const participantName = "nftables"

var ownedTables = []tableRef{
	{Family: "inet", Name: "routeforge_filter"},
	{Family: "ip", Name: "routeforge_nat"},
	{Family: "inet", Name: "routeforge_policy"},
}

type Participant struct {
	runner  command.Runner
	applier Applier
	rules   string
}

type participantSnapshot struct {
	Tables []tableSnapshot `json:"tables"`
}

type tableSnapshot struct {
	Family string `json:"family"`
	Name   string `json:"name"`
	Rules  string `json:"rules"`
}

type tableRef struct {
	Family string
	Name   string
}

type nftDocument struct {
	Objects []nftObject `json:"nftables"`
}

type nftObject struct {
	Table *struct {
		Family string `json:"family"`
		Name   string `json:"name"`
	} `json:"table,omitempty"`
}

func NewParticipant(runner command.Runner, temporaryDirectory, rules string) *Participant {
	return &Participant{runner: runner, applier: NewApplier(runner, temporaryDirectory), rules: rules}
}

func (p *Participant) Name() string { return participantName }

func (p *Participant) Snapshot(ctx context.Context) (json.RawMessage, error) {
	present, err := p.listOwnedTables(ctx)
	if err != nil {
		return nil, err
	}
	snapshot := participantSnapshot{Tables: make([]tableSnapshot, 0, len(present))}
	for _, table := range ownedTables {
		if !present[table] {
			continue
		}
		output, err := p.runner.Run(ctx, "nft", "list", "table", table.Family, table.Name)
		if err != nil {
			return nil, fmt.Errorf("snapshot table %s %s: %w", table.Family, table.Name, err)
		}
		snapshot.Tables = append(snapshot.Tables, tableSnapshot{Family: table.Family, Name: table.Name, Rules: string(output)})
	}
	return json.Marshal(snapshot)
}

func (p *Participant) Apply(ctx context.Context) error {
	return p.applier.Apply(ctx, p.rules)
}

func (p *Participant) Health(ctx context.Context) error {
	present, err := p.listOwnedTables(ctx)
	if err != nil {
		return err
	}
	for _, table := range ownedTables {
		if !present[table] {
			return fmt.Errorf("required table %s %s is missing", table.Family, table.Name)
		}
	}
	return nil
}

func (p *Participant) Restore(ctx context.Context, raw json.RawMessage) error {
	var snapshot participantSnapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return fmt.Errorf("decode nftables snapshot: %w", err)
	}
	seen := make(map[tableRef]bool, len(snapshot.Tables))
	var scripts []string
	for _, table := range snapshot.Tables {
		key := tableRef{Family: table.Family, Name: table.Name}
		if !isOwnedTable(key) || seen[key] {
			return fmt.Errorf("snapshot contains unexpected or duplicate table %s %s", table.Family, table.Name)
		}
		if err := validateTableRules(key, table.Rules); err != nil {
			return fmt.Errorf("validate snapshot table %s %s: %w", table.Family, table.Name, err)
		}
		seen[key] = true
		scripts = append(scripts, strings.TrimSpace(table.Rules))
	}
	rules := strings.Join(scripts, "\n")
	if rules != "" {
		rules += "\n"
	}
	return p.applier.Apply(ctx, rules)
}

func (p *Participant) listOwnedTables(ctx context.Context) (map[tableRef]bool, error) {
	output, err := p.runner.Run(ctx, "nft", "-j", "list", "tables")
	if err != nil {
		return nil, err
	}
	var document nftDocument
	if err := json.Unmarshal(output, &document); err != nil {
		return nil, fmt.Errorf("decode nftables table list: %w", err)
	}
	result := make(map[tableRef]bool, len(ownedTables))
	for _, object := range document.Objects {
		if object.Table == nil {
			continue
		}
		table := tableRef{Family: object.Table.Family, Name: object.Table.Name}
		if isOwnedTable(table) {
			result[table] = true
		}
	}
	return result, nil
}

func isOwnedTable(candidate tableRef) bool {
	for _, table := range ownedTables {
		if candidate == table {
			return true
		}
	}
	return false
}
