package service

import (
	"encoding/json"
	"fmt"

	"routeforge/internal/domain"
	"routeforge/internal/planner"
)

func frozenConfig(item domain.ChangeSet) (domain.ConfigSnapshot, error) {
	var config domain.ConfigSnapshot
	if err := json.Unmarshal(item.Config, &config); err != nil {
		return domain.ConfigSnapshot{}, fmt.Errorf("decode frozen configuration: %w", err)
	}
	return config, nil
}

func validateFrozenPlan(item domain.ChangeSet) error {
	var result planner.Result
	if err := json.Unmarshal(item.Plan, &result); err != nil {
		return fmt.Errorf("decode frozen plan: %w", err)
	}
	if !result.Valid {
		return ErrPlanInvalid
	}
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Severity == planner.SeverityWarning && !item.WarningsAcknowledged {
			return ErrWarningsNotAcknowledged
		}
	}
	return nil
}
