package api

import (
	"math"
	"net/http"
	"time"

	"hackos/internal/ledger"
	"hackos/internal/match"
	"hackos/internal/model"
	"hackos/internal/shop"
	"hackos/internal/store"
)

const (
	// maxDisplayQuantity caps an edited stock or low-stock level, in display units.
	maxDisplayQuantity = 1_000_000
	// maxPricePaise caps an edited price (₹1,00,000).
	maxPricePaise = 10_000_000
)

// batchJSON is one batch, quantities in display units.
type batchJSON struct {
	ID           int64      `json:"id"`
	Qty          float64    `json:"qty"`
	MRPPaise     int64      `json:"mrp_paise"`
	CostPaise    int64      `json:"cost_paise"`
	ExpiresOn    model.Date `json:"expires_on"`               // "" for none
	DaysToExpiry *int       `json:"days_to_expiry,omitempty"` // negative when expired; absent without expiry
	Expired      bool       `json:"expired"`
}

// productJSON shows quantities in display units (kg, L, packets), so the
// client never deals with grams or millilitres.
type productJSON struct {
	ID         int64       `json:"id"`
	Name       string      `json:"name"`
	NameHi     string      `json:"name_hi"`
	Unit       model.Unit  `json:"unit"`
	Stock      float64     `json:"stock"`    // all batches
	Sellable   float64     `json:"sellable"` // not expired
	MRPPaise   int64       `json:"mrp_paise"`
	CostPaise  int64       `json:"cost_paise"`
	LowStockAt float64     `json:"low_stock_at"`
	Low        bool        `json:"low"`
	PerDay     float64     `json:"per_day"` // usual sales, display units per day
	Aliases    []string    `json:"aliases"`
	Batches    []batchJSON `json:"batches"` // sell order first, expired last
}

func toProductJSON(p store.Product, perDay float64, today model.Date) productJSON {
	aliases := p.Aliases
	if aliases == nil {
		aliases = []string{}
	}
	out := productJSON{
		ID: p.ID, Name: p.Name, NameHi: p.NameHi, Unit: p.Unit,
		Stock:      toDisplay(p.Stock(), p.Unit),
		Sellable:   toDisplay(p.Sellable(today), p.Unit),
		MRPPaise:   p.MRPPaise,
		CostPaise:  p.CostPaise,
		LowStockAt: toDisplay(p.LowStockAt, p.Unit),
		Low:        p.IsLow(today),
		PerDay:     perDay / float64(p.Unit.BaseFactor()),
		Aliases:    aliases,
		Batches:    []batchJSON{},
	}
	for _, i := range ledger.DiscardOrder(p.Batches, today) {
		out.Batches = append(out.Batches, toBatchJSON(p.Batches[i], p.Unit, today))
	}
	return out
}

func toBatchJSON(b ledger.Batch, u model.Unit, today model.Date) batchJSON {
	out := batchJSON{
		ID: b.ID, Qty: toDisplay(b.Qty, u), MRPPaise: b.MRPPaise, CostPaise: b.CostPaise,
		ExpiresOn: b.ExpiresOn, Expired: b.Expired(today),
	}
	if b.ExpiresOn != "" {
		days := today.DaysUntil(b.ExpiresOn)
		out.DaysToExpiry = &days
	}
	return out
}

func toDisplay(base int64, u model.Unit) float64 {
	return float64(base) / float64(u.BaseFactor())
}

func toBase(display float64, u model.Unit) int64 {
	return int64(math.Round(display * float64(u.BaseFactor())))
}

func (a *API) listProducts(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	shopID := shop.FromContext(ctx)
	products, err := a.store.ListProducts(ctx, shopID)
	if err != nil {
		a.internal(w, "list products", err)
		return
	}
	speeds, err := a.commands.PerDay(ctx, shopID)
	if err != nil {
		a.internal(w, "sales speed", err)
		return
	}
	entries := make([]match.Entry, len(products))
	byID := make(map[int64]store.Product, len(products))
	for i, p := range products {
		entries[i] = match.Entry{ID: p.ID, Name: p.Name, NameHi: p.NameHi, Aliases: p.Aliases}
		byID[p.ID] = p
	}
	today := model.Today(time.Now())
	ids := match.Search(entries, r.URL.Query().Get("q"))
	out := make([]productJSON, len(ids))
	for i, id := range ids {
		out[i] = toProductJSON(byID[id], speeds[id], today)
	}
	writeJSON(w, http.StatusOK, out)
}

type productUpdateRequest struct {
	MRPPaise   *int64   `json:"mrp_paise"`
	CostPaise  *int64   `json:"cost_paise"`
	LowStockAt *float64 `json:"low_stock_at"` // display units
}

func (a *API) updateProduct(w http.ResponseWriter, r *http.Request) {
	if !a.requireOwner(w, r) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req productUpdateRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	ctx := r.Context()
	shopID := shop.FromContext(ctx)
	current, err := a.store.GetProduct(ctx, shopID, id)
	if err != nil {
		a.internal(w, "get product", err)
		return
	}

	var upd store.ProductUpdate
	if req.LowStockAt != nil {
		if !validQuantity(*req.LowStockAt, current.Unit) {
			writeError(w, http.StatusBadRequest, "bad low-stock level")
			return
		}
		v := toBase(*req.LowStockAt, current.Unit)
		upd.LowStockAt = &v
	}
	if !validPrice(req.MRPPaise) || !validPrice(req.CostPaise) {
		writeError(w, http.StatusBadRequest, "bad price")
		return
	}
	upd.MRPPaise, upd.CostPaise = req.MRPPaise, req.CostPaise

	p, err := a.store.UpdateProduct(ctx, shopID, id, upd)
	if err != nil {
		a.internal(w, "update product", err)
		return
	}
	a.writeProduct(w, r, p)
}

type batchUpdateRequest struct {
	Qty       *float64 `json:"qty"` // display units; a recount
	MRPPaise  *int64   `json:"mrp_paise"`
	CostPaise *int64   `json:"cost_paise"`
	ExpiresOn *string  `json:"expires_on"` // YYYY-MM-DD, "" clears
}

func (a *API) updateBatch(w http.ResponseWriter, r *http.Request) {
	if !a.requireOwner(w, r) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req batchUpdateRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	ctx := r.Context()
	shopID := shop.FromContext(ctx)
	unit, err := a.store.BatchUnit(ctx, shopID, id)
	if err != nil {
		a.internal(w, "get batch", err)
		return
	}

	var upd store.BatchUpdate
	if req.Qty != nil {
		if !validQuantity(*req.Qty, unit) {
			writeError(w, http.StatusBadRequest, "bad quantity")
			return
		}
		v := toBase(*req.Qty, unit)
		upd.Qty = &v
	}
	if !validPrice(req.MRPPaise) || !validPrice(req.CostPaise) {
		writeError(w, http.StatusBadRequest, "bad price")
		return
	}
	upd.MRPPaise, upd.CostPaise = req.MRPPaise, req.CostPaise
	if req.ExpiresOn != nil {
		d := model.Date("")
		if *req.ExpiresOn != "" {
			if d, err = model.ParseDate(*req.ExpiresOn); err != nil {
				writeError(w, http.StatusBadRequest, "bad expiry date")
				return
			}
		}
		upd.ExpiresOn = &d
	}

	p, err := a.store.UpdateBatch(ctx, shopID, id, upd, model.RoleOwner, time.Now())
	if err != nil {
		a.internal(w, "update batch", err)
		return
	}
	a.writeProduct(w, r, p)
}

// writeProduct sends one product with its sales speed.
func (a *API) writeProduct(w http.ResponseWriter, r *http.Request, p store.Product) {
	speeds, err := a.commands.PerDay(r.Context(), shop.FromContext(r.Context()))
	if err != nil {
		a.internal(w, "sales speed", err)
		return
	}
	writeJSON(w, http.StatusOK, toProductJSON(p, speeds[p.ID], model.Today(time.Now())))
}

// requireOwner rejects helpers: only the owner edits products and batches.
func (a *API) requireOwner(w http.ResponseWriter, r *http.Request) bool {
	role, ok := readRole(w, r)
	if !ok {
		return false
	}
	if role != model.RoleOwner {
		writeError(w, http.StatusForbidden, "only the owner can edit products")
		return false
	}
	return true
}

// validQuantity accepts non-negative amounts; counted units must be whole.
func validQuantity(v float64, u model.Unit) bool {
	if math.IsNaN(v) || v < 0 || v > maxDisplayQuantity {
		return false
	}
	return u.Dimension() != model.DimCount || v == math.Trunc(v)
}

// validPrice accepts a missing price or one in range.
func validPrice(p *int64) bool {
	return p == nil || (*p >= 0 && *p <= maxPricePaise)
}
