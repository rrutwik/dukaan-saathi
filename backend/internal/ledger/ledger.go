// Package ledger is the stock rulebook, as pure functions with no I/O.
// Apply simulates a list of steps against products and their batches. The
// same call builds the confirmation preview and, inside the confirm
// transaction, the final change, so what the user sees is what gets saved.
package ledger

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"hackos/internal/model"
)

// Batch is stock of one product at one MRP, cost and expiry.
type Batch struct {
	ID         int64      `json:"id"`  // < 0: created by this Apply, see NewBatchID
	Qty        int64      `json:"qty"` // base units
	MRPPaise   int64      `json:"mrp_paise"`
	CostPaise  int64      `json:"cost_paise"`
	ExpiresOn  model.Date `json:"expires_on"` // "" for none
	ReceivedAt time.Time  `json:"received_at"`
}

// Expired reports whether the batch is past its expiry. The expiry day
// itself is still sellable.
func (b Batch) Expired(today model.Date) bool { return b.ExpiresOn != "" && b.ExpiresOn < today }

// Product is what Apply needs to know about a product.
type Product struct {
	ID        int64
	Unit      model.Unit
	MRPPaise  int64 // current MRP, default for deliveries
	CostPaise int64 // usual cost, default for deliveries
	Batches   []Batch
}

// Stock is the total of all batches, expired ones included.
func (p Product) Stock() int64 {
	var n int64
	for _, b := range p.Batches {
		n += b.Qty
	}
	return n
}

// Sellable is the stock that is not expired.
func (p Product) Sellable(today model.Date) int64 {
	var n int64
	for _, b := range p.Batches {
		if !b.Expired(today) {
			n += b.Qty
		}
	}
	return n
}

// Step is one change the shopkeeper asked for.
type Step struct {
	Kind      model.MovementKind `json:"kind"` // sale, received or discard
	ProductID int64              `json:"product_id"`
	Qty       int64              `json:"qty"`        // base units, > 0
	SalePaise int64              `json:"sale_paise"` // sale price per display unit; 0 = each batch's MRP
	MRPPaise  int64              `json:"mrp_paise"`  // delivery MRP; 0 = product MRP
	CostPaise int64              `json:"cost_paise"` // delivery cost; 0 = product cost
	ExpiresOn model.Date         `json:"expires_on"` // delivery expiry; "" = none
	On        model.Date         `json:"on"`         // the day it happened
}

// Effect is one batch changed by one step. Each becomes a movement row.
type Effect struct {
	Step       int
	ProductID  int64
	BatchID    int64 // < 0 for a new batch
	Delta      int64 // base units
	PricePaise int64 // sale price, or cost for a delivery, per display unit
	CostPaise  int64 // the batch's cost per display unit
	MRPPaise   int64 // the batch's MRP
	ExpiresOn  model.Date
}

// StepResult summarises one step for the reply.
type StepResult struct {
	Before, After int64 // product stock, base units
	OldMRP        int64 // set when a delivery changed the product's MRP
	NewMRP        int64
}

// Result is the outcome of Apply.
type Result struct {
	Effects  []Effect
	Steps    []StepResult
	Products map[int64]Product // state after all steps
}

// NewBatchID is the temporary id of the n-th batch created by Apply.
func NewBatchID(n int) int64 { return -int64(n) - 1 }

// AboveMRPError: selling a packed item above its printed MRP is not
// allowed. Loose goods (kg, L) never raise it.
type AboveMRPError struct {
	Step                 int
	ProductID            int64
	PricePaise, MRPPaise int64
}

func (e *AboveMRPError) Error() string {
	return fmt.Sprintf("step %d: price %d above MRP %d", e.Step, e.PricePaise, e.MRPPaise)
}

// NotEnoughError: the step needs more stock than can be used.
type NotEnoughError struct {
	Step      int
	ProductID int64
	Wanted    int64 // base units
	Usable    int64 // sellable for a sale, all stock for a discard
	Expired   int64 // expired stock that a sale may not use
}

func (e *NotEnoughError) Error() string {
	return fmt.Sprintf("step %d: wanted %d, usable %d", e.Step, e.Wanted, e.Usable)
}

// UnknownProductError: a step names a product that isn't in the state,
// for example because it was deleted between preview and confirm.
type UnknownProductError struct{ ProductID int64 }

func (e *UnknownProductError) Error() string { return fmt.Sprintf("unknown product %d", e.ProductID) }

// Apply runs steps in order on a copy of products.
func Apply(products map[int64]Product, steps []Step, today model.Date) (Result, error) {
	state := clone(products)
	res := Result{Products: state}
	created := 0

	for i, s := range steps {
		p, ok := state[s.ProductID]
		if !ok {
			return Result{}, &UnknownProductError{ProductID: s.ProductID}
		}
		sr := StepResult{Before: p.Stock()}

		switch s.Kind {
		case model.MoveReceived:
			mrp := cmp.Or(s.MRPPaise, p.MRPPaise)
			cost := cmp.Or(s.CostPaise, p.CostPaise)
			loose := p.Unit.Loose()
			idx := slices.IndexFunc(p.Batches, func(b Batch) bool {
				// Loose goods have no printed MRP, so the rate doesn't split batches.
				sameMRP := loose || b.MRPPaise == mrp
				return b.Qty > 0 && sameMRP && b.CostPaise == cost && b.ExpiresOn == s.ExpiresOn
			})
			if idx < 0 {
				p.Batches = append(p.Batches, Batch{
					ID: NewBatchID(created), MRPPaise: mrp, CostPaise: cost,
					ExpiresOn: s.ExpiresOn, ReceivedAt: s.On.Time(),
				})
				created++
				idx = len(p.Batches) - 1
			}
			p.Batches[idx].Qty += s.Qty
			if loose {
				// One rate for all loose stock: the latest one.
				for j := range p.Batches {
					p.Batches[j].MRPPaise = mrp
				}
			}
			b := p.Batches[idx]
			res.Effects = append(res.Effects, Effect{
				Step: i, ProductID: p.ID, BatchID: b.ID, Delta: s.Qty,
				PricePaise: cost, CostPaise: cost, MRPPaise: mrp, ExpiresOn: b.ExpiresOn,
			})
			if mrp != p.MRPPaise {
				sr.OldMRP, sr.NewMRP = p.MRPPaise, mrp
				p.MRPPaise = mrp
			}
			p.CostPaise = cost

		case model.MoveSale:
			order := SellOrder(p.Batches, today)
			usable := sum(p.Batches, order)
			if usable < s.Qty {
				return Result{}, &NotEnoughError{
					Step: i, ProductID: p.ID, Wanted: s.Qty, Usable: usable, Expired: p.Stock() - usable,
				}
			}
			used := take(p.Batches, order, s.Qty)
			loose := p.Unit.Loose()
			// Printed MRP is a legal ceiling for packed goods only; loose
			// goods sell at whatever rate the shopkeeper says.
			if !loose {
				for _, u := range used {
					if s.SalePaise > p.Batches[u.index].MRPPaise {
						return Result{}, &AboveMRPError{
							Step: i, ProductID: p.ID, PricePaise: s.SalePaise, MRPPaise: p.Batches[u.index].MRPPaise,
						}
					}
				}
			}
			for _, u := range used {
				b := &p.Batches[u.index]
				b.Qty -= u.qty
				// Default price: the pack's own MRP, or today's rate for loose goods.
				defaultPrice := b.MRPPaise
				if loose {
					defaultPrice = p.MRPPaise
				}
				res.Effects = append(res.Effects, Effect{
					Step: i, ProductID: p.ID, BatchID: b.ID, Delta: -u.qty,
					PricePaise: cmp.Or(s.SalePaise, defaultPrice), CostPaise: b.CostPaise,
					MRPPaise: b.MRPPaise, ExpiresOn: b.ExpiresOn,
				})
			}

		case model.MoveDiscard:
			order := DiscardOrder(p.Batches, today)
			if usable := p.Stock(); usable < s.Qty {
				return Result{}, &NotEnoughError{Step: i, ProductID: p.ID, Wanted: s.Qty, Usable: usable}
			}
			for _, u := range take(p.Batches, order, s.Qty) {
				b := &p.Batches[u.index]
				b.Qty -= u.qty
				res.Effects = append(res.Effects, Effect{
					Step: i, ProductID: p.ID, BatchID: b.ID, Delta: -u.qty,
					CostPaise: b.CostPaise, MRPPaise: b.MRPPaise, ExpiresOn: b.ExpiresOn,
				})
			}

		default:
			return Result{}, fmt.Errorf("step %d: unsupported kind %q", i, s.Kind)
		}

		sr.After = p.Stock()
		res.Steps = append(res.Steps, sr)
		state[p.ID] = p
	}
	return res, nil
}

// Recount sets a product's stock to a counted total and returns the new
// state with one effect per batch changed (all with Step 0). A shortage is
// most likely unrecorded sales, so it is taken in sell order, then from
// expired stock. A surplus is most likely an unrecorded delivery, so it
// goes to the newest sellable batch, or a new batch at the product's MRP
// and cost when there is none.
func Recount(p Product, counted int64, today model.Date) (Product, []Effect) {
	p.Batches = slices.Clone(p.Batches)
	diff := counted - p.Stock()
	var effects []Effect
	effect := func(b Batch, delta int64) Effect {
		return Effect{
			ProductID: p.ID, BatchID: b.ID, Delta: delta,
			CostPaise: b.CostPaise, MRPPaise: b.MRPPaise, ExpiresOn: b.ExpiresOn,
		}
	}
	switch {
	case diff < 0:
		order := append(SellOrder(p.Batches, today), expiredOrder(p.Batches, today)...)
		for _, u := range take(p.Batches, order, -diff) {
			p.Batches[u.index].Qty -= u.qty
			effects = append(effects, effect(p.Batches[u.index], -u.qty))
		}
	case diff > 0:
		order := SellOrder(p.Batches, today)
		idx := -1
		for _, i := range order {
			if idx < 0 || p.Batches[i].ReceivedAt.After(p.Batches[idx].ReceivedAt) {
				idx = i
			}
		}
		if idx < 0 {
			p.Batches = append(p.Batches, Batch{
				ID: NewBatchID(0), MRPPaise: p.MRPPaise, CostPaise: p.CostPaise, ReceivedAt: today.Time(),
			})
			idx = len(p.Batches) - 1
		}
		p.Batches[idx].Qty += diff
		effects = append(effects, effect(p.Batches[idx], diff))
	}
	return p, effects
}

// SellOrder returns indexes of sellable batches in the order they should
// be sold: first expiry first (FEFO), batches without expiry last, then
// the oldest delivery, then the lower MRP (old-MRP stock goes first).
func SellOrder(batches []Batch, today model.Date) []int {
	var idx []int
	for i, b := range batches {
		if b.Qty > 0 && !b.Expired(today) {
			idx = append(idx, i)
		}
	}
	slices.SortStableFunc(idx, func(a, b int) int { return compareFEFO(batches[a], batches[b]) })
	return idx
}

// DiscardOrder returns expired batches first, then the sell order.
func DiscardOrder(batches []Batch, today model.Date) []int {
	return append(expiredOrder(batches, today), SellOrder(batches, today)...)
}

// expiredOrder returns indexes of expired batches, oldest expiry first.
func expiredOrder(batches []Batch, today model.Date) []int {
	var expired []int
	for i, b := range batches {
		if b.Qty > 0 && b.Expired(today) {
			expired = append(expired, i)
		}
	}
	slices.SortStableFunc(expired, func(a, b int) int { return compareFEFO(batches[a], batches[b]) })
	return expired
}

func compareFEFO(a, b Batch) int {
	switch {
	case a.ExpiresOn == "" && b.ExpiresOn != "":
		return 1
	case a.ExpiresOn != "" && b.ExpiresOn == "":
		return -1
	}
	return cmp.Or(
		cmp.Compare(a.ExpiresOn, b.ExpiresOn),
		a.ReceivedAt.Compare(b.ReceivedAt),
		cmp.Compare(a.MRPPaise, b.MRPPaise),
	)
}

type use struct {
	index int
	qty   int64
}

// take spreads qty over batches in order. The caller checks there is enough.
func take(batches []Batch, order []int, qty int64) []use {
	var out []use
	for _, i := range order {
		if qty == 0 {
			break
		}
		n := min(qty, batches[i].Qty)
		out = append(out, use{index: i, qty: n})
		qty -= n
	}
	return out
}

func sum(batches []Batch, order []int) int64 {
	var n int64
	for _, i := range order {
		n += batches[i].Qty
	}
	return n
}

func clone(products map[int64]Product) map[int64]Product {
	out := make(map[int64]Product, len(products))
	for id, p := range products {
		p.Batches = slices.Clone(p.Batches)
		out[id] = p
	}
	return out
}
