package releaseflow

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// RecordVote inserts a reviewer's vote for a cohort release inside the supplied
// transaction so the vote commits or rolls back together with the release state
// change that depends on it. Recording the vote in the same transaction as the
// precondition check ensures that a failed approval (for example a blocked
// specimen-quality precondition) leaves no vote behind, allowing the same
// reviewer to retry once the precondition is restored instead of being told
// they have already voted.
func RecordVote(ctx context.Context, tx *sql.Tx, releaseID, reviewerID, vote, rationale string, now time.Time) error {
	if tx == nil {
		return fmt.Errorf("release vote transaction is unavailable")
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO release_votes(release_id,reviewer_id,vote,rationale,created_at) VALUES(?,?,?,?,?)", releaseID, reviewerID, vote, rationale, now.Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("record release vote: %w", err)
	}
	return nil
}
