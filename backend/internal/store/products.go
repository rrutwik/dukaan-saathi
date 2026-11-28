package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"hackos/internal/model"
)

// Product is one item the shop sells.
type Product struct {
	ID         int64
	Name       string
	NameHi     string // Devanagari name for speech; may be empty
	Unit       model.Unit
	Stock      int64 // base units
	PricePaise int64 // per one display unit
	LowStockAt int64 // base units
	Aliases    []string
}

// IsLow reports whether the product has reached its low-stock level.
func (p Product) IsLow() bool { return p.Stock <= p.LowStockAt }

const productColumns = `id, name, name_hi, unit, stock, price_paise, low_stock_at`

type rowScanner interface{ Scan(dest ...any) error }

func scanProduct(row rowScanner) (Product, error) {
	var p Product
	var unit string
	if err := row.Scan(&p.ID, &p.Name, &p.NameHi, &unit, &p.Stock, &p.PricePaise, &p.LowStockAt); err != nil {
		return Product{}, err
	}
	u, err := model.ParseUnit(unit)
	if err != nil {
		return Product{}, err
	}
	p.Unit = u
	return p, nil
}

// ListProducts returns every product in the shop, sorted by name, with aliases.
func (s *Store) ListProducts(ctx context.Context, shopID string) ([]Product, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+productColumns+` FROM products WHERE shop_id = ? ORDER BY name COLLATE NOCASE`, shopID)
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	var products []Product
	index := map[int64]int{}
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan product: %w", err)
		}
		index[p.ID] = len(products)
		products = append(products, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	aliasRows, err := s.db.QueryContext(ctx,
		`SELECT product_id, alias FROM aliases WHERE shop_id = ? ORDER BY alias`, shopID)
	if err != nil {
		return nil, fmt.Errorf("list aliases: %w", err)
	}
	defer aliasRows.Close()
	for aliasRows.Next() {
		var id int64
		var alias string
		if err := aliasRows.Scan(&id, &alias); err != nil {
			return nil, fmt.Errorf("scan alias: %w", err)
		}
		if i, ok := index[id]; ok {
			products[i].Aliases = append(products[i].Aliases, alias)
		}
	}
	return products, aliasRows.Err()
}

// GetProduct loads one product with its aliases.
func (s *Store) GetProduct(ctx context.Context, shopID string, id int64) (Product, error) {
	p, err := scanProduct(s.db.QueryRowContext(ctx,
		`SELECT `+productColumns+` FROM products WHERE shop_id = ? AND id = ?`, shopID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Product{}, ErrNotFound
	}
	if err != nil {
		return Product{}, fmt.Errorf("get product: %w", err)
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT alias FROM aliases WHERE shop_id = ? AND product_id = ? ORDER BY alias`, shopID, id)
	if err != nil {
		return Product{}, fmt.Errorf("get aliases: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var alias string
		if err := rows.Scan(&alias); err != nil {
			return Product{}, err
		}
		p.Aliases = append(p.Aliases, alias)
	}
	return p, rows.Err()
}

// ProductUpdate holds the fields an owner may edit. Nil means unchanged.
type ProductUpdate struct {
	Stock      *int64 // base units
	PricePaise *int64
	LowStockAt *int64 // base units
}

// UpdateProduct applies an owner's edit. A stock change is logged as an
// edit movement in the same transaction.
func (s *Store) UpdateProduct(ctx context.Context, shopID string, id int64, upd ProductUpdate,
	role model.Role, now time.Time) (Product, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var stock int64
		err := tx.QueryRowContext(ctx,
			`SELECT stock FROM products WHERE shop_id = ? AND id = ?`, shopID, id).Scan(&stock)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if upd.Stock != nil && *upd.Stock != stock {
			if err := setStock(ctx, tx, shopID, id, *upd.Stock); err != nil {
				return err
			}
			if err := insertMovement(ctx, tx, movement{
				shopID: shopID, productID: id, kind: model.MoveEdit,
				delta: *upd.Stock - stock, stockAfter: *upd.Stock, role: role, at: now,
			}); err != nil {
				return err
			}
		}
		if upd.PricePaise != nil {
			if _, err := tx.ExecContext(ctx,
				`UPDATE products SET price_paise = ? WHERE shop_id = ? AND id = ?`,
				*upd.PricePaise, shopID, id); err != nil {
				return err
			}
		}
		if upd.LowStockAt != nil {
			if _, err := tx.ExecContext(ctx,
				`UPDATE products SET low_stock_at = ? WHERE shop_id = ? AND id = ?`,
				*upd.LowStockAt, shopID, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Product{}, err
	}
	return s.GetProduct(ctx, shopID, id)
}

func setStock(ctx context.Context, tx *sql.Tx, shopID string, id, stock int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE products SET stock = ? WHERE shop_id = ? AND id = ?`,
		stock, shopID, id)
	return err
}

type movement struct {
	shopID     string
	productID  int64
	kind       model.MovementKind
	delta      int64
	stockAfter int64
	role       model.Role
	transcript string
	at         time.Time
}

func insertMovement(ctx context.Context, tx *sql.Tx, m movement) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO movements (shop_id, product_id, kind, delta, stock_after, role, transcript, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		m.shopID, m.productID, string(m.kind), m.delta, m.stockAfter, string(m.role), m.transcript, m.at.Unix())
	if err != nil {
		return fmt.Errorf("insert movement: %w", err)
	}
	return nil
}
