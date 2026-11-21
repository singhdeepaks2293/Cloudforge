package api

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	cloudforgev1 "github.com/cloudforge/cloudforge/backend/internal/gen/cloudforge/v1"
)

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":     "ok",
		"service":    "cloudforge-api",
		"version":    Version,
		"checked_at": time.Now().UTC(),
	})
}

type componentHealth struct {
	Status    string `json:"status"`
	LatencyMS int64  `json:"latency_ms"`
	Error     string `json:"error,omitempty"`
}

func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	components := map[string]componentHealth{}

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	start := time.Now()
	dbErr := s.store.Pool().Ping(ctx)
	components["postgres"] = componentHealth{
		Status:    statusWord(dbErr),
		LatencyMS: time.Since(start).Milliseconds(),
		Error:     errorText(dbErr),
	}

	start = time.Now()
	redisErr := s.redis.Ping(ctx).Err()
	components["redis"] = componentHealth{
		Status:    statusWord(redisErr),
		LatencyMS: time.Since(start).Milliseconds(),
		Error:     errorText(redisErr),
	}

	engineCtx, engineCancel := context.WithTimeout(r.Context(), 2*time.Second)
	start = time.Now()
	engineErr := s.engine.Health(engineCtx, middleware.GetReqID(r.Context()))
	engineCancel()
	if engineErr != nil {
		s.metrics.engineUp.Set(0)
	} else {
		s.metrics.engineUp.Set(1)
	}
	components["engine"] = componentHealth{
		Status:    statusWord(engineErr),
		LatencyMS: time.Since(start).Milliseconds(),
		Error:     errorText(engineErr),
	}

	status := "ready"
	code := http.StatusOK
	if dbErr != nil || redisErr != nil {
		status = "not_ready"
		code = http.StatusServiceUnavailable
	}
	writeJSON(w, code, map[string]any{
		"status":     status,
		"components": components,
		"checked_at": time.Now().UTC(),
	})
}

func (s *Server) systemInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"name":           "CloudForge",
		"version":        Version,
		"environment":    s.cfg.Env,
		"milestone":      1,
		"started_at":     s.startedAt,
		"uptime_seconds": int64(time.Since(s.startedAt).Seconds()),
	})
}

type engineCapability struct {
	Name        string   `json:"name"`
	Fidelity    string   `json:"fidelity"`
	Supported   bool     `json:"supported"`
	Limitations []string `json:"limitations"`
}

type engineInfoResponse struct {
	Available        bool               `json:"available"`
	Version          string             `json:"version,omitempty"`
	BuildCommit      string             `json:"build_commit,omitempty"`
	KernelRelease    string             `json:"kernel_release,omitempty"`
	Privileged       bool               `json:"privileged"`
	NetAdmin         bool               `json:"net_admin"`
	ActiveLabs       int                `json:"active_labs"`
	ManagedResources int                `json:"managed_resources"`
	Capabilities     []engineCapability `json:"capabilities"`
	CheckedAt        time.Time          `json:"checked_at"`
	Error            string             `json:"error,omitempty"`
}

func (s *Server) engineInfo(w http.ResponseWriter, r *http.Request) {
	requestID := middleware.GetReqID(r.Context())
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	if err := s.engine.Health(ctx, requestID); err != nil {
		s.metrics.engineUp.Set(0)
		writeJSON(w, http.StatusOK, engineInfoResponse{
			Available:    false,
			Capabilities: []engineCapability{},
			CheckedAt:    time.Now().UTC(),
			Error:        "The infrastructure engine did not answer its health check.",
		})
		return
	}
	s.metrics.engineUp.Set(1)

	info, err := s.engine.Info(ctx, requestID)
	if err != nil {
		s.log.Error("engine info failed", "error", err, "request_id", requestID)
		writeError(w, r, http.StatusBadGateway, "ENGINE_ERROR",
			"The infrastructure engine could not report its identity.")
		return
	}

	response := engineInfoResponse{
		Available:        true,
		Version:          info.GetVersion(),
		BuildCommit:      info.GetBuildCommit(),
		KernelRelease:    info.GetKernelRelease(),
		Privileged:       info.GetPrivileged(),
		NetAdmin:         info.GetNetAdmin(),
		ActiveLabs:       int(info.GetActiveLabs()),
		ManagedResources: int(info.GetManagedResources()),
		Capabilities:     make([]engineCapability, 0, len(info.GetCapabilities())),
		CheckedAt:        time.Now().UTC(),
	}
	for _, capability := range info.GetCapabilities() {
		response.Capabilities = append(response.Capabilities, engineCapability{
			Name:        capability.GetName(),
			Fidelity:    fidelityName(capability.GetFidelity()),
			Supported:   capability.GetSupported(),
			Limitations: capability.GetLimitations(),
		})
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) providers(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	capabilities, err := s.store.ListProviders(ctx)
	if err != nil {
		s.log.Error("list providers failed", "error", err)
		writeError(w, r, http.StatusServiceUnavailable, "DATABASE_UNAVAILABLE",
			"Provider capabilities could not be loaded.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"providers": capabilities})
}

func fidelityName(fidelity cloudforgev1.Fidelity) string {
	switch fidelity {
	case cloudforgev1.Fidelity_FIDELITY_REAL:
		return "REAL"
	case cloudforgev1.Fidelity_FIDELITY_API_EMULATED:
		return "API_EMULATED"
	case cloudforgev1.Fidelity_FIDELITY_SIMULATED:
		return "SIMULATED"
	case cloudforgev1.Fidelity_FIDELITY_PARTIAL:
		return "PARTIAL"
	case cloudforgev1.Fidelity_FIDELITY_UNSUPPORTED:
		return "UNSUPPORTED"
	default:
		return "UNSPECIFIED"
	}
}

func statusWord(err error) string {
	if err != nil {
		return "unavailable"
	}
	return "ok"
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
