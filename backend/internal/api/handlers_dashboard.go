package api

import (
	"context"
	"net/http"
	"time"
)

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	user, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "A bearer access token is required.")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	payload, err := s.store.Dashboard(ctx, user.ID)
	if err != nil {
		s.log.Error("dashboard query failed", "error", err, "user_id", user.ID)
		writeError(w, r, http.StatusServiceUnavailable, "DASHBOARD_UNAVAILABLE",
			"Dashboard data could not be loaded right now.")
		return
	}
	writeJSON(w, http.StatusOK, payload)
}
