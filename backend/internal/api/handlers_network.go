package api

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/cloudforge/cloudforge/backend/internal/engineclient"
)

const maxValidationItems = 50

func (s *Server) validateNetwork(w http.ResponseWriter, r *http.Request) {
	user, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "A bearer access token is required.")
		return
	}

	var request struct {
		LabID    string                     `json:"lab_id"`
		Networks []engineclient.NetworkSpec `json:"networks"`
		Subnets  []engineclient.SubnetSpec  `json:"subnets"`
	}
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, r, http.StatusBadRequest, "INVALID_JSON", "The request body is not valid JSON for this endpoint.")
		return
	}
	if len(request.Networks) == 0 && len(request.Subnets) == 0 {
		writeError(w, r, http.StatusUnprocessableEntity, "EMPTY_TOPOLOGY",
			"Provide at least one network or subnet to validate.")
		return
	}
	if len(request.Networks)+len(request.Subnets) > maxValidationItems {
		writeError(w, r, http.StatusUnprocessableEntity, "TOPOLOGY_TOO_LARGE",
			"A validation request may contain at most 50 networks and subnets.")
		return
	}

	requestID := middleware.GetReqID(r.Context())
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	result, err := s.engine.ValidateNetwork(ctx, user.ID.String(), request.LabID, requestID,
		request.Networks, request.Subnets)
	if err != nil {
		s.log.Error("engine validation failed", "error", err, "request_id", requestID)
		writeError(w, r, http.StatusServiceUnavailable, "ENGINE_UNAVAILABLE",
			"The infrastructure engine is unavailable; validation was not performed.")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"valid":      result.Valid,
		"issues":     result.Issues,
		"request_id": requestID,
	})
}
