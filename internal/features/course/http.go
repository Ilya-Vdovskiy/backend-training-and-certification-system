package course

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"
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
	ctx, cancel := contextTimeout(r)
	defer cancel()
	items, err := h.listRows(ctx, p.OrganizationID, limit, offset)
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
	item, err := h.load(ctx, p.OrganizationID, id)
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
	item, err := h.save(ctx, p.OrganizationID, p.UserID, input, true)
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
	item, err := h.save(ctx, p.OrganizationID, id, input, false)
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
	item, err := h.changeStatus(ctx, p.OrganizationID, id, status)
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
