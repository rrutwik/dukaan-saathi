package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"hackos/internal/ledger"
	"hackos/internal/model"
)

var (
	// ErrExpired means a pending change waited too long for Yes.
	ErrExpired = errors.New("pending change expired")
	// ErrAlreadyConfirmed means Yes was already applied, for example when
	// the first reply was lost and the client retried.
	ErrAlreadyConfirmed = errors.New("pending change already confirmed")
)

// confirmedKeep is how long a confirmed change is remembered, so a
// retried Yes can answer "already saved".
const confirmedKeep = 24 * time.Hour

// Pending is a proposed change waiting for confirmation. It stores the
// steps, not stock numbers; confirming replays them on the current stock.
type Pending struct {
	Role       model.Role
	Transcript string
	Lang       model.Lang
	Steps      []ledger.Step
}

// Confirmed is the outcome of a confirmed change.
type Confirmed struct {
	Pending  Pending
	Result   ledger.Result
	Products map[int64]Product // the products touched, after the change
}

// CreatePending stores a proposed change and returns its id.
func (s *Store) CreatePending(ctx context.Context, shopID string, p Pending, now time.Time,
	ttl time.Duration) (int64, error) {
	steps, err := json.Marshal(p.Steps)
	if err != nil {
		return 0, err
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO pending (shop_id, role, transcript, lang, steps, created_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		shopID, string(p.Role), p.Transcript, string(p.Lang), string(steps), now.Unix(), now.Add(ttl).Unix())
	if err != nil {
		return 0, fmt.Errorf("insert pending: %w", err)
	}
	return res.LastInsertId()
}

// ConfirmPending replays a pending change on the current stock with
// ledger.Apply and saves the result in one transaction. A ledger error
// (stock changed since the preview) leaves stock untouched and removes the
// row. On success the row is marked confirmed and kept for confirmedKeep,
// so a second Yes returns ErrAlreadyConfirmed instead of applying twice.
func (s *Store) ConfirmPending(ctx context.Context, shopID string, id int64, now time.Time) (Confirmed, error) {
	var out Confirmed
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		p, row, err := loadPending(ctx, tx, shopID, id)
		if err != nil {
			return err
		}
		out.Pending = p
		if row.confirmed {
			return ErrAlreadyConfirmed
		}
		if now.Unix() > row.expiresAt {
			return ErrExpired
		}

		products, err := loadProducts(ctx, tx, shopID)
		if err != nil {
			return err
		}
		state := make(map[int64]ledger.Product, len(products))
		byID := make(map[int64]Product, len(products))
		for _, prod := range products {
			state[prod.ID] = prod.Ledger()
			byID[prod.ID] = prod
		}
		res, err := ledger.Apply(state, p.Steps, model.Today(now))
		if err != nil {
			return err
		}
		out.Result = res

		realID, err := saveBatches(ctx, tx, shopID, state, res)
		if err != nil {
			return err
		}
		for _, e := range res.Effects {
			step := p.Steps[e.Step]
			if err := insertMovement(ctx, tx, movement{
				shopID: shopID, productID: e.ProductID, batchID: realID[e.BatchID], kind: step.Kind,
				delta: e.Delta, pricePaise: e.PricePaise, costPaise: e.CostPaise,
				role: p.Role, transcript: p.Transcript, on: step.On, at: now, pendingID: id,
			}); err != nil {
				return err
			}
		}

		out.Products = map[int64]Product{}
		defaults := map[int64]defaultsChange{}
		for _, step := range p.Steps {
			after := res.Products[step.ProductID]
			before := state[step.ProductID]
			if after.MRPPaise != before.MRPPaise || after.CostPaise != before.CostPaise {
				if _, err := tx.ExecContext(ctx,
					`UPDATE products SET mrp_paise = ?, cost_paise = ? WHERE shop_id = ? AND id = ?`,
					after.MRPPaise, after.CostPaise, shopID, step.ProductID); err != nil {
					return err
				}
				defaults[step.ProductID] = defaultsChange{
					MRPBefore: before.MRPPaise, CostBefore: before.CostPaise,
					MRPAfter: after.MRPPaise, CostAfter: after.CostPaise,
				}
			}
			prod := byID[step.ProductID]
			prod.MRPPaise, prod.CostPaise = after.MRPPaise, after.CostPaise
			prod.Batches = nil
			for _, b := range after.Batches {
				if b.Qty > 0 {
					b.ID = realID[b.ID]
					prod.Batches = append(prod.Batches, b)
				}
			}
			out.Products[step.ProductID] = prod
		}
		defaultsJSON, err := json.Marshal(defaults)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE pending SET confirmed_at = ?, defaults = ? WHERE id = ?`,
			now.Unix(), string(defaultsJSON), id)
		return err
	})
	if err != nil && !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrAlreadyConfirmed) {
		// Rolled back; drop the row so a failed change can't be retried.
		s.db.ExecContext(ctx, `DELETE FROM pending WHERE shop_id = ? AND id = ?`, shopID, id)
	}
	return out, err
}

// saveBatches writes every batch the result changed or created and returns
// a map from ledger batch ids (negative for new ones) to database ids. A
// new batch keeps the delivery's own date ("parso"), set by the ledger.
func saveBatches(ctx context.Context, tx *sql.Tx, shopID string, before map[int64]ledger.Product,
	res ledger.Result) (map[int64]int64, error) {
	realID := map[int64]int64{}
	touched := map[int64]bool{}
	for _, e := range res.Effects {
		touched[e.ProductID] = true
	}
	for productID := range touched {
		old := map[int64]int64{}
		for _, b := range before[productID].Batches {
			old[b.ID] = b.Qty
		}
		for _, b := range res.Products[productID].Batches {
			if b.ID > 0 {
				realID[b.ID] = b.ID
				if old[b.ID] != b.Qty {
					if _, err := tx.ExecContext(ctx, `UPDATE batches SET qty = ? WHERE shop_id = ? AND id = ?`,
						b.Qty, shopID, b.ID); err != nil {
						return nil, err
					}
				}
				continue
			}
			r, err := tx.ExecContext(ctx,
				`INSERT INTO batches (shop_id, product_id, qty, mrp_paise, cost_paise, expires_on, received_at)
				 VALUES (?, ?, ?, ?, ?, ?, ?)`,
				shopID, productID, b.Qty, b.MRPPaise, b.CostPaise, string(b.ExpiresOn), b.ReceivedAt.Unix())
			if err != nil {
				return nil, fmt.Errorf("insert batch: %w", err)
			}
			if realID[b.ID], err = r.LastInsertId(); err != nil {
				return nil, err
			}
		}
	}
	return realID, nil
}

// CancelPending drops a pending change and returns it. A change that was
// already confirmed stays, and ErrAlreadyConfirmed is returned.
func (s *Store) CancelPending(ctx context.Context, shopID string, id int64) (Pending, error) {
	var pending Pending
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		p, row, err := loadPending(ctx, tx, shopID, id)
		if err != nil {
			return err
		}
		pending = p
		if row.confirmed {
			return ErrAlreadyConfirmed
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM pending WHERE id = ?`, id)
		return err
	})
	return pending, err
}

// DeleteExpiredPending removes pending changes that can no longer be
// confirmed, and confirmed ones older than confirmedKeep.
func (s *Store) DeleteExpiredPending(ctx context.Context, now time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM pending WHERE (confirmed_at IS NULL AND expires_at < ?) OR confirmed_at < ?`,
		now.Unix(), now.Add(-confirmedKeep).Unix())
	if err != nil {
		return 0, fmt.Errorf("delete expired pending: %w", err)
	}
	return res.RowsAffected()
}

// pendingRow is the bookkeeping of a pending row, beside its content.
type pendingRow struct {
	expiresAt   int64
	confirmed   bool
	confirmedAt time.Time
	undone      bool
	defaults    map[int64]defaultsChange
}

// defaultsChange is a product's MRP and cost before and after a delivery
// changed them, so Undo can put them back.
type defaultsChange struct {
	MRPBefore  int64 `json:"mrp_before"`
	CostBefore int64 `json:"cost_before"`
	MRPAfter   int64 `json:"mrp_after"`
	CostAfter  int64 `json:"cost_after"`
}

func loadPending(ctx context.Context, tx *sql.Tx, shopID string, id int64) (Pending, pendingRow, error) {
	var (
		role, lang, steps, defaults string
		p                           Pending
		row                         pendingRow
		confirmedAt, undoneAt       sql.NullInt64
	)
	err := tx.QueryRowContext(ctx,
		`SELECT role, transcript, lang, steps, expires_at, confirmed_at, undone_at, defaults
		 FROM pending WHERE shop_id = ? AND id = ?`,
		shopID, id).Scan(&role, &p.Transcript, &lang, &steps, &row.expiresAt, &confirmedAt, &undoneAt, &defaults)
	if errors.Is(err, sql.ErrNoRows) {
		return Pending{}, row, ErrNotFound
	}
	if err != nil {
		return Pending{}, row, fmt.Errorf("load pending: %w", err)
	}
	row.confirmed = confirmedAt.Valid
	row.confirmedAt = time.Unix(confirmedAt.Int64, 0)
	row.undone = undoneAt.Valid
	if err := json.Unmarshal([]byte(defaults), &row.defaults); err != nil {
		return Pending{}, row, fmt.Errorf("decode pending defaults: %w", err)
	}
	if p.Role, err = model.ParseRole(role); err != nil {
		return Pending{}, row, err
	}
	if p.Lang, err = model.ParseLang(lang); err != nil {
		return Pending{}, row, err
	}
	if err := json.Unmarshal([]byte(steps), &p.Steps); err != nil {
		return Pending{}, row, fmt.Errorf("decode pending steps: %w", err)
	}
	return p, row, nil
}
