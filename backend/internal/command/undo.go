package command

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"hackos/internal/model"
	"hackos/internal/store"
)

const (
	// recountEveryDays: a fast seller is due for a shelf count after this long.
	recountEveryDays = 7
	// recountListSize caps the weekly list, so the count takes a few minutes.
	recountListSize = 8
)

// Undo takes back a change saved in the last store.UndoWindow.
func (s *Service) Undo(ctx context.Context, shopID string, role model.Role, id int64) (Reply, error) {
	u, err := s.Store.UndoPending(ctx, shopID, id, role, time.Now())
	w, werr := s.writerFor(ctx, shopID, u.Pending.Lang)
	if werr != nil {
		return Reply{}, werr
	}
	var used *store.StockUsedError
	switch {
	case errors.Is(err, store.ErrAlreadyUndone):
		return w.reply(ReplyClarify, tAlreadyUndone()), nil
	case errors.Is(err, store.ErrUndoTooLate), errors.Is(err, store.ErrNotFound):
		return w.reply(ReplyClarify, tUndoTooLate()), nil
	case errors.Is(err, store.ErrUndoNotAllowed):
		return w.reply(ReplyClarify, tUndoOwnerOnly()), nil
	case errors.As(err, &used):
		p, perr := s.Store.GetProduct(ctx, shopID, used.ProductID)
		if perr != nil {
			return Reply{}, perr
		}
		return w.reply(ReplyClarify, tUndoUsed(p)), nil
	case err != nil:
		return Reply{}, err
	}

	today := model.Today(time.Now())
	f := w.displayForm()
	var done []doneProduct
	var items []Item
	seen := map[int64]bool{}
	for _, step := range u.Pending.Steps {
		p, ok := u.Products[step.ProductID]
		if !ok || seen[p.ID] {
			continue
		}
		seen[p.ID] = true
		done = append(done, doneProduct{product: p, sellable: p.Sellable(today)})
		items = append(items, Item{
			Name:   p.Name,
			Before: amount(u.Before[p.ID], p.Unit, f),
			After:  amount(p.Stock(), p.Unit, f),
			Low:    p.IsLow(today),
		})
	}
	r := w.reply(ReplyAnswer, tUndone(done))
	r.Items = items
	return r, nil
}

// RecountDue lists which of the shop's recountListSize fastest sellers
// weren't counted in the last recountEveryDays, fastest first, with their
// sales per day. Fast sellers drift most from missed sales, so a short
// weekly count catches it. The set is the fastest sellers overall, not the
// fastest uncounted ones, so once they are counted the list is empty until
// next week instead of moving on to slower products.
func (s *Service) RecountDue(ctx context.Context, shopID string) ([]store.Product, map[int64]float64, error) {
	products, err := s.Store.ListProducts(ctx, shopID)
	if err != nil {
		return nil, nil, err
	}
	speeds, err := s.PerDay(ctx, shopID)
	if err != nil {
		return nil, nil, err
	}
	var selling []store.Product
	for _, p := range products {
		if speeds[p.ID] > 0 {
			selling = append(selling, p)
		}
	}
	slices.SortStableFunc(selling, func(a, b store.Product) int {
		// Fastest first, by display units per day across units.
		return cmp.Compare(speeds[b.ID]/float64(b.Unit.BaseFactor()), speeds[a.ID]/float64(a.Unit.BaseFactor()))
	})
	since := model.Today(time.Now()).AddDays(-recountEveryDays)
	var due []store.Product
	for _, p := range selling[:min(len(selling), recountListSize)] {
		if p.CountedOn <= since {
			due = append(due, p)
		}
	}
	return due, speeds, nil
}
