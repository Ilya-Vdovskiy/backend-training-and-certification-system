package exam

import (
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/resourcescope"
	"net/http"
	"strconv"

	"github.com/google/uuid"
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
	var courseID *uuid.UUID
	if raw := r.URL.Query().Get("course_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			writeError(w, 400, "invalid course_id")
			return
		}
		courseID = &id
	}
	status, valid := resourcescope.ArchiveStatus(r.URL.Query().Get("status"))
	if !valid {
		writeError(w, 400, "invalid status")
		return
	}
	ctx, cancel := contextTimeout(r)
	defer cancel()
	items, err := h.listRows(ctx, p, courseID, limit, offset, status)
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
func (h *Handler) deactivate(w http.ResponseWriter, r *http.Request) { h.active(w, r, false) }
func (h *Handler) activate(w http.ResponseWriter, r *http.Request)   { h.active(w, r, true) }
func (h *Handler) active(w http.ResponseWriter, r *http.Request, active bool) {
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
	item, err := h.changeActive(ctx, p, id, active)
	if err != nil {
		respondDB(w, err)
		return
	}
	writeJSON(w, 200, item)
}
