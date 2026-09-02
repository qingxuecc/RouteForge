package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"routeforge/internal/domain"
	"routeforge/internal/planner"
	"routeforge/internal/service"
	"routeforge/internal/store"
)

type interfaceApplication interface {
	List(httpContext) (domain.ConfigSnapshot, []domain.InterfaceView, error)
	Manage(httpContext, int64, string, domain.InterfaceConfigRequest) (int64, domain.ManagedInterface, error)
	Unmanage(httpContext, int64, string) (int64, error)
}

type networkApplication interface {
	Get(httpContext) (domain.ConfigSnapshot, error)
	Save(httpContext, int64, domain.NetworkSettings) (int64, error)
	Validate(httpContext) (planner.Result, error)
}

type changeSetApplication interface {
	Create(httpContext, int64) (domain.ChangeSet, error)
	Get(httpContext, string) (domain.ChangeSet, error)
	Active(httpContext) (*domain.ChangeSet, error)
}

// httpContext keeps the handler contract easy to replace in tests while still
// being exactly context.Context at runtime.
type httpContext = context.Context

type Server struct {
	interfaces interfaceApplication
	network    networkApplication
	changesets changeSetApplication
	logger     *slog.Logger
}

func NewServer(interfaces interfaceApplication, network networkApplication, changesets changeSetApplication, logger *slog.Logger) *Server {
	return &Server{interfaces: interfaces, network: network, changesets: changesets, logger: logger}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/status", s.status)
	mux.HandleFunc("GET /api/v1/config", s.config)
	mux.HandleFunc("GET /api/v1/interfaces", s.listInterfaces)
	mux.HandleFunc("POST /api/v1/interfaces/{observedID}/manage", s.manageInterface)
	mux.HandleFunc("POST /api/v1/interfaces/{id}/unmanage", s.unmanageInterface)
	mux.HandleFunc("GET /api/v1/network/settings", s.getNetworkSettings)
	mux.HandleFunc("PUT /api/v1/network/settings", s.saveNetworkSettings)
	mux.HandleFunc("POST /api/v1/changesets/validate", s.validateChangeSet)
	mux.HandleFunc("POST /api/v1/changesets", s.createChangeSet)
	mux.HandleFunc("GET /api/v1/changesets/{id}", s.getChangeSet)
	return s.withJSON(s.withRequestLog(mux))
}

func (s *Server) createChangeSet(w http.ResponseWriter, r *http.Request) {
	expected, ok := ifMatch(w, r)
	if !ok {
		return
	}
	item, err := s.changesets.Create(r.Context(), expected)
	if err != nil {
		if errors.Is(err, service.ErrPlanInvalid) {
			writeError(w, http.StatusUnprocessableEntity, "plan_invalid", "validate and correct the configuration before creating a changeset")
			return
		}
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) getChangeSet(w http.ResponseWriter, r *http.Request) {
	item, err := s.changesets.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) getNetworkSettings(w http.ResponseWriter, r *http.Request) {
	config, err := s.network.Get(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "config_unavailable", err.Error())
		return
	}
	w.Header().Set("ETag", strconv.FormatInt(config.Generation, 10))
	writeJSON(w, http.StatusOK, map[string]any{"generation": config.Generation, "lan": config.LAN, "dhcp": config.DHCP, "forwarding": config.Forwarding})
}

func (s *Server) saveNetworkSettings(w http.ResponseWriter, r *http.Request) {
	expected, ok := ifMatch(w, r)
	if !ok {
		return
	}
	var settings domain.NetworkSettings
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&settings); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return
	}
	generation, err := s.network.Save(r.Context(), expected, settings)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	w.Header().Set("ETag", strconv.FormatInt(generation, 10))
	writeJSON(w, http.StatusOK, map[string]any{"generation": generation})
}

func (s *Server) validateChangeSet(w http.ResponseWriter, r *http.Request) {
	result, err := s.network.Validate(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "validation_unavailable", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	snapshot, views, err := s.interfaces.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "discovery_failed", err.Error())
		return
	}
	missing := 0
	for _, view := range views {
		if view.BindingState == "missing" {
			missing++
		}
	}
	active, err := s.changesets.Active(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "changeset_unavailable", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": health(missing), "generation": snapshot.Generation, "interfaces": len(views), "missingBindings": missing, "activeChangeSet": active})
}

func (s *Server) config(w http.ResponseWriter, r *http.Request) {
	snapshot, _, err := s.interfaces.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "config_unavailable", err.Error())
		return
	}
	w.Header().Set("ETag", strconv.FormatInt(snapshot.Generation, 10))
	writeJSON(w, http.StatusOK, snapshot)
}

func (s *Server) listInterfaces(w http.ResponseWriter, r *http.Request) {
	snapshot, views, err := s.interfaces.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "discovery_failed", err.Error())
		return
	}
	w.Header().Set("ETag", strconv.FormatInt(snapshot.Generation, 10))
	writeJSON(w, http.StatusOK, map[string]any{"generation": snapshot.Generation, "items": views})
}

func (s *Server) manageInterface(w http.ResponseWriter, r *http.Request) {
	expected, ok := ifMatch(w, r)
	if !ok {
		return
	}
	var request domain.InterfaceConfigRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return
	}
	generation, item, err := s.interfaces.Manage(r.Context(), expected, r.PathValue("observedID"), request)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	w.Header().Set("ETag", strconv.FormatInt(generation, 10))
	writeJSON(w, http.StatusAccepted, map[string]any{"generation": generation, "interface": item})
}

func (s *Server) unmanageInterface(w http.ResponseWriter, r *http.Request) {
	expected, ok := ifMatch(w, r)
	if !ok {
		return
	}
	generation, err := s.interfaces.Unmanage(r.Context(), expected, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	w.Header().Set("ETag", strconv.FormatInt(generation, 10))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrGenerationConflict):
		writeError(w, http.StatusConflict, "generation_conflict", "the configuration was modified; refresh before trying again")
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "the requested interface was not found")
	default:
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", err.Error())
	}
}

func ifMatch(w http.ResponseWriter, r *http.Request) (int64, bool) {
	value := strings.Trim(r.Header.Get("If-Match"), `"`)
	generation, err := strconv.ParseInt(value, 10, 64)
	if err != nil || generation < 0 {
		writeError(w, http.StatusPreconditionRequired, "if_match_required", "a non-negative If-Match generation is required")
		return 0, false
	}
	return generation, true
}

func health(missing int) string {
	if missing > 0 {
		return "degraded"
	}
	return "healthy"
}
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"code": code, "message": message})
}

func (s *Server) withJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}
func (s *Server) withRequestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		s.logger.Debug("request", "method", r.Method, "path", r.URL.Path, "duration", time.Since(start))
	})
}
