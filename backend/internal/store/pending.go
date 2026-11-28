package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"hackos/internal/model"
)

// ErrExpired means a pending change waited too long for Yes.
var ErrExpired = errors.New("pending change expired")

// InsufficientError means a sale would take stock below zero, for example
// because stock changed between the question and the Yes.
type InsufficientError struct {
	Product Product
}

func (e *InsufficientError) Error() string {
	return fmt.Sprintf("not enough stock of %s", e.Product.Name)
}

// Change is one product's proposed stock change. Delta is negative for sales.
type Change struct {
	ProductID int64 `json:"product_id"`
	Delta     int64 `json:"delta"`
}

// Pending is a proposed stock change waiting for confirmation.
type Pending struct {
	Kind       model.MovementKind
	Role       model.Role
	Transcript string
	Lang       model.Lang
	Changes    []Change
}

// Applied describes one product after a confirmed change.
type Applied struct {
	Product Product // Stock holds the new value
	Before  int64
	Delta   int64
}

// CreatePending stores a proposed change and returns its id.
func (s *Store) CreatePending(ctx context.Context, shopID string, p Pending, now time.Time,
	ttl time.Duration) (int64, error) {
	changes, err := json.Marshal(p.Changes)
	if err != nil {
		return 0, err
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO pending (shop_id, kind, role, transcript, lang, changes, created_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		shopID, string(p.Kind), string(p.Role), p.Transcript, string(p.Lang), string(changes),
		now.Unix(), now.Add(ttl).Unix())
	if err != nil {
		return 0, fmt.Errorf("insert pending: %w", err)
	}
	return res.LastInsertId()
}

// ConfirmPending applies a pending change and logs one movement per product,
// all in one transaction. The pending row is removed either way, except on
// a database error.
func (s *Store) ConfirmPending(ctx context.Context, shopID string, id int64, now time.Time) (Pending, []Applied, error) {
	var (
		pending Pending
		applied []Applied
	)
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		p, expiresAt, err := loadPending(ctx, tx, shopID, id)
		if err != nil {
			return err
		}
		pending = p
		if _, err := tx.ExecContext(ctx, `DELETE FROM pending WHERE id = ?`, id); err != nil {
			return err
		}
		if now.Unix() > expiresAt {
			return ErrExpired
		}
		for _, c := range p.Changes {
			prod, err := scanProduct(tx.QueryRowContext(ctx,
				`SELECT `+productColumns+` FROM products WHERE shop_id = ? AND id = ?`, shopID, c.ProductID))
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			before := prod.Stock
			after := before + c.Delta
			if after < 0 {
				return &InsufficientError{Product: prod}
			}
			if err := setStock(ctx, tx, shopID, c.ProductID, after); err != nil {
				return err
			}
			if err := insertMovement(ctx, tx, movement{
				shopID: shopID, productID: c.ProductID, kind: p.Kind, delta: c.Delta,
				stockAfter: after, role: p.Role, transcript: p.Transcript, at: now,
			}); err != nil {
				return err
			}
			prod.Stock = after
			applied = append(applied, Applied{Product: prod, Before: before, Delta: c.Delta})
		}
		return nil
	})
	if errors.Is(err, ErrExpired) || isInsufficient(err) {
		// The rollback kept the row; remove it so it can't be retried.
		s.db.ExecContext(ctx, `DELETE FROM pending WHERE shop_id = ? AND id = ?`, shopID, id)
	}
	return pending, applied, err
}

// CancelPending drops a pending change and returns it.
func (s *Store) CancelPending(ctx context.Context, shopID string, id int64) (Pending, error) {
	var pending Pending
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		p, _, err := loadPending(ctx, tx, shopID, id)
		if err != nil {
			return err
		}
		pending = p
		_, err = tx.ExecContext(ctx, `DELETE FROM pending WHERE id = ?`, id)
		return err
	})
	return pending, err
}

// DeleteExpiredPending removes pending changes that can no longer be confirmed.
func (s *Store) DeleteExpiredPending(ctx context.Context, now time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM pending WHERE expires_at < ?`, now.Unix())
	if err != nil {
		return 0, fmt.Errorf("delete expired pending: %w", err)
	}
	return res.RowsAffected()
}

func loadPending(ctx context.Context, tx *sql.Tx, shopID string, id int64) (Pending, int64, error) {
	var (
		kind, role, lang, changes string
		p                         Pending
		expiresAt                 int64
	)
	err := tx.QueryRowContext(ctx,
		`SELECT kind, role, transcript, lang, changes, expires_at FROM pending WHERE shop_id = ? AND id = ?`,
		shopID, id).Scan(&kind, &role, &p.Transcript, &lang, &changes, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Pending{}, 0, ErrNotFound
	}
	if err != nil {
		return Pending{}, 0, fmt.Errorf("load pending: %w", err)
	}
	if p.Kind, err = model.ParseMovementKind(kind); err != nil {
		return Pending{}, 0, err
	}
	if p.Role, err = model.ParseRole(role); err != nil {
		return Pending{}, 0, err
	}
	if p.Lang, err = model.ParseLang(lang); err != nil {
		return Pending{}, 0, err
	}
	if err := json.Unmarshal([]byte(changes), &p.Changes); err != nil {
		return Pending{}, 0, fmt.Errorf("decode pending changes: %w", err)
	}
	return p, expiresAt, nil
}

func isInsufficient(err error) bool {
	var ie *InsufficientError
	return errors.As(err, &ie)
}
