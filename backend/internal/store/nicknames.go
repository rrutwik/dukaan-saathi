package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// aliasSourceOwner marks nicknames the owner added in Settings. Only these
// are listed and can be removed; the demo's own aliases stay.
const aliasSourceOwner = "owner"

// ErrDuplicate means the product already has this nickname.
var ErrDuplicate = errors.New("duplicate")

// Nickname is an owner's own name for a product ("laal sabun" = Lifebuoy).
type Nickname struct {
	ID        int64
	ProductID int64
	Product   string
	Alias     string
}

// ListNicknames returns the owner's nicknames, by product name.
func (s *Store) ListNicknames(ctx context.Context, shopID string) ([]Nickname, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT a.id, a.product_id, p.name, a.alias FROM aliases a JOIN products p ON p.id = a.product_id
		 WHERE a.shop_id = ? AND a.source = ? ORDER BY p.name COLLATE NOCASE, a.alias`, shopID, aliasSourceOwner)
	if err != nil {
		return nil, fmt.Errorf("list nicknames: %w", err)
	}
	defer rows.Close()
	out := []Nickname{}
	for rows.Next() {
		var n Nickname
		if err := rows.Scan(&n.ID, &n.ProductID, &n.Product, &n.Alias); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// AddNickname gives a product a new nickname. alias must already be cleaned
// (see match.Clean) and checked against other products.
func (s *Store) AddNickname(ctx context.Context, shopID string, productID int64, alias string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := productExists(ctx, tx, shopID, productID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx,
			`INSERT INTO aliases (shop_id, product_id, alias, source) VALUES (?, ?, ?, ?)`,
			shopID, productID, alias, aliasSourceOwner)
		if err != nil && strings.Contains(err.Error(), "UNIQUE") {
			return ErrDuplicate
		}
		return err
	})
}

// DeleteNickname removes one of the owner's nicknames.
func (s *Store) DeleteNickname(ctx context.Context, shopID string, id int64) error {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM aliases WHERE shop_id = ? AND id = ? AND source = ?`, shopID, id, aliasSourceOwner)
	if err != nil {
		return fmt.Errorf("delete nickname: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}
