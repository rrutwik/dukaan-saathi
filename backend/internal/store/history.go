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

// SalesSince returns daily sales totals per product from since to today.
func (s *Store) SalesSince(ctx context.Context, shopID string, since model.Date) ([]Sale, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT product_id, -SUM(delta), happened_on FROM movements
		 WHERE shop_id = ? AND kind = ? AND happened_on >= ?
		 GROUP BY product_id, happened_on`,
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
}

// MovementsOn returns the movements that happened on day, newest first.
func (s *Store) MovementsOn(ctx context.Context, shopID string, day model.Date) ([]Movement, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT m.id, m.product_id, p.name, p.unit, m.kind, m.delta, m.price_paise, m.cost_paise, m.role, m.created_at
		 FROM movements m JOIN products p ON p.id = m.product_id
		 WHERE m.shop_id = ? AND m.happened_on = ?
		 ORDER BY m.created_at DESC, m.id DESC`, shopID, string(day))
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
			&m.PricePaise, &m.CostPaise, &role, &created); err != nil {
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
