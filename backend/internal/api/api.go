// Package api is the HTTP layer. nginx forwards /api/* here.
package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"hackos/internal/command"
	"hackos/internal/geo"
	"hackos/internal/insight"
	"hackos/internal/intent"
	"hackos/internal/model"
	"hackos/internal/reqlog"
	"hackos/internal/shop"
	"hackos/internal/store"
)

const (
	// maxJSONBytes bounds request bodies; commands and edits are tiny.
	maxJSONBytes = 64 << 10
	// maxCommandRunes bounds one typed or spoken command.
	maxCommandRunes = 300
	// roleHeader carries the Owner/Helper switch from the client.
	roleHeader = reqlog.RoleHeader
)

// decision is a tap on a confirm card or on Undo, for the log.
type decision string

const (
	decisionYes  decision = "yes"
	decisionNo   decision = "no"
	decisionUndo decision = "undo"
)

// API holds the handlers' dependencies.
type API struct {
	store    *store.Store
	commands *command.Service
	log      *slog.Logger
	geo      *geo.Locator // nil: no location lookups
}

// New builds the API.
func New(st *store.Store, commands *command.Service, log *slog.Logger, loc *geo.Locator) *API {
	return &API{store: st, commands: commands, log: log, geo: loc}
}

// Handler returns every route. All but /api/health run inside a shop.
func (a *API) Handler() http.Handler {
	shopMux := http.NewServeMux()
	shopMux.HandleFunc("GET /api/session", a.session)
	shopMux.HandleFunc("GET /api/products", a.listProducts)
	shopMux.HandleFunc("PATCH /api/products/{id}", a.updateProduct)
	shopMux.HandleFunc("PATCH /api/batches/{id}", a.updateBatch)
	shopMux.HandleFunc("GET /api/insights", a.insights)
	shopMux.HandleFunc("GET /api/today", a.todayReport)
	shopMux.HandleFunc("POST /api/command", a.command)
	shopMux.HandleFunc("POST /api/voice", a.voice)
	shopMux.HandleFunc("POST /api/speak", a.speak)
	shopMux.HandleFunc("POST /api/pending/{id}/confirm", a.confirmPending)
	shopMux.HandleFunc("POST /api/pending/{id}/cancel", a.cancelPending)
	shopMux.HandleFunc("POST /api/pending/{id}/undo", a.undoPending)
	shopMux.HandleFunc("PATCH /api/settings", a.updateSettings)
	shopMux.HandleFunc("GET /api/nicknames", a.listNicknames)
	shopMux.HandleFunc("POST /api/nicknames", a.addNickname)
	shopMux.HandleFunc("DELETE /api/nicknames/{id}", a.deleteNickname)
	shopMux.HandleFunc("GET /api/recount", a.recountDue)
	shopMux.HandleFunc("POST /api/products/{id}/count", a.countProduct)

	mux := http.NewServeMux()
	// /api/health is left out of the request log: Docker checks it every 10 s.
	mux.HandleFunc("GET /api/health", a.health)
	mux.Handle("/api/", shop.Middleware(a.store, a.log, a.geo, reqlog.Middleware(a.log, shop.FromContext, shopMux)))
	return mux
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	if err := a.store.Ping(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type sessionJSON struct {
	ReplyLanguage model.ReplyLanguage `json:"reply_language"`
	LowStockCount int                 `json:"low_stock_count"`
	ExpiringCount int                 `json:"expiring_count"`
	ReorderCount  int                 `json:"reorder_count"`
	LLMReady      bool                `json:"llm_ready"`
	VoiceReady    bool                `json:"voice_ready"` // a speech-to-text key is set
	TTSReady      bool                `json:"tts_ready"`   // provider voice; otherwise the browser speaks
}

func (a *API) session(w http.ResponseWriter, r *http.Request) {
	role, ok := readRole(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	shopID := shop.FromContext(ctx)
	sh, err := a.store.GetShop(ctx, shopID)
	if err != nil {
		a.internal(w, "get shop", err)
		return
	}
	products, err := a.store.ListProducts(ctx, shopID)
	if err != nil {
		a.internal(w, "list products", err)
		return
	}
	ins, err := a.commands.Insights(ctx, shopID, role)
	if err != nil {
		a.internal(w, "insights", err)
		return
	}
	today := model.Today(time.Now())
	low := 0
	for _, p := range products {
		if p.IsLow(today) {
			low++
		}
	}
	writeJSON(w, http.StatusOK, sessionJSON{
		ReplyLanguage: sh.ReplyLanguage, LowStockCount: low,
		ExpiringCount: len(ins.Expiring), ReorderCount: len(ins.Reorder),
		LLMReady: a.commands.LLMReady, VoiceReady: a.commands.VoiceReady, TTSReady: a.commands.TTSReady,
	})
}

func (a *API) insights(w http.ResponseWriter, r *http.Request) {
	role, ok := readRole(w, r)
	if !ok {
		return
	}
	ins, err := a.commands.Insights(r.Context(), shop.FromContext(r.Context()), role)
	if err != nil {
		a.internal(w, "insights", err)
		return
	}
	writeJSON(w, http.StatusOK, ins)
}

// movementJSON is one logged change on the Today screen.
type movementJSON struct {
	ID         int64              `json:"id"`
	At         time.Time          `json:"at"`
	Kind       model.MovementKind `json:"kind"`
	Product    string             `json:"product"`
	Unit       model.Unit         `json:"unit"`
	Qty        float64            `json:"qty"`                   // display units, signed
	PricePaise int64              `json:"price_paise,omitempty"` // per display unit; a delivery's is its cost, owner only
	Role       model.Role         `json:"role"`
	Undone     bool               `json:"undone,omitempty"`
	// UndoID is the change to send to /api/pending/{id}/undo while it can
	// still be undone by this role; absent otherwise.
	UndoID int64 `json:"undo_id,omitempty"`
}

// todayJSON is the day summary. Profit and losses are only sent to the owner.
type todayJSON struct {
	Date         model.Date `json:"date"`
	Sales        int        `json:"sales"`
	RevenuePaise int64      `json:"revenue_paise"`
	ProfitPaise  *int64     `json:"profit_paise,omitempty"`
	Received     int        `json:"received"`
	Discarded    int        `json:"discarded"`
	LossPaise    *int64     `json:"loss_paise,omitempty"`
	// BelowCost names products sold under their saved cost today, owner
	// only: usually a delivery whose total price was saved as the unit cost.
	BelowCost []string       `json:"below_cost,omitempty"`
	Movements []movementJSON `json:"movements"`
}

func (a *API) todayReport(w http.ResponseWriter, r *http.Request) {
	role, ok := readRole(w, r)
	if !ok {
		return
	}
	now := time.Now()
	today := model.Today(now)
	ms, err := a.store.MovementsOn(r.Context(), shop.FromContext(r.Context()), today)
	if err != nil {
		a.internal(w, "movements", err)
		return
	}
	d := insight.Summarize(ms)
	business := role.SeesBusiness()
	out := todayJSON{
		Date: today, Sales: d.Sales, RevenuePaise: d.RevenuePaise,
		Received: d.Received, Discarded: d.Discarded, Movements: []movementJSON{},
	}
	if business {
		out.ProfitPaise, out.LossPaise = &d.ProfitPaise, &d.LossPaise
		out.BelowCost = d.BelowCost
	}
	for _, m := range ms {
		mj := movementJSON{
			ID: m.ID, At: m.CreatedAt, Kind: m.Kind, Product: m.ProductName, Unit: m.Unit,
			Qty: toDisplay(m.Delta, m.Unit), Role: m.Role, Undone: m.Undone,
		}
		if m.Kind == model.MoveSale || business {
			mj.PricePaise = m.PricePaise
		}
		if m.PendingID > 0 && !m.Undone && role.MayRecord(m.Kind) && now.Sub(m.CreatedAt) <= store.UndoWindow {
			mj.UndoID = m.PendingID
		}
		out.Movements = append(out.Movements, mj)
	}
	writeJSON(w, http.StatusOK, out)
}

type commandRequest struct {
	Text    string       `json:"text"`
	Earlier *earlierJSON `json:"earlier,omitempty"` // the previous exchange, for follow-ups
}

type earlierJSON struct {
	Said  string `json:"said"`
	Reply string `json:"reply"`
}

// toExchange builds the previous exchange, or nil when nothing was said.
// The parser trims both sides; this only drops empty ones.
func toExchange(said, reply string) *intent.Exchange {
	said, reply = strings.TrimSpace(said), strings.TrimSpace(reply)
	if said == "" {
		return nil
	}
	return &intent.Exchange{Said: said, Reply: reply}
}

func (a *API) command(w http.ResponseWriter, r *http.Request) {
	role, ok := readRole(w, r)
	if !ok {
		return
	}
	var req commandRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if utf8.RuneCountInString(req.Text) > maxCommandRunes {
		writeError(w, http.StatusBadRequest, "command too long")
		return
	}
	var earlier *intent.Exchange
	if req.Earlier != nil {
		earlier = toExchange(req.Earlier.Said, req.Earlier.Reply)
	}
	reply, err := a.commands.Run(r.Context(), shop.FromContext(r.Context()), role, req.Text, earlier)
	if err != nil {
		a.internal(w, "run command", err)
		return
	}
	writeJSON(w, http.StatusOK, reply)
}

func (a *API) confirmPending(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	reply, err := a.commands.Confirm(r.Context(), shop.FromContext(r.Context()), id)
	if err != nil {
		a.internal(w, "confirm pending", err)
		return
	}
	a.logDecision(r, decisionYes, id, reply)
	writeJSON(w, http.StatusOK, reply)
}

func (a *API) cancelPending(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	reply, err := a.commands.Cancel(r.Context(), shop.FromContext(r.Context()), id)
	if err != nil {
		a.internal(w, "cancel pending", err)
		return
	}
	a.logDecision(r, decisionNo, id, reply)
	writeJSON(w, http.StatusOK, reply)
}

// readRole parses the Owner/Helper header. A missing header means helper,
// the mode with fewer rights.
func readRole(w http.ResponseWriter, r *http.Request) (model.Role, bool) {
	v := r.Header.Get(roleHeader)
	if v == "" {
		return model.RoleHelper, true
	}
	role, err := model.ParseRole(v)
	if err != nil {
		writeError(w, http.StatusBadRequest, "unknown role")
		return "", false
	}
	return role, true
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "bad id")
		return 0, false
	}
	return id, true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "bad request body")
		return false
	}
	return true
}

// logDecision records a tap on Yes, No or Undo and what came of it
// (kind "answer" means it was saved, cancelled or undone as asked).
func (a *API) logDecision(r *http.Request, choice decision, pendingID int64, reply command.Reply) {
	a.log.Info("decision",
		"choice", string(choice),
		"pending", pendingID,
		"shop", shop.FromContext(r.Context()),
		"role", r.Header.Get(roleHeader),
		"result", reply.Kind,
		"reply", reply.Display,
	)
}

func (a *API) internal(w http.ResponseWriter, what string, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	a.log.Error(what, "err", err)
	writeError(w, http.StatusInternalServerError, "server error")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
