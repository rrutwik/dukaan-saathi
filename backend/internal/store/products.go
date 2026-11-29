package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"hackos/internal/ledger"
	"hackos/internal/model"
)

// Product is one item the shop sells, with its live batches.
type Product struct {
	ID         int64
	Name       string
	NameHi     string // Devanagari name for speech; may be empty
	Unit       model.Unit
	MRPPaise   int64      // current MRP per display unit
	CostPaise  int64      // usual cost per display unit
	LowStockAt int64      // base units
	SupplierID int64      // 0 when none
	CountedOn  model.Date // last weekly recount; "" for never
	Aliases    []string
	Batches    []ledger.Batch // qty > 0 only
}

// Stock is the total across batches, expired included.
func (p Product) Stock() int64 { return p.Ledger().Stock() }

// Sellable is the stock that is not expired.
func (p Product) Sellable(today model.Date) int64 { return p.Ledger().Sellable(today) }

// IsLow reports whether sellable stock has reached the low-stock level.
func (p Product) IsLow(today model.Date) bool { return p.Sellable(today) <= p.LowStockAt }

// Ledger converts to the ledger's view of the product.
func (p Product) Ledger() ledger.Product {
	return ledger.Product{ID: p.ID, Unit: p.Unit, MRPPaise: p.MRPPaise, CostPaise: p.CostPaise, Batches: p.Batches}
}

// Supplier is a distributor the shop orders from.
type Supplier struct {
	ID         int64
	Name       string
	LeadDays   int // days from order to delivery
	ReturnDays int // accepts returns only while at least this many days remain before expiry
}

// querier is satisfied by both *sql.DB and *sql.Tx.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

const productColumns = `id, name, name_hi, unit, mrp_paise, cost_paise, low_stock_at, COALESCE(supplier_id, 0), counted_on`

func scanProduct(row interface{ Scan(...any) error }) (Product, error) {
	var p Product
	var unit, counted string
	if err := row.Scan(&p.ID, &p.Name, &p.NameHi, &unit, &p.MRPPaise, &p.CostPaise, &p.LowStockAt,
		&p.SupplierID, &counted); err != nil {
		return Product{}, err
	}
	p.CountedOn = model.Date(counted)
	u, err := model.ParseUnit(unit)
	if err != nil {
		return Product{}, err
	}
	p.Unit = u
	return p, nil
}

// ListProducts returns every product in the shop, sorted by name, with
// aliases and live batches.
func (s *Store) ListProducts(ctx context.Context, shopID string) ([]Product, error) {
	return loadProducts(ctx, s.db, shopID)
}

func loadProducts(ctx context.Context, q querier, shopID string) ([]Product, error) {
	rows, err := q.QueryContext(ctx,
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

	aliasRows, err := q.QueryContext(ctx,
		`SELECT product_id, alias FROM aliases WHERE shop_id = ? ORDER BY alias`, shopID)
	if err != nil {
		return nil, fmt.Errorf("list aliases: %w", err)
	}
	for aliasRows.Next() {
		var id int64
		var alias string
		if err := aliasRows.Scan(&id, &alias); err != nil {
			aliasRows.Close()
			return nil, fmt.Errorf("scan alias: %w", err)
		}
		if i, ok := index[id]; ok {
			products[i].Aliases = append(products[i].Aliases, alias)
		}
	}
	aliasRows.Close()
	if err := aliasRows.Err(); err != nil {
		return nil, err
	}

	batchRows, err := q.QueryContext(ctx,
		`SELECT id, product_id, qty, mrp_paise, cost_paise, expires_on, received_at
		 FROM batches WHERE shop_id = ? AND qty > 0 ORDER BY id`, shopID)
	if err != nil {
		return nil, fmt.Errorf("list batches: %w", err)
	}
	defer batchRows.Close()
	for batchRows.Next() {
		var b ledger.Batch
		var productID, receivedAt int64
		var expires string
		if err := batchRows.Scan(&b.ID, &productID, &b.Qty, &b.MRPPaise, &b.CostPaise, &expires, &receivedAt); err != nil {
			return nil, fmt.Errorf("scan batch: %w", err)
		}
		b.ExpiresOn = model.Date(expires)
		b.ReceivedAt = time.Unix(receivedAt, 0)
		if i, ok := index[productID]; ok {
			products[i].Batches = append(products[i].Batches, b)
		}
	}
	return products, batchRows.Err()
}

// GetProduct loads one product with aliases and batches.
func (s *Store) GetProduct(ctx context.Context, shopID string, id int64) (Product, error) {
	products, err := s.ListProducts(ctx, shopID)
	if err != nil {
		return Product{}, err
	}
	for _, p := range products {
		if p.ID == id {
			return p, nil
		}
	}
	return Product{}, ErrNotFound
}

// ListSuppliers returns the shop's suppliers by id.
func (s *Store) ListSuppliers(ctx context.Context, shopID string) (map[int64]Supplier, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, lead_days, return_days FROM suppliers WHERE shop_id = ?`, shopID)
	if err != nil {
		return nil, fmt.Errorf("list suppliers: %w", err)
	}
	defer rows.Close()
	out := map[int64]Supplier{}
	for rows.Next() {
		var sup Supplier
		if err := rows.Scan(&sup.ID, &sup.Name, &sup.LeadDays, &sup.ReturnDays); err != nil {
			return nil, err
		}
		out[sup.ID] = sup
	}
	return out, rows.Err()
}

// ProductUpdate holds the product fields an owner may edit. Nil = unchanged.
type ProductUpdate struct {
	MRPPaise   *int64
	CostPaise  *int64
	LowStockAt *int64 // base units
}

// UpdateProduct applies an owner's edit to a product's defaults.
func (s *Store) UpdateProduct(ctx context.Context, shopID string, id int64, upd ProductUpdate) (Product, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if err := productExists(ctx, tx, shopID, id); err != nil {
			return err
		}
		for col, v := range map[string]*int64{
			"mrp_paise": upd.MRPPaise, "cost_paise": upd.CostPaise, "low_stock_at": upd.LowStockAt,
		} {
			if v == nil {
				continue
			}
			if _, err := tx.ExecContext(ctx,
				`UPDATE products SET `+col+` = ? WHERE shop_id = ? AND id = ?`, *v, shopID, id); err != nil {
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

// BatchUpdate holds the batch fields an owner may edit. Nil = unchanged.
type BatchUpdate struct {
	Qty       *int64 // base units; a recount, logged as an edit movement
	MRPPaise  *int64
	CostPaise *int64
	ExpiresOn *model.Date // "" clears the expiry
}

// BatchUnit returns the unit of the product a batch belongs to, so an edit
// in display units can be converted.
func (s *Store) BatchUnit(ctx context.Context, shopID string, batchID int64) (model.Unit, error) {
	var unit string
	err := s.db.QueryRowContext(ctx,
		`SELECT p.unit FROM batches b JOIN products p ON p.id = b.product_id
		 WHERE b.shop_id = ? AND b.id = ?`, shopID, batchID).Scan(&unit)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("batch unit: %w", err)
	}
	return model.ParseUnit(unit)
}

// UpdateBatch applies an owner's edit to one batch and returns its product.
func (s *Store) UpdateBatch(ctx context.Context, shopID string, batchID int64, upd BatchUpdate,
	role model.Role, now time.Time) (Product, error) {
	var productID int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var qty, cost int64
		err := tx.QueryRowContext(ctx,
			`SELECT product_id, qty, cost_paise FROM batches WHERE shop_id = ? AND id = ?`,
			shopID, batchID).Scan(&productID, &qty, &cost)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if upd.Qty != nil && *upd.Qty != qty {
			if _, err := tx.ExecContext(ctx, `UPDATE batches SET qty = ? WHERE id = ?`, *upd.Qty, batchID); err != nil {
				return err
			}
			if err := insertMovement(ctx, tx, movement{
				shopID: shopID, productID: productID, batchID: batchID, kind: model.MoveEdit,
				delta: *upd.Qty - qty, costPaise: cost, role: role, on: model.Today(now), at: now,
			}); err != nil {
				return err
			}
		}
		if upd.MRPPaise != nil {
			if _, err := tx.ExecContext(ctx, `UPDATE batches SET mrp_paise = ? WHERE id = ?`, *upd.MRPPaise, batchID); err != nil {
				return err
			}
		}
		if upd.CostPaise != nil {
			if _, err := tx.ExecContext(ctx, `UPDATE batches SET cost_paise = ? WHERE id = ?`, *upd.CostPaise, batchID); err != nil {
				return err
			}
		}
		if upd.ExpiresOn != nil {
			if _, err := tx.ExecContext(ctx, `UPDATE batches SET expires_on = ? WHERE id = ?`, string(*upd.ExpiresOn), batchID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Product{}, err
	}
	return s.GetProduct(ctx, shopID, productID)
}

func productExists(ctx context.Context, q querier, shopID string, id int64) error {
	var n int
	if err := q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM products WHERE shop_id = ? AND id = ?`, shopID, id).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

type movement struct {
	shopID     string
	productID  int64
	batchID    int64 // 0 = none
	kind       model.MovementKind
	delta      int64
	pricePaise int64
	costPaise  int64
	role       model.Role
	transcript string
	on         model.Date
	at         time.Time
	pendingID  int64 // the confirmed change it came from; 0 = none
	undoOf     int64 // the movement an undo reverses; 0 = none
}

// nullID stores 0 as NULL.
func nullID(id int64) any {
	if id > 0 {
		return id
	}
	return nil
}

func insertMovement(ctx context.Context, tx *sql.Tx, m movement) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO movements (shop_id, product_id, batch_id, kind, delta, price_paise, cost_paise,
		                        role, transcript, happened_on, created_at, pending_id, undo_of)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.shopID, m.productID, nullID(m.batchID), string(m.kind), m.delta, m.pricePaise, m.costPaise,
		string(m.role), m.transcript, string(m.on), m.at.Unix(), nullID(m.pendingID), nullID(m.undoOf))
	if err != nil {
		return fmt.Errorf("insert movement: %w", err)
	}
	return nil
}
