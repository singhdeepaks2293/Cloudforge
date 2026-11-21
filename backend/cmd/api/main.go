package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/cloudforge/cloudforge/backend/internal/api"
	"github.com/cloudforge/cloudforge/backend/internal/auth"
	"github.com/cloudforge/cloudforge/backend/internal/config"
	"github.com/cloudforge/cloudforge/backend/internal/database"
	"github.com/cloudforge/cloudforge/backend/internal/engineclient"
	"github.com/cloudforge/cloudforge/backend/internal/logging"
	"github.com/cloudforge/cloudforge/backend/internal/store"
)

func main() {
	if err := run(); err != nil {
		slog.Error("cloudforge api exited", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}
	logger := logging.New(cfg.LogLevel, cfg.IsProduction())
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	startupCtx, cancelStartup := context.WithTimeout(ctx, 20*time.Second)
	defer cancelStartup()

	pool, err := database.Open(startupCtx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := database.Ping(startupCtx, pool); err != nil {
		return fmt.Errorf("connect to postgres: %w", err)
	}
	logger.Info("postgres connected")

	if cfg.AutoMigrate {
		if err := database.Migrate(startupCtx, pool); err != nil {
			return fmt.Errorf("apply migrations: %w", err)
		}
		logger.Info("database migrations applied")
	}

	dataStore := store.New(pool)
	if err := bootstrapAdmin(startupCtx, cfg, dataStore, logger); err != nil {
		return err
	}

	redisClient := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})
	defer func() { _ = redisClient.Close() }()

	if err := redisClient.Ping(startupCtx).Err(); err != nil {
		logger.Warn("redis is not reachable; readiness will report it and rate limiting will refuse requests", "error", err)
	} else {
		logger.Info("redis connected")
	}

	engine, err := engineclient.New(cfg.EngineAddr, cfg.EngineTimeout)
	if err != nil {
		return err
	}
	defer func() { _ = engine.Close() }()

	healthCtx, cancelHealth := context.WithTimeout(startupCtx, cfg.EngineTimeout)
	if err := engine.Health(healthCtx, "startup"); err != nil {
		logger.Warn("infrastructure engine is not available yet", "addr", cfg.EngineAddr, "error", err)
	} else {
		logger.Info("infrastructure engine connected", "addr", cfg.EngineAddr)
	}
	cancelHealth()

	tokens := auth.NewTokenManager(cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTTTL)
	server := api.New(cfg, logger, dataStore, redisClient, engine, tokens)

	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("cloudforge api listening", "addr", cfg.HTTPAddr, "environment", cfg.Env, "version", api.Version)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case err := <-serverErr:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancelShutdown()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	logger.Info("cloudforge api stopped")
	return nil
}

// bootstrapAdmin creates or elevates the configured administrator account.
// It never changes an existing account's password.
func bootstrapAdmin(ctx context.Context, cfg config.Config, dataStore *store.Store, logger *slog.Logger) error {
	email := strings.ToLower(strings.TrimSpace(cfg.BootstrapAdminEmail))
	password := cfg.BootstrapAdminPassword

	if email == "" && password == "" {
		return nil
	}
	if email == "" || password == "" {
		return errors.New("CF_BOOTSTRAP_ADMIN_EMAIL and CF_BOOTSTRAP_ADMIN_PASSWORD must be set together")
	}
	if len(password) < 12 {
		return errors.New("CF_BOOTSTRAP_ADMIN_PASSWORD must be at least 12 characters")
	}

	existing, err := dataStore.UserByEmail(ctx, email)
	if err == nil {
		if err := dataStore.GrantRole(ctx, existing.ID, "admin"); err != nil {
			return fmt.Errorf("grant bootstrap admin role: %w", err)
		}
		logger.Info("bootstrap admin already exists; ensured admin role", "email", email)
		return nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("look up bootstrap admin: %w", err)
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		return fmt.Errorf("hash bootstrap admin password: %w", err)
	}
	user, err := dataStore.CreateUser(ctx, email, "CloudForge Administrator", hash, "admin")
	if err != nil {
		return fmt.Errorf("create bootstrap admin: %w", err)
	}
	logger.Info("bootstrap admin created", "email", user.Email, "user_id", user.ID)
	return nil
}
