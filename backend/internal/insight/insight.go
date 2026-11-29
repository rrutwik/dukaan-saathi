// Package insight turns stock and sales history into suggestions with
// reasons: what to reorder, what will expire unsold, what isn't selling,
// and how today went. Everything is computed here in Go from real data;
// the LLM is never asked for numbers.
package insight

import (
	"math"
	"slices"

	"hackos/internal/ledger"
	"hackos/internal/model"
	"hackos/internal/store"
)

const (
	// speedWindowDays of sales give the usual sales per day.
	speedWindowDays = 14
	// reorderBufferDays is added to delivery time: reorder while there is
	// still this much slack.
	reorderBufferDays = 2
	// coverDays is how many days of sales an order should cover after it arrives.
	coverDays = 7
	// defaultLeadDays is used when a product has no supplier.
	defaultLeadDays = 2
	// discountWithinDays: stock this close to expiry should be discounted.
	discountWithinDays = 7
	// expiryHorizonDays: batches expiring later than this are not flagged.
	expiryHorizonDays = 60
	// deadStockDays without a sale makes stock "dead".
	deadStockDays = 21
	// reorderMultipleOfLow is the order size for a low item that isn't selling.
	reorderMultipleOfLow = 2
)

// HistoryDays is how many past days of sales Input.Sales must cover.
const HistoryDays = max(speedWindowDays, deadStockDays)

// Input is everything the suggestions are computed from.
type Input struct {
	Products  []store.Product
	Suppliers map[int64]store.Supplier
	Sales     []store.Sale // at least HistoryDays back
	Today     model.Date
}

// PerDay returns each product's usual sales, in base units per day, over
// the last speedWindowDays full days. Today is left out: a big sale just
// recorded would otherwise inflate the speed and trigger a reorder.
func PerDay(sales []store.Sale, today model.Date) map[int64]float64 {
	from := today.AddDays(-speedWindowDays)
	out := map[int64]float64{}
	for _, s := range sales {
		if s.On >= from && s.On < today {
			out[s.ProductID] += float64(s.Qty)
		}
	}
	for id := range out {
		out[id] /= speedWindowDays
	}
	return out
}

// DaysLeft is how long sellable stock lasts at perDay; -1 when not selling.
func DaysLeft(sellable int64, perDay float64) float64 {
	if perDay <= 0 {
		return -1
	}
	return float64(sellable) / perDay
}

func (in Input) supplier(p store.Product) *store.Supplier {
	if s, ok := in.Suppliers[p.SupplierID]; ok {
		return &s
	}
	return nil
}

// Reorder is a suggestion to order a product.
type Reorder struct {
	Product  store.Product
	Supplier *store.Supplier
	PerDay   float64 // base units per day
	DaysLeft float64 // -1 when not selling
	Sellable int64   // base units
	Qty      int64   // suggested order, base units, whole display units
	Low      bool    // at or below the low-stock level
}

// Reorders lists products to order, most urgent first. A product qualifies
// when it is at its low-stock level, or will run out before an order placed
// now could arrive plus a small buffer.
func Reorders(in Input) []Reorder {
	speeds := PerDay(in.Sales, in.Today)
	var out []Reorder
	for _, p := range in.Products {
		sup := in.supplier(p)
		lead := defaultLeadDays
		if sup != nil {
			lead = sup.LeadDays
		}
		sellable := p.Sellable(in.Today)
		perDay := speeds[p.ID]
		left := DaysLeft(sellable, perDay)
		low := sellable <= p.LowStockAt
		soon := left >= 0 && left <= float64(lead+reorderBufferDays)
		if !low && !soon {
			continue
		}
		need := perDay*float64(lead+coverDays) - float64(sellable)
		if perDay == 0 {
			need = float64(p.LowStockAt*reorderMultipleOfLow - sellable)
		}
		qty := roundUpToDisplay(need, p.Unit)
		if qty <= 0 {
			continue
		}
		out = append(out, Reorder{
			Product: p, Supplier: sup, PerDay: perDay, DaysLeft: left, Sellable: sellable, Qty: qty, Low: low,
		})
	}
	slices.SortStableFunc(out, func(a, b Reorder) int { return compareUrgency(a.DaysLeft, b.DaysLeft) })
	return out
}

// Action is what to do about stock at risk of expiring.
type Action string

const (
	// ActRemove: already expired; take it off the shelf and claim it.
	ActRemove Action = "remove"
	// ActDiscount: expires within a week and won't sell in time.
	ActDiscount Action = "discount"
	// ActReturn: won't sell in time, and the supplier still accepts returns.
	ActReturn Action = "return"
	// ActSellFirst: won't sell in time at the usual pace; push it first.
	ActSellFirst Action = "sell_first"
)

// ExpiryRisk is one batch that is expired or projected to expire unsold.
type ExpiryRisk struct {
	Product     store.Product
	Batch       ledger.Batch
	DaysLeft    int   // days until expiry; negative when expired
	AtRisk      int64 // base units projected unsold by expiry
	AtRiskPaise int64 // at cost
	Action      Action
	Supplier    *store.Supplier
}

// ExpiryRisks projects sales over each product's batches in the order they
// will be sold (first expiry first) and flags the stock that won't sell
// before its expiry. Expired batches come first, then the soonest expiry.
func ExpiryRisks(in Input) []ExpiryRisk {
	speeds := PerDay(in.Sales, in.Today)
	var out []ExpiryRisk
	for _, p := range in.Products {
		sup := in.supplier(p)
		for _, b := range p.Batches {
			if b.Qty > 0 && b.Expired(in.Today) {
				out = append(out, ExpiryRisk{
					Product: p, Batch: b, DaysLeft: in.Today.DaysUntil(b.ExpiresOn), AtRisk: b.Qty,
					AtRiskPaise: model.Money(b.Qty, b.CostPaise, p.Unit), Action: ActRemove, Supplier: sup,
				})
			}
		}

		perDay := speeds[p.ID]
		soldBefore := 0.0 // units expected to sell from earlier batches
		for _, i := range ledger.SellOrder(p.Batches, in.Today) {
			b := p.Batches[i]
			if b.ExpiresOn == "" {
				break // no-expiry batches sort last
			}
			days := in.Today.DaysUntil(b.ExpiresOn)
			// The expiry day itself is still a selling day.
			capacity := perDay*float64(days+1) - soldBefore
			sold := min(float64(b.Qty), max(0, math.Floor(capacity)))
			soldBefore += sold
			left := b.Qty - int64(sold)
			if left <= 0 || days > expiryHorizonDays {
				continue
			}
			action := ActSellFirst
			switch {
			case days <= discountWithinDays:
				action = ActDiscount
			case sup != nil && days >= sup.ReturnDays:
				action = ActReturn
			}
			out = append(out, ExpiryRisk{
				Product: p, Batch: b, DaysLeft: days, AtRisk: left,
				AtRiskPaise: model.Money(left, b.CostPaise, p.Unit), Action: action, Supplier: sup,
			})
		}
	}
	slices.SortStableFunc(out, func(a, b ExpiryRisk) int { return a.DaysLeft - b.DaysLeft })
	return out
}

// Dead is stock that hasn't sold for deadStockDays.
type Dead struct {
	Product store.Product
	Paise   int64 // money tied up, at cost
	Days    int   // the window with no sales
}

// DeadStock lists products with stock but no sales in the window, most
// money tied up first. Products received within the window are skipped:
// they haven't had a chance to sell yet.
func DeadStock(in Input) []Dead {
	from := in.Today.AddDays(-(deadStockDays - 1))
	sold := map[int64]bool{}
	for _, s := range in.Sales {
		if s.On >= from {
			sold[s.ProductID] = true
		}
	}
	var out []Dead
	for _, p := range in.Products {
		if sold[p.ID] || p.Stock() == 0 {
			continue
		}
		var paise int64
		recent := false
		for _, b := range p.Batches {
			paise += model.Money(b.Qty, b.CostPaise, p.Unit)
			if model.Today(b.ReceivedAt) >= from {
				recent = true
			}
		}
		if recent {
			continue
		}
		out = append(out, Dead{Product: p, Paise: paise, Days: deadStockDays})
	}
	slices.SortStableFunc(out, func(a, b Dead) int { return int(b.Paise - a.Paise) })
	return out
}

// SellFirst is the order to sell a product's batches in, and why.
type SellFirst struct {
	Product store.Product
	Order   []ledger.Batch // sellable, in sell order
	Expired []ledger.Batch // must not be sold
}

// SellOrderFor explains which of a product's batches to sell first.
func SellOrderFor(p store.Product, today model.Date) SellFirst {
	out := SellFirst{Product: p}
	for _, i := range ledger.SellOrder(p.Batches, today) {
		out.Order = append(out.Order, p.Batches[i])
	}
	for _, b := range p.Batches {
		if b.Qty > 0 && b.Expired(today) {
			out.Expired = append(out.Expired, b)
		}
	}
	return out
}

// Day summarises one day's movements.
type Day struct {
	Sales        int // sale entries
	RevenuePaise int64
	ProfitPaise  int64 // revenue minus the cost of the batches sold
	Received     int   // delivery entries
	Discarded    int   // discard entries
	LossPaise    int64 // discarded stock at cost
	// BelowCost names the products sold for less than their cost today,
	// often a delivery saved with the total price as the cost per unit.
	BelowCost []string
}

// Summarize totals one day's movements.
func Summarize(ms []store.Movement) Day {
	var d Day
	for _, m := range ms {
		if m.Undone {
			continue
		}
		switch m.Kind {
		case model.MoveSale:
			qty := -m.Delta
			revenue := model.Money(qty, m.PricePaise, m.Unit)
			d.Sales++
			d.RevenuePaise += revenue
			d.ProfitPaise += revenue - model.Money(qty, m.CostPaise, m.Unit)
			if m.PricePaise < m.CostPaise && !slices.Contains(d.BelowCost, m.ProductName) {
				d.BelowCost = append(d.BelowCost, m.ProductName)
			}
		case model.MoveReceived:
			d.Received++
		case model.MoveDiscard:
			d.Discarded++
			d.LossPaise += model.Money(-m.Delta, m.CostPaise, m.Unit)
		}
	}
	return d
}

// roundUpToDisplay rounds base units up to whole display units (1 kg, 1 packet).
func roundUpToDisplay(base float64, u model.Unit) int64 {
	if base <= 0 {
		return 0
	}
	f := float64(u.BaseFactor())
	return int64(math.Ceil(base/f) * f)
}

// compareUrgency orders days-left ascending, with "not selling" (-1) last.
func compareUrgency(a, b float64) int {
	switch {
	case a < 0 && b < 0:
		return 0
	case a < 0:
		return 1
	case b < 0:
		return -1
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
