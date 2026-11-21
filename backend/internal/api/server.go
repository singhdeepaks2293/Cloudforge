package api

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
	"log/slog"

	"github.com/cloudforge/cloudforge/backend/internal/auth"
	"github.com/cloudforge/cloudforge/backend/internal/config"
	"github.com/cloudforge/cloudforge/backend/internal/engineclient"
	"github.com/cloudforge/cloudforge/backend/internal/store"
)

// Version is the control plane release identifier.
const Version = "0.1.0"

// Server wires configuration, storage, cache, engine and HTTP handlers.
type Server struct {
	cfg       config.Config
	log       *slog.Logger
	store     *store.Store
	redis     *redis.Client
	engine    *engineclient.Client
	tokens    *auth.TokenManager
	metrics   *Metrics
	startedAt time.Time
	cors      map[string]struct{}
}

func New(
	cfg config.Config,
	log *slog.Logger,
	dataStore *store.Store,
	redisClient *redis.Client,
	engine *engineclient.Client,
	tokens *auth.TokenManager,
) *Server {
	cors := make(map[string]struct{}, len(cfg.CORSOrigins))
	for _, origin := range cfg.CORSOrigins {
		cors[strings.TrimSuffix(origin, "/")] = struct{}{}
	}
	return &Server{
		cfg:       cfg,
		log:       log,
		store:     dataStore,
		redis:     redisClient,
		engine:    engine,
		tokens:    tokens,
		metrics:   newMetrics(),
		startedAt: time.Now().UTC(),
		cors:      cors,
	}
}

// Handler builds the complete HTTP route table.
func (s *Server) Handler() http.Handler {
	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	router.Use(middleware.RealIP)
	router.Use(s.requestLogger)
	router.Use(middleware.Recoverer)
	router.Use(middleware.Timeout(30 * time.Second))
	router.Use(s.corsMiddleware)
	router.Use(s.metrics.Middleware)

	router.Get("/healthz", s.health)
	router.Get("/readyz", s.ready)
	router.Handle("/metrics", promhttp.HandlerFor(s.metrics.registry, promhttp.HandlerOpts{}))
	router.Get("/api/v1/system/info", s.systemInfo)

	router.Route("/api/v1", func(router chi.Router) {
		router.Group(func(router chi.Router) {
			router.Use(s.rateLimit("auth", s.cfg.RateLimitPerMin))
			router.Post("/auth/register", s.register)
			router.Post("/auth/login", s.login)
		})

		router.Group(func(router chi.Router) {
			router.Use(s.authenticate)
			router.Get("/auth/me", s.me)
			router.Get("/dashboard", s.dashboard)
			router.Get("/system/engine", s.engineInfo)
			router.Get("/system/providers", s.providers)
			router.Post("/network/validate", s.validateNetwork)
		})
	})

	router.NotFound(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "The requested resource does not exist.")
	})
	router.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "That HTTP method is not supported for this route.")
	})
	return router
}

func (s *Server) requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		writer := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(writer, r)

		status := writer.status
		if status == 0 {
			status = http.StatusOK
		}
		level := slog.LevelInfo
		if status >= 500 {
			level = slog.LevelError
		} else if status >= 400 {
			level = slog.LevelWarn
		}
		if r.URL.Path == "/healthz" || r.URL.Path == "/metrics" {
			level = slog.LevelDebug
		}
		s.log.Log(r.Context(), level, "http request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", status,
			"bytes", writer.bytes,
			"duration_ms", time.Since(start).Milliseconds(),
			"request_id", middleware.GetReqID(r.Context()),
			"remote_addr", r.RemoteAddr,
		)
	})
}

func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimSuffix(r.Header.Get("Origin"), "/")
		w.Header().Add("Vary", "Origin")
		if origin != "" {
			if _, allowed := s.cors[origin]; allowed {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-Id")
				w.Header().Set("Access-Control-Max-Age", "600")
			} else if r.Method == http.MethodOptions {
				writeError(w, r, http.StatusForbidden, "CORS_ORIGIN_DENIED", "The request origin is not allowed.")
				return
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// rateLimit applies a fixed-window counter per client IP using Redis.
func (s *Server) rateLimit(scope string, limit int) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			clientIP := remoteIP(r)
			window := time.Now().Unix() / 60
			key := fmt.Sprintf("cloudforge:ratelimit:%s:%s:%d", scope, clientIP, window)

			ctx, cancel := context.WithTimeout(r.Context(), 1500*time.Millisecond)
			defer cancel()

			count, err := s.redis.Incr(ctx, key).Result()
			if err == nil && count == 1 {
				s.redis.Expire(ctx, key, 70*time.Second)
			}
			if err != nil {
				s.log.Error("rate limiter unavailable", "error", err)
				writeError(w, r, http.StatusServiceUnavailable, "RATE_LIMITER_UNAVAILABLE",
					"Request throttling is temporarily unavailable; try again shortly.")
				return
			}
			if count > int64(limit) {
				w.Header().Set("Retry-After", strconv.Itoa(60-int(time.Now().Unix()%60)))
				writeError(w, r, http.StatusTooManyRequests, "RATE_LIMITED",
					"Too many authentication attempts; wait a minute and try again.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

type contextKey string

const authUserKey contextKey = "cloudforge.auth.user"

type authUser struct {
	ID          uuid.UUID
	Email       string
	DisplayName string
	Roles       []string
	CreatedAt   time.Time
}

func userFromContext(ctx context.Context) (authUser, bool) {
	user, ok := ctx.Value(authUserKey).(authUser)
	return user, ok
}

// authenticate validates the bearer token and re-checks account status.
func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		parts := strings.Fields(header)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			w.Header().Set("WWW-Authenticate", `Bearer realm="cloudforge"`)
			writeError(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "A bearer access token is required.")
			return
		}

		claims, err := s.tokens.Parse(parts[1])
		if err != nil {
			w.Header().Set("WWW-Authenticate", `Bearer realm="cloudforge", error="invalid_token"`)
			writeError(w, r, http.StatusUnauthorized, "INVALID_TOKEN", "The access token is invalid or expired.")
			return
		}

		userID, err := uuid.Parse(claims.Subject)
		if err != nil {
			writeError(w, r, http.StatusUnauthorized, "INVALID_TOKEN", "The access token subject is invalid.")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		record, err := s.store.UserByID(ctx, userID)
		if err != nil {
			if err == store.ErrNotFound {
				writeError(w, r, http.StatusUnauthorized, "INVALID_TOKEN", "The account no longer exists.")
				return
			}
			s.log.Error("load authenticated user", "error", err)
			writeError(w, r, http.StatusServiceUnavailable, "DATABASE_UNAVAILABLE", "The account could not be verified.")
			return
		}
		if record.Status != "active" {
			writeError(w, r, http.StatusForbidden, "ACCOUNT_DISABLED", "This account is not active.")
			return
		}

		ctx = context.WithValue(r.Context(), authUserKey, authUser{
			ID:          record.ID,
			Email:       record.Email,
			DisplayName: record.DisplayName,
			Roles:       record.Roles,
			CreatedAt:   record.CreatedAt,
		})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
