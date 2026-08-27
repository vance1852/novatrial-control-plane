package database

import (
	"context"
	"database/sql"
	"fmt"
)

type TxFunc func(context.Context, *sql.Tx) error

func (database *Database) WithinTx(ctx context.Context, options *sql.TxOptions, operation TxFunc) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	tx, err := database.db.BeginTx(ctx, options)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			_ = tx.Rollback()
			panic(recovered)
		}
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if err = operation(ctx, tx); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}
