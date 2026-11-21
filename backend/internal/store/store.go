package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrEmailExists = errors.New("email is already registered")
	ErrNotFound    = errors.New("resource not found")
	ErrRoleMissing = errors.New("role does not exist")
)

// Store is the PostgreSQL repository for the control plane.
type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// Pool exposes the underlying pool for health checks.
func (s *Store) Pool() *pgxpool.Pool { return s.pool }

// User is an authenticated CloudForge account.
type User struct {
	ID           uuid.UUID `json:"id"`
	Email        string    `json:"email"`
	DisplayName  string    `json:"display_name"`
	Status       string    `json:"status"`
	PasswordHash string    `json:"-"`
	Roles        []string  `json:"roles"`
	CreatedAt    time.Time `json:"created_at"`
}

// CreateUser inserts a user and assigns one role atomically.
func (s *Store) CreateUser(ctx context.Context, email, displayName, passwordHash, role string) (User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return User{}, fmt.Errorf("begin create user: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	user := User{Roles: []string{role}}
	err = tx.QueryRow(ctx, `
		INSERT INTO users (email, display_name, password_hash)
		VALUES (lower($1), $2, $3)
		RETURNING id, email, display_name, status, password_hash, created_at`,
		email, displayName, passwordHash,
	).Scan(&user.ID, &user.Email, &user.DisplayName, &user.Status, &user.PasswordHash, &user.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return User{}, ErrEmailExists
		}
		return User{}, fmt.Errorf("insert user: %w", err)
	}

	result, err := tx.Exec(ctx, `
		INSERT INTO user_roles (user_id, role_id)
		SELECT $1, id FROM roles WHERE name = $2`, user.ID, role)
	if err != nil {
		return User{}, fmt.Errorf("assign role: %w", err)
	}
	if result.RowsAffected() == 0 {
		return User{}, ErrRoleMissing
	}

	if err := tx.Commit(ctx); err != nil {
		return User{}, fmt.Errorf("commit create user: %w", err)
	}
	return user, nil
}

const userSelect = `
	SELECT u.id, u.email, u.display_name, u.status, u.password_hash, u.created_at,
	       COALESCE(array_agg(r.name ORDER BY r.name) FILTER (WHERE r.name IS NOT NULL), '{}'::text[])
	FROM users u
	LEFT JOIN user_roles ur ON ur.user_id = u.id
	LEFT JOIN roles r ON r.id = ur.role_id
	WHERE %s
	GROUP BY u.id`

func (s *Store) scanUser(row pgx.Row) (User, error) {
	var user User
	err := row.Scan(&user.ID, &user.Email, &user.DisplayName, &user.Status,
		&user.PasswordHash, &user.CreatedAt, &user.Roles)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("scan user: %w", err)
	}
	return user, nil
}

// UserByEmail performs a case-insensitive lookup.
func (s *Store) UserByEmail(ctx context.Context, email string) (User, error) {
	query := fmt.Sprintf(userSelect, "lower(u.email) = lower($1)")
	return s.scanUser(s.pool.QueryRow(ctx, query, email))
}

// UserByID looks up a user by primary key.
func (s *Store) UserByID(ctx context.Context, id uuid.UUID) (User, error) {
	query := fmt.Sprintf(userSelect, "u.id = $1")
	return s.scanUser(s.pool.QueryRow(ctx, query, id))
}

// GrantRole assigns a role idempotently.
func (s *Store) GrantRole(ctx context.Context, userID uuid.UUID, role string) error {
	result, err := s.pool.Exec(ctx, `
		INSERT INTO user_roles (user_id, role_id)
		SELECT $1, id FROM roles WHERE name = $2
		ON CONFLICT (user_id, role_id) DO NOTHING`, userID, role)
	if err != nil {
		return fmt.Errorf("grant role: %w", err)
	}
	if result.RowsAffected() == 0 {
		var exists bool
		if err := s.pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM roles WHERE name = $1)`, role).Scan(&exists); err != nil {
			return fmt.Errorf("verify role: %w", err)
		}
		if !exists {
			return ErrRoleMissing
		}
	}
	return nil
}

// AuditEntry is one immutable audit record.
type AuditEntry struct {
	ActorID    *uuid.UUID
	Action     string
	TargetType string
	TargetID   string
	RequestID  string
	IP         string
	Metadata   map[string]any
}

// RecordAudit appends an audit log entry.
func (s *Store) RecordAudit(ctx context.Context, entry AuditEntry) error {
	metadata := []byte("{}")
	if len(entry.Metadata) > 0 {
		encoded, err := json.Marshal(entry.Metadata)
		if err != nil {
			return fmt.Errorf("encode audit metadata: %w", err)
		}
		metadata = encoded
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO audit_logs (actor_id, action, target_type, target_id, request_id, ip, metadata)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, '')::inet, $7)`,
		entry.ActorID, entry.Action, entry.TargetType, entry.TargetID,
		entry.RequestID, entry.IP, metadata)
	if err != nil {
		return fmt.Errorf("record audit: %w", err)
	}
	return nil
}
