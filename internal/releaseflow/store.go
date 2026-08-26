package releaseflow

import (
	"context"
	"fmt"
	"github.com/vance1852/novatrial-control-plane/internal/database"
	"time"
)

func RecordVote(ctx context.Context, db *database.Database, releaseID, reviewerID, vote, rationale string, now time.Time) error {
	if db == nil {
		return fmt.Errorf("release database is unavailable")
	}
	_, err := db.SQL().ExecContext(ctx, "INSERT INTO release_votes(release_id,reviewer_id,vote,rationale,created_at) VALUES(?,?,?,?,?)", releaseID, reviewerID, vote, rationale, now.Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("record release vote: %w", err)
	}
	return nil
}
