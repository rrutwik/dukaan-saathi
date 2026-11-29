package store

import (
	"context"
	"database/sql"
	"fmt"

	"hackos/internal/model"
)

// TakeUsage counts one provider call of kind for the shop on day, if the
// shop is under perShop and all shops together are under global. It
// reports whether the call may go ahead.
func (s *Store) TakeUsage(ctx context.Context, shopID string, kind model.UsageKind, day model.Date,
	perShop, global int) (bool, error) {
	allowed := false
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var total, mine int
		if err := tx.QueryRowContext(ctx,
			`SELECT COALESCE(SUM(count), 0), COALESCE(SUM(CASE WHEN shop_id = ? THEN count END), 0)
			 FROM usage WHERE day = ? AND kind = ?`,
			shopID, string(day), string(kind)).Scan(&total, &mine); err != nil {
			return fmt.Errorf("read usage: %w", err)
		}
		if mine >= perShop || total >= global {
			return nil
		}
		allowed = true
		_, err := tx.ExecContext(ctx,
			`INSERT INTO usage (day, shop_id, kind, count) VALUES (?, ?, ?, 1)
			 ON CONFLICT (day, shop_id, kind) DO UPDATE SET count = count + 1`,
			string(day), shopID, string(kind))
		return err
	})
	return allowed && err == nil, err
}

// DeleteUsageBefore removes counts of days before day.
func (s *Store) DeleteUsageBefore(ctx context.Context, day model.Date) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM usage WHERE day < ?`, string(day)); err != nil {
		return fmt.Errorf("delete old usage: %w", err)
	}
	return nil
}
