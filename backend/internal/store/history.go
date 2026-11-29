package store

import (
	"context"
	"fmt"
	"time"

	"hackos/internal/model"
)

// Sale is one product's units sold on one day, for sales-speed maths.
type Sale struct {
	ProductID int64
	Qty       int64 // base units, positive
	On        model.Date
}

// isUndone is true for a movement an undo has reversed. The table alias is m.
const (
	isUndone  = `EXISTS (SELECT 1 FROM movements u WHERE u.undo_of = m.id)`
	notUndone = `NOT ` + isUndone
)

// SalesSince returns daily sales totals per product from since to today.
// Undone sales don't count.
func (s *Store) SalesSince(ctx context.Context, shopID string, since model.Date) ([]Sale, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT m.product_id, -SUM(m.delta), m.happened_on FROM movements m
		 WHERE m.shop_id = ? AND m.kind = ? AND m.happened_on >= ? AND `+notUndone+`
		 GROUP BY m.product_id, m.happened_on`,
		shopID, string(model.MoveSale), string(since))
	if err != nil {
		return nil, fmt.Errorf("sales since: %w", err)
	}
	defer rows.Close()
	var out []Sale
	for rows.Next() {
		var sale Sale
		var on string
		if err := rows.Scan(&sale.ProductID, &sale.Qty, &on); err != nil {
			return nil, err
		}
		sale.On = model.Date(on)
		out = append(out, sale)
	}
	return out, rows.Err()
}

// Movement is one logged stock change, for the Today screen.
type Movement struct {
	ID          int64
	ProductID   int64
	ProductName string
	Unit        model.Unit
	Kind        model.MovementKind
	Delta       int64 // base units
	PricePaise  int64
	CostPaise   int64
	Role        model.Role
	CreatedAt   time.Time
	PendingID   int64 // the confirmed change it came from; 0 for edits
	Undone      bool  // reversed by Undo; kept on the list, left out of totals
}

// MovementsOn returns the movements that happened on day, newest first.
// Undo rows themselves are left out; the movements they reverse are marked Undone.
func (s *Store) MovementsOn(ctx context.Context, shopID string, day model.Date) ([]Movement, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT m.id, m.product_id, p.name, p.unit, m.kind, m.delta, m.price_paise, m.cost_paise, m.role,
		        m.created_at, COALESCE(m.pending_id, 0), `+isUndone+`
		 FROM movements m JOIN products p ON p.id = m.product_id
		 WHERE m.shop_id = ? AND m.happened_on = ? AND m.kind != ?
		 ORDER BY m.created_at DESC, m.id DESC`, shopID, string(day), string(model.MoveUndo))
	if err != nil {
		return nil, fmt.Errorf("movements on: %w", err)
	}
	defer rows.Close()
	var out []Movement
	for rows.Next() {
		var m Movement
		var unit, kind, role string
		var created int64
		if err := rows.Scan(&m.ID, &m.ProductID, &m.ProductName, &unit, &kind, &m.Delta,
			&m.PricePaise, &m.CostPaise, &role, &created, &m.PendingID, &m.Undone); err != nil {
			return nil, err
		}
		if m.Unit, err = model.ParseUnit(unit); err != nil {
			return nil, err
		}
		if m.Kind, err = model.ParseMovementKind(kind); err != nil {
			return nil, err
		}
		if m.Role, err = model.ParseRole(role); err != nil {
			return nil, err
		}
		m.CreatedAt = time.Unix(created, 0)
		out = append(out, m)
	}
	return out, rows.Err()
}
