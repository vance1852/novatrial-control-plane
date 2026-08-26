package audit

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/vance1852/novatrial-control-plane/internal/database"
)

func Record(ctx context.Context, db *database.Database, event Event) error {
	if err := event.Validate(); err != nil {
		return err
	}
	return db.WithinTx(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
		if err := Insert(ctx, tx, event); err != nil {
			return fmt.Errorf("record audit: %w", err)
		}
		return nil
	})
}
