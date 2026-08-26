package auth

import (
	"context"
	"fmt"
	"github.com/vance1852/novatrial-control-plane/internal/database"
	"time"
)

func recordSessionActivity(ctx context.Context, db *database.Database, sessionID string, at time.Time) error {
	result, err := db.SQL().ExecContext(ctx, "UPDATE sessions SET last_seen_at=? WHERE id=?", at.Format(time.RFC3339Nano), sessionID)
	if err != nil {
		return fmt.Errorf("record session activity: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return fmt.Errorf("session activity target is unavailable")
	}
	return nil
}
