package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/cloudforge/cloudforge/backend/internal/auth"
	"github.com/cloudforge/cloudforge/backend/internal/config"
)

func newTestServer(t *testing.T, rateLimit int) (*Server, *miniredis.Miniredis) {
	t.Helper()
	redisServer := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: redisServer.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })

	cfg := config.Config{
		Env:             "test",
		CORSOrigins:     []string{"http://localhost:5173"},
		RateLimitPerMin: rateLimit,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	tokens := auth.NewTokenManager("0123456789abcdef0123456789abcdef", "cloudforge-test", time.Hour)
	return New(cfg, logger, nil, redisClient, nil, tokens), redisServer
}

func TestHealthAndSystemInfo(t *testing.T) {
	server, _ := newTestServer(t, 10)
	handler := server.Handler()

	for _, path := range []string{"/healthz", "/api/v1/system/info"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s status = %d, body = %s", path, recorder.Code, recorder.Body.String())
		}
		if contentType := recorder.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
			t.Fatalf("%s content type = %q", path, contentType)
		}
	}
}

func TestUnknownRouteReturnsStructuredError(t *testing.T) {
	server, _ := newTestServer(t, 10)
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/nope", nil))

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d", recorder.Code)
	}
	var body errorEnvelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if body.Error.Code != "NOT_FOUND" || body.Error.RequestID == "" {
		t.Fatalf("unexpected error body: %+v", body.Error)
	}
}

func TestCORSAllowsConfiguredOriginAndRejectsOthers(t *testing.T) {
	server, _ := newTestServer(t, 10)
	handler := server.Handler()

	allowed := httptest.NewRequest(http.MethodOptions, "/api/v1/auth/login", nil)
	allowed.Header.Set("Origin", "http://localhost:5173")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, allowed)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("allowed preflight status = %d", recorder.Code)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("allow origin = %q", got)
	}

	denied := httptest.NewRequest(http.MethodOptions, "/api/v1/auth/login", nil)
	denied.Header.Set("Origin", "https://evil.example")
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, denied)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("denied preflight status = %d", recorder.Code)
	}
}

func TestProtectedRouteRequiresBearerToken(t *testing.T) {
	server, _ := newTestServer(t, 10)
	handler := server.Handler()

	cases := []struct {
		name   string
		header string
	}{
		{"missing", ""},
		{"wrong scheme", "Basic abc"},
		{"garbage token", "Bearer not-a-jwt"},
	}
	for _, tc := range cases {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard", nil)
		if tc.header != "" {
			request.Header.Set("Authorization", tc.header)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("%s: status = %d, body = %s", tc.name, recorder.Code, recorder.Body.String())
		}
	}
}

func TestRateLimitRejectsBurst(t *testing.T) {
	server, _ := newTestServer(t, 1)
	handler := server.Handler()

	first := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader("{}"))
	first.Header.Set("Content-Type", "application/json")
	first.RemoteAddr = "192.0.2.10:1234"
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, first)
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("first status = %d, body = %s", recorder.Code, recorder.Body.String())
	}

	second := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader("{}"))
	second.Header.Set("Content-Type", "application/json")
	second.RemoteAddr = "192.0.2.10:1234"
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, second)
	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("second status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if recorder.Header().Get("Retry-After") == "" {
		t.Fatal("missing Retry-After header")
	}
}
