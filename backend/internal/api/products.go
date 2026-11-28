package api

import (
	"math"
	"net/http"
	"time"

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

// productJSON shows quantities in display units (kg, L, packets), so the
// client never deals with grams or millilitres.
type productJSON struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	NameHi     string     `json:"name_hi"`
	Unit       model.Unit `json:"unit"`
	Stock      float64    `json:"stock"`
	PricePaise int64      `json:"price_paise"`
	LowStockAt float64    `json:"low_stock_at"`
	Low        bool       `json:"low"`
	Aliases    []string   `json:"aliases"`
}

func toProductJSON(p store.Product) productJSON {
	aliases := p.Aliases
	if aliases == nil {
		aliases = []string{}
	}
	return productJSON{
		ID: p.ID, Name: p.Name, NameHi: p.NameHi, Unit: p.Unit,
		Stock:      toDisplay(p.Stock, p.Unit),
		PricePaise: p.PricePaise,
		LowStockAt: toDisplay(p.LowStockAt, p.Unit),
		Low:        p.IsLow(),
		Aliases:    aliases,
	}
}

func toDisplay(base int64, u model.Unit) float64 {
	return float64(base) / float64(u.BaseFactor())
}

func toBase(display float64, u model.Unit) int64 {
	return int64(math.Round(display * float64(u.BaseFactor())))
}

func (a *API) listProducts(w http.ResponseWriter, r *http.Request) {
	products, err := a.store.ListProducts(r.Context(), shop.FromContext(r.Context()))
	if err != nil {
		a.internal(w, "list products", err)
		return
	}
	entries := make([]match.Entry, len(products))
	byID := make(map[int64]store.Product, len(products))
	for i, p := range products {
		entries[i] = match.Entry{ID: p.ID, Name: p.Name, NameHi: p.NameHi, Aliases: p.Aliases}
		byID[p.ID] = p
	}
	ids := match.Search(entries, r.URL.Query().Get("q"))
	out := make([]productJSON, len(ids))
	for i, id := range ids {
		out[i] = toProductJSON(byID[id])
	}
	writeJSON(w, http.StatusOK, out)
}

type productUpdateRequest struct {
	Stock      *float64 `json:"stock"`        // display units
	PricePaise *int64   `json:"price_paise"`  // paise
	LowStockAt *float64 `json:"low_stock_at"` // display units
}

func (a *API) updateProduct(w http.ResponseWriter, r *http.Request) {
	role, ok := readRole(w, r)
	if !ok {
		return
	}
	if role != model.RoleOwner {
		writeError(w, http.StatusForbidden, "only the owner can edit products")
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
	shopID := shop.FromContext(r.Context())
	current, err := a.store.GetProduct(r.Context(), shopID, id)
	if err != nil {
		a.internal(w, "get product", err)
		return
	}

	var upd store.ProductUpdate
	if req.Stock != nil {
		if !validQuantity(*req.Stock, current.Unit) {
			writeError(w, http.StatusBadRequest, "bad stock")
			return
		}
		v := toBase(*req.Stock, current.Unit)
		upd.Stock = &v
	}
	if req.LowStockAt != nil {
		if !validQuantity(*req.LowStockAt, current.Unit) {
			writeError(w, http.StatusBadRequest, "bad low-stock level")
			return
		}
		v := toBase(*req.LowStockAt, current.Unit)
		upd.LowStockAt = &v
	}
	if req.PricePaise != nil {
		if *req.PricePaise < 0 || *req.PricePaise > maxPricePaise {
			writeError(w, http.StatusBadRequest, "bad price")
			return
		}
		upd.PricePaise = req.PricePaise
	}

	p, err := a.store.UpdateProduct(r.Context(), shopID, id, upd, role, time.Now())
	if err != nil {
		a.internal(w, "update product", err)
		return
	}
	writeJSON(w, http.StatusOK, toProductJSON(p))
}

// validQuantity accepts non-negative amounts; counted units must be whole.
func validQuantity(v float64, u model.Unit) bool {
	if math.IsNaN(v) || v < 0 || v > maxDisplayQuantity {
		return false
	}
	return u.Dimension() != model.DimCount || v == math.Trunc(v)
}
