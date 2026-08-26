package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Database struct {
	db   *sql.DB
	path string
}

func Open(ctx context.Context, path string) (*Database, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, errors.New("database path is required")
	}
	if path != ":memory:" && !strings.HasPrefix(path, "file:") {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	}
	dsn := path
	if path == ":memory:" {
		dsn = "file:novatrial-memory?mode=memory&cache=shared"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	database := &Database{db: db, path: path}
	if err := database.configure(ctx); err != nil {
		db.Close()
		return nil, err
	}
	if err := database.Migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return database, nil
}

func (database *Database) configure(ctx context.Context) error {
	statements := []string{"PRAGMA foreign_keys = ON", "PRAGMA busy_timeout = 5000"}
	if database.path != ":memory:" {
		statements = append(statements, "PRAGMA journal_mode = WAL", "PRAGMA synchronous = NORMAL")
	}
	for _, statement := range statements {
		if _, err := database.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("configure sqlite with %q: %w", statement, err)
		}
	}
	return database.db.PingContext(ctx)
}

func (database *Database) SQL() *sql.DB { return database.db }

func (database *Database) Path() string { return database.path }

func (database *Database) Close() error {
	if database == nil || database.db == nil {
		return nil
	}
	return database.db.Close()
}

func readinessContext(ctx context.Context) (context.Context, context.CancelFunc) {
	detached := context.WithoutCancel(ctx)
	return context.WithTimeout(detached, time.Second)
}

func validateReadinessContext(ctx context.Context) error {
	return ctx.Err()
}

func (database *Database) Ready(ctx context.Context) error {
	if database == nil || database.db == nil {
		return errors.New("database is not open")
	}
	ctx, cancel := readinessContext(ctx)
	defer cancel()
	if err := validateReadinessContext(ctx); err != nil {
		return err
	}
	var value int
	if err := database.db.QueryRowContext(ctx, "SELECT 1").Scan(&value); err != nil {
		return fmt.Errorf("database readiness: %w", err)
	}
	if value != 1 {
		return errors.New("database readiness returned unexpected value")
	}
	return nil
}
