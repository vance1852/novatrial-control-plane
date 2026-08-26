package database

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
)

func TestMigrationsCreateRelatedSchemaAndSurviveRestart(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "novatrial.db")
	database, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	tables := []string{"users", "sessions", "trials", "sites", "participants", "consents", "specimens", "custody_events", "shipments", "shipment_items", "quality_reviews", "release_decisions", "release_votes", "idempotency_keys", "jobs", "audit_events"}
	for _, table := range tables {
		var count int
		if err := database.SQL().QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&count); err != nil {
			t.Fatalf("inspect %s: %v", table, err)
		}
		if count != 1 {
			t.Fatalf("table %s missing", table)
		}
	}
	if _, err := database.SQL().ExecContext(ctx, "INSERT INTO trials(id, code, title, status, enrollment_limit, created_at, updated_at) VALUES('trial-1','NOVA-1','Phase I','draft',10,'2026-08-26T00:00:00Z','2026-08-26T00:00:00Z')"); err != nil {
		t.Fatalf("insert trial: %v", err)
	}
	if err := database.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer reopened.Close()
	var title string
	if err := reopened.SQL().QueryRowContext(ctx, "SELECT title FROM trials WHERE id='trial-1'").Scan(&title); err != nil {
		t.Fatalf("recover trial: %v", err)
	}
	if title != "Phase I" {
		t.Fatalf("unexpected recovered title %q", title)
	}
	var migrations int
	if err := reopened.SQL().QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations").Scan(&migrations); err != nil {
		t.Fatal(err)
	}
	if migrations != 2 {
		t.Fatalf("expected 2 migrations, got %d", migrations)
	}
}

func TestWithinTxCommitsAndRollsBack(t *testing.T) {
	ctx := context.Background()
	database, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	insert := func(id string, fail bool) error {
		return database.WithinTx(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, "INSERT INTO trials(id, code, title, status, enrollment_limit, created_at, updated_at) VALUES(?,?,?,?,?,?,?)", id, id, "Trial", "draft", 10, "2026-08-26T00:00:00Z", "2026-08-26T00:00:00Z")
			if err != nil {
				return err
			}
			if fail {
				return errors.New("audit failed")
			}
			return nil
		})
	}
	if err := insert("committed", false); err != nil {
		t.Fatal(err)
	}
	if err := insert("rolled-back", true); err == nil {
		t.Fatal("expected rollback error")
	}
	var count int
	if err := database.SQL().QueryRowContext(ctx, "SELECT COUNT(*) FROM trials").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected one committed trial, got %d", count)
	}
}
