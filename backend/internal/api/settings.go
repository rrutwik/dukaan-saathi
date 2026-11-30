package api

import (
	"errors"
	"fmt"
	"net/http"
	"time"
	"unicode/utf8"

	"hackos/internal/match"
	"hackos/internal/model"
	"hackos/internal/shop"
	"hackos/internal/store"
)

const (
	// minNicknameRunes and maxNicknameRunes bound a nickname ("laal sabun").
	minNicknameRunes = 2
	maxNicknameRunes = 40
)

type settingsRequest struct {
	ReplyLanguage string `json:"reply_language"`
}

// updateSettings saves the reply language. Both roles may change it: it is
// how the app talks, not a business decision.
func (a *API) updateSettings(w http.ResponseWriter, r *http.Request) {
	var req settingsRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	rl, err := model.ParseReplyLanguage(req.ReplyLanguage)
	if err != nil {
		writeError(w, http.StatusBadRequest, "unknown reply language")
		return
	}
	if err := a.store.SetReplyLanguage(r.Context(), shop.FromContext(r.Context()), rl); err != nil {
		a.internal(w, "set reply language", err)
		return
	}
	a.session(w, r)
}

type nicknameJSON struct {
	ID        int64  `json:"id"`
	ProductID int64  `json:"product_id"`
	Product   string `json:"product"`
	Alias     string `json:"alias"`
}

func (a *API) listNicknames(w http.ResponseWriter, r *http.Request) {
	ns, err := a.store.ListNicknames(r.Context(), shop.FromContext(r.Context()))
	if err != nil {
		a.internal(w, "list nicknames", err)
		return
	}
	out := make([]nicknameJSON, len(ns))
	for i, n := range ns {
		out[i] = nicknameJSON{ID: n.ID, ProductID: n.ProductID, Product: n.Product, Alias: n.Alias}
	}
	writeJSON(w, http.StatusOK, out)
}

type nicknameRequest struct {
	ProductID int64  `json:"product_id"`
	Alias     string `json:"alias"`
}

// addNickname gives a product the owner's own name for it. A name that
// already means another product is refused, so a command never becomes
// ambiguous without the owner knowing.
func (a *API) addNickname(w http.ResponseWriter, r *http.Request) {
	if !a.requireOwner(w, r) {
		return
	}
	var req nicknameRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	alias := match.Clean(req.Alias)
	if n := utf8.RuneCountInString(alias); n < minNicknameRunes || n > maxNicknameRunes {
		writeError(w, http.StatusBadRequest, "A nickname needs 2 to 40 letters.")
		return
	}
	ctx := r.Context()
	shopID := shop.FromContext(ctx)
	products, err := a.store.ListProducts(ctx, shopID)
	if err != nil {
		a.internal(w, "list products", err)
		return
	}
	entries := make([]match.Entry, len(products))
	names := make(map[int64]string, len(products))
	for i, p := range products {
		entries[i] = match.Entry{ID: p.ID, Name: p.Name, NameHi: p.NameHi, Aliases: p.Aliases}
		names[p.ID] = p.Name
	}
	// A name that a command would already find (exactly, by its words, or
	// with a typo) adds nothing for that product and makes others ambiguous.
	if ids := match.Find(entries, alias); len(ids) > 0 {
		id := ids[0]
		for _, other := range ids {
			if other != req.ProductID {
				id = other
			}
		}
		msg := fmt.Sprintf("“%s” already means %s.", alias, names[id])
		if id == req.ProductID {
			msg = fmt.Sprintf("“%s” already finds %s.", alias, names[id])
		}
		writeError(w, http.StatusConflict, msg)
		return
	}
	switch err := a.store.AddNickname(ctx, shopID, req.ProductID, alias); {
	case errors.Is(err, store.ErrDuplicate):
		writeError(w, http.StatusConflict, fmt.Sprintf("%s is already known as “%s”.", names[req.ProductID], alias))
		return
	case err != nil:
		a.internal(w, "add nickname", err)
		return
	}
	a.listNicknames(w, r)
}

func (a *API) deleteNickname(w http.ResponseWriter, r *http.Request) {
	if !a.requireOwner(w, r) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := a.store.DeleteNickname(r.Context(), shop.FromContext(r.Context()), id); err != nil {
		a.internal(w, "delete nickname", err)
		return
	}
	a.listNicknames(w, r)
}

// recountDue lists the fast sellers due for the weekly shelf count.
func (a *API) recountDue(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	due, speeds, err := a.commands.RecountDue(ctx, shop.FromContext(ctx))
	if err != nil {
		a.internal(w, "recount list", err)
		return
	}
	today := model.Today(time.Now())
	out := make([]productJSON, len(due))
	for i, p := range due {
		out[i] = toProductJSON(p, speeds[p.ID], today)
	}
	writeJSON(w, http.StatusOK, out)
}

type countRequest struct {
	Qty float64 `json:"qty"` // display units counted on the shelf
}

// countProduct saves a shelf count for the whole product.
func (a *API) countProduct(w http.ResponseWriter, r *http.Request) {
	if !a.requireOwner(w, r) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req countRequest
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
	if !validQuantity(req.Qty, current.Unit) {
		writeError(w, http.StatusBadRequest, "bad quantity")
		return
	}
	p, err := a.store.RecountProduct(ctx, shopID, id, toBase(req.Qty, current.Unit), model.RoleOwner, time.Now())
	if err != nil {
		a.internal(w, "recount", err)
		return
	}
	a.writeProduct(w, r, p)
}

func (a *API) undoPending(w http.ResponseWriter, r *http.Request) {
	role, ok := readRole(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	reply, err := a.commands.Undo(r.Context(), shop.FromContext(r.Context()), role, id)
	if err != nil {
		a.internal(w, "undo", err)
		return
	}
	a.logDecision(r, decisionUndo, id, reply)
	writeJSON(w, http.StatusOK, reply)
}
