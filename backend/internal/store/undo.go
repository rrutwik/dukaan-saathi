package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"hackos/internal/model"
)

// UndoWindow is how long after Yes a change can still be undone. Later
// fixes go through a recount in Inventory.
const UndoWindow = 10 * time.Minute

var (
	// ErrUndoTooLate means the undo window has passed.
	ErrUndoTooLate = errors.New("undo window passed")
	// ErrAlreadyUndone means the change was undone before.
	ErrAlreadyUndone = errors.New("already undone")
	// ErrUndoNotAllowed means the role couldn't have made this change, so
	// it can't take it back either (a helper and a delivery).
	ErrUndoNotAllowed = errors.New("role may not undo this change")
)

// StockUsedError means stock the change added has been used since, for
// example part of a delivery was already sold, so it can't be taken back.
type StockUsedError struct{ ProductID int64 }

func (e *StockUsedError) Error() string {
	return fmt.Sprintf("stock of product %d already used", e.ProductID)
}

// Undone is the outcome of an undo.
type Undone struct {
	Pending  Pending
	Before   map[int64]int64   // product stock before the undo, base units
	Products map[int64]Product // the products touched, after the undo
}

// UndoPending reverses a confirmed change within UndoWindow: every batch
// gets back what the change took or loses what it added, an undo movement
// is logged for each original one, and MRP and cost changed by a delivery
// are put back if nothing changed them since. All or nothing.
func (s *Store) UndoPending(ctx context.Context, shopID string, id int64, role model.Role,
	now time.Time) (Undone, error) {
	var out Undone
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		p, row, err := loadPending(ctx, tx, shopID, id)
		if err != nil {
			return err
		}
		out.Pending = p
		switch {
		case !row.confirmed:
			return ErrNotFound
		case row.undone:
			return ErrAlreadyUndone
		case now.Sub(row.confirmedAt) > UndoWindow:
			return ErrUndoTooLate
		}
		for _, step := range p.Steps {
			if !role.MayRecord(step.Kind) {
				return ErrUndoNotAllowed
			}
		}

		ms, err := pendingMovements(ctx, tx, shopID, id)
		if err != nil {
			return err
		}
		qty := map[int64]int64{} // batch id → qty after the undo
		for _, m := range ms {
			if m.batchID == 0 {
				return &StockUsedError{ProductID: m.productID}
			}
			cur, ok := qty[m.batchID]
			if !ok {
				if err := tx.QueryRowContext(ctx, `SELECT qty FROM batches WHERE shop_id = ? AND id = ?`,
					shopID, m.batchID).Scan(&cur); err != nil {
					return fmt.Errorf("load batch: %w", err)
				}
			}
			if cur-m.delta < 0 {
				return &StockUsedError{ProductID: m.productID}
			}
			qty[m.batchID] = cur - m.delta
		}

		before, err := loadProducts(ctx, tx, shopID)
		if err != nil {
			return err
		}
		out.Before = map[int64]int64{}
		for _, prod := range before {
			out.Before[prod.ID] = prod.Stock()
		}

		for batchID, q := range qty {
			if _, err := tx.ExecContext(ctx, `UPDATE batches SET qty = ? WHERE id = ?`, q, batchID); err != nil {
				return err
			}
		}
		for _, m := range ms {
			if err := insertMovement(ctx, tx, movement{
				shopID: shopID, productID: m.productID, batchID: m.batchID, kind: model.MoveUndo,
				delta: -m.delta, pricePaise: m.pricePaise, costPaise: m.costPaise, role: role,
				on: m.on, at: now, pendingID: id, undoOf: m.id,
			}); err != nil {
				return err
			}
		}
		for productID, d := range row.defaults {
			// Only if no later delivery or edit has set new ones.
			if _, err := tx.ExecContext(ctx,
				`UPDATE products SET mrp_paise = ?, cost_paise = ?
				 WHERE shop_id = ? AND id = ? AND mrp_paise = ? AND cost_paise = ?`,
				d.MRPBefore, d.CostBefore, shopID, productID, d.MRPAfter, d.CostAfter); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE pending SET undone_at = ? WHERE id = ?`, now.Unix(), id); err != nil {
			return err
		}

		after, err := loadProducts(ctx, tx, shopID)
		if err != nil {
			return err
		}
		out.Products = map[int64]Product{}
		for _, prod := range after {
			for _, step := range p.Steps {
				if step.ProductID == prod.ID {
					out.Products[prod.ID] = prod
				}
			}
		}
		return nil
	})
	return out, err
}

// undoable is one movement of a confirmed change, as Undo needs it.
type undoable struct {
	id, productID, batchID int64
	delta                  int64
	pricePaise, costPaise  int64
	on                     model.Date
}

func pendingMovements(ctx context.Context, tx *sql.Tx, shopID string, pendingID int64) ([]undoable, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT id, product_id, COALESCE(batch_id, 0), delta, price_paise, cost_paise, happened_on
		 FROM movements WHERE shop_id = ? AND pending_id = ? AND kind != ? ORDER BY id`,
		shopID, pendingID, string(model.MoveUndo))
	if err != nil {
		return nil, fmt.Errorf("load change movements: %w", err)
	}
	defer rows.Close()
	var out []undoable
	for rows.Next() {
		var m undoable
		var on string
		if err := rows.Scan(&m.id, &m.productID, &m.batchID, &m.delta, &m.pricePaise, &m.costPaise, &on); err != nil {
			return nil, err
		}
		m.on = model.Date(on)
		out = append(out, m)
	}
	return out, rows.Err()
}
