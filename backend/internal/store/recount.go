package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"hackos/internal/ledger"
	"hackos/internal/model"
)

// RecountProduct sets a product's stock to what the owner counted on the
// shelf (base units), logs the difference as edit movements, and marks the
// product as counted today. A count that matches still marks it counted.
func (s *Store) RecountProduct(ctx context.Context, shopID string, id, counted int64, role model.Role,
	now time.Time) (Product, error) {
	today := model.Today(now)
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		products, err := loadProducts(ctx, tx, shopID)
		if err != nil {
			return err
		}
		var p *Product
		for i := range products {
			if products[i].ID == id {
				p = &products[i]
			}
		}
		if p == nil {
			return ErrNotFound
		}
		before := p.Ledger()
		after, effects := ledger.Recount(before, counted, today)
		res := ledger.Result{Effects: effects, Products: map[int64]ledger.Product{id: after}}
		realID, err := saveBatches(ctx, tx, shopID, map[int64]ledger.Product{id: before}, res)
		if err != nil {
			return err
		}
		for _, e := range effects {
			if err := insertMovement(ctx, tx, movement{
				shopID: shopID, productID: id, batchID: realID[e.BatchID], kind: model.MoveEdit,
				delta: e.Delta, costPaise: e.CostPaise, role: role, on: today, at: now,
			}); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE products SET counted_on = ? WHERE shop_id = ? AND id = ?`,
			string(today), shopID, id); err != nil {
			return fmt.Errorf("mark counted: %w", err)
		}
		return nil
	})
	if err != nil {
		return Product{}, err
	}
	return s.GetProduct(ctx, shopID, id)
}
