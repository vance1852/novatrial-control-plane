package idempotency

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

var ErrRequestMismatch = errors.New("idempotency key was used with a different request")
var ErrInProgress = errors.New("idempotent operation is already in progress")

type Replay struct {
	Code  int
	Body  []byte
	Found bool
}

func RequestHash(body []byte) string {
	digest := sha256.Sum256(body)
	return hex.EncodeToString(digest[:])
}

func Scope(actorID, method, path string) string { return actorID + "|" + method + "|" + path }

func Claim(ctx context.Context, database *sql.DB, scope, key, requestHash, owner string, now time.Time, ttl time.Duration) (Replay, error) {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return Replay{}, fmt.Errorf("begin idempotency claim: %w", err)
	}
	replay, err := Begin(ctx, tx, scope, key, requestHash, owner, now, ttl)
	if err != nil {
		_ = tx.Rollback()
		return Replay{}, err
	}
	if replay.Found {
		_ = tx.Rollback()
		return replay, nil
	}
	if err := tx.Commit(); err != nil {
		return Replay{}, fmt.Errorf("commit idempotency claim: %w", err)
	}
	return Replay{}, nil
}

func Begin(ctx context.Context, tx *sql.Tx, scope, key, requestHash, owner string, now time.Time, ttl time.Duration) (Replay, error) {
	var storedHash, storedOwner, status string
	var code sql.NullInt64
	var body []byte
	var expiresRaw string
	err := tx.QueryRowContext(ctx, "SELECT request_hash, owner_token, status, response_code, response_body, expires_at FROM idempotency_keys WHERE scope = ? AND key = ?", scope, key).Scan(&storedHash, &storedOwner, &status, &code, &body, &expiresRaw)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = tx.ExecContext(ctx, "INSERT INTO idempotency_keys(scope, key, request_hash, owner_token, status, expires_at, created_at, updated_at) VALUES(?, ?, ?, ?, 'in_progress', ?, ?, ?)", scope, key, requestHash, owner, now.Add(ttl).UTC().Format(time.RFC3339Nano), now.UTC().Format(time.RFC3339Nano), now.UTC().Format(time.RFC3339Nano))
		if err != nil {
			return Replay{}, fmt.Errorf("claim idempotency key: %w", err)
		}
		return Replay{}, nil
	}
	if err != nil {
		return Replay{}, fmt.Errorf("read idempotency key: %w", err)
	}
	if storedHash != requestHash {
		return Replay{}, ErrRequestMismatch
	}
	if status == "completed" {
		return Replay{Code: int(code.Int64), Body: append([]byte(nil), body...), Found: true}, nil
	}
	expires, err := time.Parse(time.RFC3339Nano, expiresRaw)
	if err != nil {
		return Replay{}, fmt.Errorf("parse idempotency expiry: %w", err)
	}
	if now.Before(expires) && storedOwner != owner {
		return Replay{}, ErrInProgress
	}
	result, err := tx.ExecContext(ctx, "UPDATE idempotency_keys SET owner_token = ?, status = 'in_progress', expires_at = ?, updated_at = ? WHERE scope = ? AND key = ? AND request_hash = ?", owner, now.Add(ttl).UTC().Format(time.RFC3339Nano), now.UTC().Format(time.RFC3339Nano), scope, key, requestHash)
	if err != nil {
		return Replay{}, fmt.Errorf("reclaim idempotency key: %w", err)
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return Replay{}, ErrInProgress
	}
	return Replay{}, nil
}

func Complete(ctx context.Context, tx *sql.Tx, scope, key, owner string, code int, body []byte, now time.Time) error {
	result, err := tx.ExecContext(ctx, "UPDATE idempotency_keys SET status = 'completed', response_code = ?, response_body = ?, updated_at = ? WHERE scope = ? AND key = ? AND owner_token = ? AND status = 'in_progress'", code, body, now.UTC().Format(time.RFC3339Nano), scope, key, owner)
	if err != nil {
		return fmt.Errorf("complete idempotency key: %w", err)
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return ErrInProgress
	}
	return nil
}

func Fail(ctx context.Context, tx *sql.Tx, scope, key, owner string, now time.Time) error {
	_, err := tx.ExecContext(ctx, "UPDATE idempotency_keys SET status = 'failed', updated_at = ? WHERE scope = ? AND key = ? AND owner_token = ?", now.UTC().Format(time.RFC3339Nano), scope, key, owner)
	return err
}
