package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/vance1852/novatrial-control-plane/internal/apperr"
	"github.com/vance1852/novatrial-control-plane/internal/clock"
	"github.com/vance1852/novatrial-control-plane/internal/database"
)

type Service struct {
	database *database.Database
	clock    clock.Clock
	ttl      time.Duration
}

func NewService(database *database.Database, source clock.Clock, ttl time.Duration) (*Service, error) {
	if database == nil || source == nil || ttl <= 0 {
		return nil, errors.New("auth service dependencies are invalid")
	}
	return &Service{database: database, clock: source, ttl: ttl}, nil
}

func (service *Service) Bootstrap(ctx context.Context, id, email, password string, role Role) error {
	if !role.Valid() {
		return apperr.New(apperr.CodeInvalid, "role is invalid")
	}
	hash, err := HashPassword(password)
	if err != nil {
		return apperr.Wrap(apperr.CodeInvalid, "password is invalid", err)
	}
	now := service.clock.Now().Format(time.RFC3339Nano)
	_, err = service.database.SQL().ExecContext(ctx, `INSERT INTO users(id, email, password_hash, role, active, created_at, updated_at) VALUES(?, ?, ?, ?, 1, ?, ?) ON CONFLICT(email) DO NOTHING`, id, strings.ToLower(strings.TrimSpace(email)), hash, role, now, now)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "create bootstrap user", err)
	}
	return nil
}

func (service *Service) Login(ctx context.Context, email, password, requestID string) (Session, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var userID, hash string
	var role Role
	var active int
	err := service.database.SQL().QueryRowContext(ctx, "SELECT id, password_hash, role, active FROM users WHERE email = ?", email).Scan(&userID, &hash, &role, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, apperr.New(apperr.CodeUnauthorized, "credentials are invalid")
	}
	if err != nil {
		return Session{}, apperr.Wrap(apperr.CodeInternal, "read user", err)
	}
	if active != 1 || VerifyPassword(hash, password) != nil {
		return Session{}, apperr.New(apperr.CodeUnauthorized, "credentials are invalid")
	}
	token, err := randomToken(32)
	if err != nil {
		return Session{}, apperr.Wrap(apperr.CodeInternal, "create session token", err)
	}
	sessionID, err := randomToken(18)
	if err != nil {
		return Session{}, apperr.Wrap(apperr.CodeInternal, "create session id", err)
	}
	now := service.clock.Now()
	expires := now.Add(service.ttl)
	_, err = service.database.SQL().ExecContext(ctx, "INSERT INTO sessions(id, user_id, token_hash, expires_at, created_at, last_seen_at, request_id) VALUES(?, ?, ?, ?, ?, ?, ?)", sessionID, userID, tokenHash(token), expires.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), requestID)
	if err != nil {
		return Session{}, apperr.Wrap(apperr.CodeInternal, "persist session", err)
	}
	principal := Principal{UserID: userID, Email: email, Role: role, SessionID: sessionID, ExpiresAt: expires}
	return Session{Token: token, Principal: principal, CreatedAt: now}, nil
}

func (service *Service) Authenticate(ctx context.Context, token string) (Principal, error) {
	if strings.TrimSpace(token) == "" {
		return Principal{}, apperr.New(apperr.CodeUnauthorized, "session token is required")
	}
	var principal Principal
	var role Role
	var expiryRaw string
	var revoked sql.NullString
	var active int
	err := service.database.SQL().QueryRowContext(ctx, `SELECT u.id, u.email, u.role, s.id, s.expires_at, s.revoked_at, u.active FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.token_hash = ?`, tokenHash(token)).Scan(&principal.UserID, &principal.Email, &role, &principal.SessionID, &expiryRaw, &revoked, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return Principal{}, apperr.New(apperr.CodeUnauthorized, "session is invalid")
	}
	if err != nil {
		return Principal{}, apperr.Wrap(apperr.CodeInternal, "read session", err)
	}
	expires, err := time.Parse(time.RFC3339Nano, expiryRaw)
	if err != nil {
		return Principal{}, apperr.Wrap(apperr.CodeInternal, "parse session expiry", err)
	}
	if revoked.Valid || active != 1 || !service.clock.Now().Before(expires) {
		return Principal{}, apperr.New(apperr.CodeUnauthorized, "session has expired or was revoked")
	}
	principal.Role = role
	principal.ExpiresAt = expires
	_, _ = service.database.SQL().ExecContext(ctx, "UPDATE sessions SET last_seen_at = ? WHERE id = ? AND revoked_at IS NULL", service.clock.Now().Format(time.RFC3339Nano), principal.SessionID)
	return principal, nil
}

func (service *Service) Logout(ctx context.Context, token string) error {
	now := service.clock.Now().Format(time.RFC3339Nano)
	result, err := service.database.SQL().ExecContext(ctx, "UPDATE sessions SET revoked_at = ? WHERE token_hash = ? AND revoked_at IS NULL", now, tokenHash(token))
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "revoke session", err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return apperr.New(apperr.CodeUnauthorized, "session is invalid")
	}
	return nil
}

func (service *Service) Cleanup(ctx context.Context) (int64, error) {
	now := service.clock.Now().Format(time.RFC3339Nano)
	result, err := service.database.SQL().ExecContext(ctx, "DELETE FROM sessions WHERE expires_at <= ? OR revoked_at IS NOT NULL", now)
	if err != nil {
		return 0, apperr.Wrap(apperr.CodeInternal, "cleanup sessions", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("session cleanup count: %w", err)
	}
	return count, nil
}

// encodeToken base64-encodes a random value into an independent token string.
// Each call allocates its own buffer so concurrent logins never share or
// overwrite each other's token bytes, which keeps every token (and thus its
// token_hash) unique and independently revocable.
func encodeToken(value []byte) string {
	return base64.RawURLEncoding.EncodeToString(value)
}

func randomToken(size int) (string, error) {
	value := make([]byte, size)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return encodeToken(value), nil
}
func tokenHash(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}
