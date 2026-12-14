package knowledge

import (
	"context"
	"net/http"
	"time"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/resourcescope"
	"github.com/google/uuid"
)

func requestContext(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), 10*time.Second)
}
func decodeCollection(w http.ResponseWriter, r *http.Request) (CollectionInput, bool) {
	var input CollectionInput
	if err := adminapi.Decode(r, &input); err != nil {
		adminapi.Error(w, 400, "invalid JSON body")
		return input, false
	}
	if err := input.Validate(); err != nil {
		adminapi.Error(w, 400, err.Error())
		return input, false
	}
	return input, true
}
func decodeItem(w http.ResponseWriter, r *http.Request) (ItemInput, bool) {
	var input ItemInput
	if err := adminapi.Decode(r, &input); err != nil {
		adminapi.Error(w, 400, "invalid JSON body")
		return input, false
	}
	if input.Type == "" {
		input.Type = "information"
	}
	if err := input.Validate(); err != nil {
		adminapi.Error(w, 400, err.Error())
		return input, false
	}
	return input, true
}

func (h *Handler) listCollections(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	limit, offset, err := adminapi.Page(r)
	if err != nil {
		adminapi.Error(w, 400, "invalid pagination")
		return
	}
	status, valid := resourcescope.ArchiveStatus(r.URL.Query().Get("status"))
	if !valid {
		adminapi.Error(w, 400, "invalid status")
		return
	}
	ctx, cancel := requestContext(r)
	defer cancel()
	items, err := h.listCollectionRows(ctx, p, limit, offset, status)
	if err != nil {
		databaseError(w, err)
		return
	}
	adminapi.JSON(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}
func (h *Handler) getCollection(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := collectionID(w, r)
	if !ok {
		return
	}
	ctx, cancel := requestContext(r)
	defer cancel()
	item, err := h.loadCollection(ctx, p, id)
	if err != nil {
		databaseError(w, err)
		return
	}
	adminapi.JSON(w, 200, item)
}
func (h *Handler) createCollection(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	input, ok := decodeCollection(w, r)
	if !ok {
		return
	}
	ctx, cancel := requestContext(r)
	defer cancel()
	item, err := h.saveCollection(ctx, p, uuid.Nil, input, true)
	if err != nil {
		databaseError(w, err)
		return
	}
	adminapi.JSON(w, 201, item)
}
func (h *Handler) updateCollection(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := collectionID(w, r)
	if !ok {
		return
	}
	input, ok := decodeCollection(w, r)
	if !ok {
		return
	}
	ctx, cancel := requestContext(r)
	defer cancel()
	item, err := h.saveCollection(ctx, p, id, input, false)
	if err != nil {
		databaseError(w, err)
		return
	}
	adminapi.JSON(w, 200, item)
}
func (h *Handler) archiveCollection(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := collectionID(w, r)
	if !ok {
		return
	}
	ctx, cancel := requestContext(r)
	defer cancel()
	item, err := h.archiveCollectionRow(ctx, p, id)
	if err != nil {
		databaseError(w, err)
		return
	}
	adminapi.JSON(w, 200, item)
}

func (h *Handler) listItems(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	col, ok := collectionID(w, r)
	if !ok {
		return
	}
	limit, offset, err := adminapi.Page(r)
	if err != nil {
		adminapi.Error(w, 400, "invalid pagination")
		return
	}
	ctx, cancel := requestContext(r)
	defer cancel()
	items, err := h.listItemRows(ctx, p, col, limit, offset)
	if err != nil {
		databaseError(w, err)
		return
	}
	adminapi.JSON(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}
func (h *Handler) getItem(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	col, ok := collectionID(w, r)
	if !ok {
		return
	}
	id, ok := itemID(w, r)
	if !ok {
		return
	}
	ctx, cancel := requestContext(r)
	defer cancel()
	item, err := h.loadItem(ctx, p, col, id)
	if err != nil {
		databaseError(w, err)
		return
	}
	adminapi.JSON(w, 200, item)
}
func (h *Handler) createItem(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	col, ok := collectionID(w, r)
	if !ok {
		return
	}
	input, ok := decodeItem(w, r)
	if !ok {
		return
	}
	ctx, cancel := requestContext(r)
	defer cancel()
	item, err := h.saveItem(ctx, p, col, uuid.Nil, input, true)
	if err != nil {
		databaseError(w, err)
		return
	}
	adminapi.JSON(w, 201, item)
}
func (h *Handler) updateItem(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	col, ok := collectionID(w, r)
	if !ok {
		return
	}
	id, ok := itemID(w, r)
	if !ok {
		return
	}
	input, ok := decodeItem(w, r)
	if !ok {
		return
	}
	ctx, cancel := requestContext(r)
	defer cancel()
	item, err := h.saveItem(ctx, p, col, id, input, false)
	if err != nil {
		databaseError(w, err)
		return
	}
	adminapi.JSON(w, 200, item)
}
func (h *Handler) deleteItem(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	col, ok := collectionID(w, r)
	if !ok {
		return
	}
	id, ok := itemID(w, r)
	if !ok {
		return
	}
	ctx, cancel := requestContext(r)
	defer cancel()
	if err := h.deleteItemRow(ctx, p, col, id); err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) restoreCollection(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := collectionID(w, r)
	if !ok {
		return
	}
	ctx, cancel := requestContext(r)
	defer cancel()
	item, err := h.restoreCollectionRow(ctx, p, id)
	if err != nil {
		databaseError(w, err)
		return
	}
	adminapi.JSON(w, 200, item)
}
