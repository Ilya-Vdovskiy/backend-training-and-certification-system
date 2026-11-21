package course

import (
	"context"
	"errors"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"
)

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	limit, offset := 50, 0
	if s := r.URL.Query().Get("limit"); s != "" {
		v, e := strconv.Atoi(s)
		if e != nil || v < 1 || v > 100 {
			writeError(w, 400, "limit must be 1..100")
			return
		}
		limit = v
	}
	if s := r.URL.Query().Get("offset"); s != "" {
		v, e := strconv.Atoi(s)
		if e != nil || v < 0 {
			writeError(w, 400, "offset must be nonnegative")
			return
		}
		offset = v
	}
	status, valid := courseListStatus(r.URL.Query().Get("status"))
	if !valid {
		writeError(w, 400, "invalid status")
		return
	}
	ctx, cancel := contextTimeout(r)
	defer cancel()
	items, err := h.listRows(ctx, p, limit, offset, status)
	if err != nil {
		respondDB(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	ctx, cancel := contextTimeout(r)
	defer cancel()
	item, err := h.load(ctx, p, id)
	if err != nil {
		respondDB(w, err)
		return
	}
	writeJSON(w, 200, item)
}
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	var input Input
	if !decode(w, r, &input) {
		return
	}
	ctx, cancel := contextTimeout(r)
	defer cancel()
	item, err := h.save(ctx, p, p.UserID, input, true)
	if err != nil {
		respondDB(w, err)
		return
	}
	writeJSON(w, 201, item)
}
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	var input Input
	if !decode(w, r, &input) {
		return
	}
	ctx, cancel := contextTimeout(r)
	defer cancel()
	item, err := h.save(ctx, p, id, input, false)
	if err != nil {
		respondDB(w, err)
		return
	}
	writeJSON(w, 200, item)
}
func (h *Handler) publish(w http.ResponseWriter, r *http.Request) { h.status(w, r, "published") }
func (h *Handler) archive(w http.ResponseWriter, r *http.Request) { h.status(w, r, "archived") }
func (h *Handler) status(w http.ResponseWriter, r *http.Request, status string) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	ctx, cancel := contextTimeout(r)
	defer cancel()
	var notes []string
	if status == "published" && r.Body != nil && r.ContentLength != 0 {
		var input struct {
			Notes string `json:"notes"`
		}
		if err := adminapi.Decode(r, &input); err != nil || utf8.RuneCountInString(input.Notes) > 4000 {
			writeError(w, 400, "invalid publication notes")
			return
		}
		notes = []string{input.Notes}
	}
	item, err := h.changeStatus(ctx, p, id, status, notes...)
	if err != nil {
		if errors.Is(err, errInvalid) {
			writeError(w, 400, err.Error())
		} else {
			respondDB(w, err)
		}
		return
	}
	writeJSON(w, 200, item)
}

func contextTimeout(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), 10*time.Second)
}

func courseListStatus(raw string) (string, bool) {
	if raw == "" {
		return "active", true
	}
	switch raw {
	case "active", "draft", "published", "archived", "all":
		return raw, true
	}
	return "", false
}
func (h *Handler) restore(w http.ResponseWriter, r *http.Request) { h.status(w, r, "draft") }
func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	ctx, cancel := contextTimeout(r)
	defer cancel()
	if err := h.deleteRow(ctx, p, id); err != nil {
		respondDB(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
