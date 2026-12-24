package platform

import (
	"context"
	"database/sql"
	"fmt"
)

// takeOwnSteps brings platform.db, or a copy of it, up to its newest step
// (steps), each in a transaction of its own; one at that step already, or past
// it, stays as it is.
func takeOwnSteps(ctx context.Context, db *sql.DB) error {
	version := 0
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	for index := version; index < len(steps); index++ {
		tx, err := db.BeginTx(ctx, nil)
		if err == nil {
			_, err = tx.ExecContext(ctx, steps[index])
			if err == nil {
				_, err = tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, index+1))
			}
			if err == nil {
				err = tx.Commit()
			} else {
				_ = tx.Rollback()
			}
		}
		if err != nil {
			return fmt.Errorf("platform.db step %d: %w", index+1, err)
		}
	}
	return nil
}
