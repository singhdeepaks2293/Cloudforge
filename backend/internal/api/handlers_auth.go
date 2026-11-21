package api

import (
	"context"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"github.com/cloudforge/cloudforge/backend/internal/auth"
	"github.com/cloudforge/cloudforge/backend/internal/store"
)

type userResponse struct {
	ID          uuid.UUID `json:"id"`
	Email       string    `json:"email"`
	DisplayName string    `json:"display_name"`
	Roles       []string  `json:"roles"`
	CreatedAt   time.Time `json:"created_at"`
}

type tokenResponse struct {
	Token     string       `json:"token"`
	TokenType string       `json:"token_type"`
	ExpiresAt time.Time    `json:"expires_at"`
	User      userResponse `json:"user"`
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Email       string `json:"email"`
		DisplayName string `json:"display_name"`
		Password    string `json:"password"`
	}
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, r, http.StatusBadRequest, "INVALID_JSON", "The request body is not valid JSON for this endpoint.")
		return
	}

	email := strings.ToLower(strings.TrimSpace(request.Email))
	displayName := strings.TrimSpace(request.DisplayName)

	if !validEmail(email) {
		writeError(w, r, http.StatusUnprocessableEntity, "INVALID_EMAIL", "Enter a valid email address.")
		return
	}
	if len(displayName) < 2 || len(displayName) > 80 {
		writeError(w, r, http.StatusUnprocessableEntity, "INVALID_DISPLAY_NAME",
			"Display name must be between 2 and 80 characters.")
		return
	}
	if len(request.Password) < 12 || len(request.Password) > 1024 {
		writeError(w, r, http.StatusUnprocessableEntity, "WEAK_PASSWORD",
			"Password must be at least 12 characters.")
		return
	}

	hash, err := auth.HashPassword(request.Password)
	if err != nil {
		s.log.Error("hash password failed", "error", err)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "The account could not be created.")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	user, err := s.store.CreateUser(ctx, email, displayName, hash, "student")
	if err != nil {
		if errors.Is(err, store.ErrEmailExists) {
			writeError(w, r, http.StatusConflict, "EMAIL_TAKEN", "An account with that email already exists.")
			return
		}
		s.log.Error("create user failed", "error", err)
		writeError(w, r, http.StatusServiceUnavailable, "DATABASE_UNAVAILABLE", "The account could not be created.")
		return
	}

	token, expiresAt, err := s.tokens.Issue(user.ID, user.Roles)
	if err != nil {
		s.log.Error("issue token failed", "error", err)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "The session could not be created.")
		return
	}

	s.audit(r, &user.ID, "auth.register", "user", user.ID.String(), map[string]any{"email": user.Email})

	writeJSON(w, http.StatusCreated, tokenResponse{
		Token:     token,
		TokenType: "Bearer",
		ExpiresAt: expiresAt,
		User: userResponse{
			ID:          user.ID,
			Email:       user.Email,
			DisplayName: user.DisplayName,
			Roles:       user.Roles,
			CreatedAt:   user.CreatedAt,
		},
	})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, r, http.StatusBadRequest, "INVALID_JSON", "The request body is not valid JSON for this endpoint.")
		return
	}

	email := strings.ToLower(strings.TrimSpace(request.Email))
	if email == "" || request.Password == "" {
		writeError(w, r, http.StatusUnprocessableEntity, "MISSING_CREDENTIALS", "Email and password are required.")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	user, err := s.store.UserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			auth.VerifyDummy(request.Password)
			s.audit(r, nil, "auth.login_failed", "user", "", map[string]any{"reason": "unknown_account"})
			writeError(w, r, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Email or password is incorrect.")
			return
		}
		s.log.Error("lookup user failed", "error", err)
		writeError(w, r, http.StatusServiceUnavailable, "DATABASE_UNAVAILABLE", "Sign-in is temporarily unavailable.")
		return
	}

	valid, err := auth.VerifyPassword(user.PasswordHash, request.Password)
	if err != nil {
		s.log.Error("verify password failed", "error", err, "user_id", user.ID)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Sign-in could not be completed.")
		return
	}
	if !valid {
		s.audit(r, &user.ID, "auth.login_failed", "user", user.ID.String(), map[string]any{"reason": "bad_password"})
		writeError(w, r, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Email or password is incorrect.")
		return
	}
	if user.Status != "active" {
		s.audit(r, &user.ID, "auth.login_failed", "user", user.ID.String(), map[string]any{"reason": "inactive"})
		writeError(w, r, http.StatusForbidden, "ACCOUNT_DISABLED", "This account is not active.")
		return
	}

	token, expiresAt, err := s.tokens.Issue(user.ID, user.Roles)
	if err != nil {
		s.log.Error("issue token failed", "error", err)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "The session could not be created.")
		return
	}

	s.audit(r, &user.ID, "auth.login", "user", user.ID.String(), nil)

	writeJSON(w, http.StatusOK, tokenResponse{
		Token:     token,
		TokenType: "Bearer",
		ExpiresAt: expiresAt,
		User: userResponse{
			ID:          user.ID,
			Email:       user.Email,
			DisplayName: user.DisplayName,
			Roles:       user.Roles,
			CreatedAt:   user.CreatedAt,
		},
	})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	user, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "A bearer access token is required.")
		return
	}
	writeJSON(w, http.StatusOK, userResponse{
		ID:          user.ID,
		Email:       user.Email,
		DisplayName: user.DisplayName,
		Roles:       user.Roles,
		CreatedAt:   user.CreatedAt,
	})
}

func (s *Server) audit(r *http.Request, actor *uuid.UUID, action, targetType, targetID string, metadata map[string]any) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Second)
	defer cancel()

	err := s.store.RecordAudit(ctx, store.AuditEntry{
		ActorID:    actor,
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		RequestID:  middleware.GetReqID(r.Context()),
		IP:         remoteIP(r),
		Metadata:   metadata,
	})
	if err != nil {
		s.log.Error("audit write failed", "error", err, "action", action)
	}
}

func validEmail(value string) bool {
	if len(value) == 0 || len(value) > 254 {
		return false
	}
	address, err := mail.ParseAddress(value)
	if err != nil {
		return false
	}
	return strings.EqualFold(address.Address, value) && strings.Contains(value, "@")
}
