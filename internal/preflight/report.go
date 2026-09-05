// Package preflight performs advisory, read-only deployment checks. It never
// acquires the database lock, writes configuration, or changes a service.
package preflight

type Level string

const (
	Pass    Level = "pass"
	Warning Level = "warning"
	Blocked Level = "blocked"
)

type Check struct {
	ID      string `json:"id"`
	Level   Level  `json:"level"`
	Message string `json:"message"`
}

type Report struct {
	Checks  []Check `json:"checks"`
	Blocked bool    `json:"blocked"`
}

func (r *Report) add(id string, level Level, message string) {
	r.Checks = append(r.Checks, Check{ID: id, Level: level, Message: message})
	r.Blocked = r.Blocked || level == Blocked
}
