package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Address                   string
	DatabasePath              string
	SessionTTL                time.Duration
	SessionCleanupInterval    time.Duration
	WorkerPollInterval        time.Duration
	WorkerLease               time.Duration
	WorkerAttempts            int
	ShutdownTimeout           time.Duration
	ReadTimeout               time.Duration
	WriteTimeout              time.Duration
	IdleTimeout               time.Duration
	BootstrapManagerEmail     string
	BootstrapManagerPassword  string
	BootstrapReviewerEmail    string
	BootstrapReviewerPassword string
}

func Load() (Config, error) {
	config := Config{
		Address:                   value("NOVATRIAL_ADDRESS", ":8080"),
		DatabasePath:              value("NOVATRIAL_DATABASE_PATH", "./data/novatrial.db"),
		BootstrapManagerEmail:     value("NOVATRIAL_MANAGER_EMAIL", "manager@novatrial.local"),
		BootstrapManagerPassword:  value("NOVATRIAL_MANAGER_PASSWORD", "change-me-manager"),
		BootstrapReviewerEmail:    value("NOVATRIAL_REVIEWER_EMAIL", "reviewer@novatrial.local"),
		BootstrapReviewerPassword: value("NOVATRIAL_REVIEWER_PASSWORD", "change-me-reviewer"),
	}
	var err error
	if config.SessionTTL, err = duration("NOVATRIAL_SESSION_TTL", 8*time.Hour); err != nil {
		return Config{}, err
	}
	if config.SessionCleanupInterval, err = duration("NOVATRIAL_SESSION_CLEANUP_INTERVAL", time.Minute); err != nil {
		return Config{}, err
	}
	if config.WorkerPollInterval, err = duration("NOVATRIAL_WORKER_POLL_INTERVAL", 500*time.Millisecond); err != nil {
		return Config{}, err
	}
	if config.WorkerLease, err = duration("NOVATRIAL_WORKER_LEASE", 30*time.Second); err != nil {
		return Config{}, err
	}
	if config.ShutdownTimeout, err = duration("NOVATRIAL_SHUTDOWN_TIMEOUT", 10*time.Second); err != nil {
		return Config{}, err
	}
	if config.ReadTimeout, err = duration("NOVATRIAL_READ_TIMEOUT", 10*time.Second); err != nil {
		return Config{}, err
	}
	if config.WriteTimeout, err = duration("NOVATRIAL_WRITE_TIMEOUT", 15*time.Second); err != nil {
		return Config{}, err
	}
	if config.IdleTimeout, err = duration("NOVATRIAL_IDLE_TIMEOUT", 60*time.Second); err != nil {
		return Config{}, err
	}
	if config.WorkerAttempts, err = integer("NOVATRIAL_WORKER_ATTEMPTS", 5); err != nil {
		return Config{}, err
	}
	if err := config.Validate(); err != nil {
		return Config{}, err
	}
	return config, nil
}

func (config Config) Validate() error {
	if strings.TrimSpace(config.Address) == "" {
		return errors.New("address is required")
	}
	if strings.TrimSpace(config.DatabasePath) == "" {
		return errors.New("database path is required")
	}
	if config.SessionTTL <= 0 {
		return errors.New("session ttl must be positive")
	}
	if config.SessionCleanupInterval <= 0 {
		return errors.New("session cleanup interval must be positive")
	}
	if config.WorkerPollInterval <= 0 || config.WorkerLease <= 0 {
		return errors.New("worker durations must be positive")
	}
	if config.WorkerAttempts < 1 || config.WorkerAttempts > 50 {
		return errors.New("worker attempts must be between 1 and 50")
	}
	if config.ShutdownTimeout <= 0 || config.ReadTimeout <= 0 || config.WriteTimeout <= 0 || config.IdleTimeout <= 0 {
		return errors.New("server timeouts must be positive")
	}
	if !strings.Contains(config.BootstrapManagerEmail, "@") || !strings.Contains(config.BootstrapReviewerEmail, "@") {
		return errors.New("bootstrap emails must be valid")
	}
	if len(config.BootstrapManagerPassword) < 12 || len(config.BootstrapReviewerPassword) < 12 {
		return errors.New("bootstrap passwords must have at least 12 characters")
	}
	return nil
}

func value(name, fallback string) string {
	if current := strings.TrimSpace(os.Getenv(name)); current != "" {
		return current
	}
	return fallback
}

func duration(name string, fallback time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", name, err)
	}
	return parsed, nil
}

func integer(name string, fallback int) (int, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", name, err)
	}
	return parsed, nil
}
