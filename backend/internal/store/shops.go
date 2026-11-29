package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"hackos/internal/model"
)

// Shop is one demo shop, tied to one browser by a cookie.
type Shop struct {
	ID            string
	ReplyLanguage model.ReplyLanguage
}

// CreateShop inserts a new shop and fills it with the demo products.
func (s *Store) CreateShop(ctx context.Context, id string, now time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO shops (id, created_at, last_seen_at, reply_language) VALUES (?, ?, ?, ?)`,
			id, now.Unix(), now.Unix(), string(model.ReplySameAsSpoken)); err != nil {
			return fmt.Errorf("insert shop: %w", err)
		}
		return seedShop(ctx, tx, id, now)
	})
}

// TouchShop records that the shop was used now. It reports false when the
// shop does not exist, for example after idle cleanup.
func (s *Store) TouchShop(ctx context.Context, id string, now time.Time) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE shops SET last_seen_at = ? WHERE id = ?`, now.Unix(), id)
	if err != nil {
		return false, fmt.Errorf("touch shop: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// GetShop loads a shop's settings.
func (s *Store) GetShop(ctx context.Context, id string) (Shop, error) {
	var lang string
	err := s.db.QueryRowContext(ctx, `SELECT reply_language FROM shops WHERE id = ?`, id).Scan(&lang)
	if errors.Is(err, sql.ErrNoRows) {
		return Shop{}, ErrNotFound
	}
	if err != nil {
		return Shop{}, fmt.Errorf("get shop: %w", err)
	}
	rl, err := model.ParseReplyLanguage(lang)
	if err != nil {
		return Shop{}, err
	}
	return Shop{ID: id, ReplyLanguage: rl}, nil
}

// SetReplyLanguage saves the shop's reply-language setting.
func (s *Store) SetReplyLanguage(ctx context.Context, id string, rl model.ReplyLanguage) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE shops SET reply_language = ? WHERE id = ?`, string(rl), id); err != nil {
		return fmt.Errorf("set reply language: %w", err)
	}
	return nil
}

// DeleteIdleShops removes shops not used since before, with all their data.
func (s *Store) DeleteIdleShops(ctx context.Context, before time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM shops WHERE last_seen_at < ?`, before.Unix())
	if err != nil {
		return 0, fmt.Errorf("delete idle shops: %w", err)
	}
	return res.RowsAffected()
}
