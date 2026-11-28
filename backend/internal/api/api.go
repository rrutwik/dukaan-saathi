// Package api is the HTTP layer. nginx forwards /api/* here.
package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"unicode/utf8"

	"hackos/internal/command"
	"hackos/internal/model"
	"hackos/internal/shop"
	"hackos/internal/store"
)

const (
	// maxJSONBytes bounds request bodies; commands and edits are tiny.
	maxJSONBytes = 64 << 10
	// maxCommandRunes bounds one typed or spoken command.
	maxCommandRunes = 300
	// roleHeader carries the Owner/Helper switch from the client.
	roleHeader = "X-Role"
)

// API holds the handlers' dependencies.
type API struct {
	store    *store.Store
	commands *command.Service
	log      *slog.Logger
	llmReady bool
}

// New builds the API. llmReady reports whether an LLM key is configured.
func New(st *store.Store, commands *command.Service, log *slog.Logger, llmReady bool) *API {
	return &API{store: st, commands: commands, log: log, llmReady: llmReady}
}

// Handler returns every route. All but /api/health run inside a shop.
func (a *API) Handler() http.Handler {
	shopMux := http.NewServeMux()
	shopMux.HandleFunc("GET /api/session", a.session)
	shopMux.HandleFunc("GET /api/products", a.listProducts)
	shopMux.HandleFunc("PATCH /api/products/{id}", a.updateProduct)
	shopMux.HandleFunc("POST /api/command", a.command)
	shopMux.HandleFunc("POST /api/pending/{id}/confirm", a.confirmPending)
	shopMux.HandleFunc("POST /api/pending/{id}/cancel", a.cancelPending)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", a.health)
	mux.Handle("/api/", shop.Middleware(a.store, a.log, shopMux))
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
	LLMReady      bool                `json:"llm_ready"`
}

func (a *API) session(w http.ResponseWriter, r *http.Request) {
	shopID := shop.FromContext(r.Context())
	sh, err := a.store.GetShop(r.Context(), shopID)
	if err != nil {
		a.internal(w, "get shop", err)
		return
	}
	products, err := a.store.ListProducts(r.Context(), shopID)
	if err != nil {
		a.internal(w, "list products", err)
		return
	}
	low := 0
	for _, p := range products {
		if p.IsLow() {
			low++
		}
	}
	writeJSON(w, http.StatusOK, sessionJSON{
		ReplyLanguage: sh.ReplyLanguage, LowStockCount: low, LLMReady: a.llmReady,
	})
}

type commandRequest struct {
	Text string `json:"text"`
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
	reply, err := a.commands.Run(r.Context(), shop.FromContext(r.Context()), role, req.Text)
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
