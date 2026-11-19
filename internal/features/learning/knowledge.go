package learning

import (
	"encoding/json"
	"net/http"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	"github.com/google/uuid"
)

type Collection struct {
	ID        uuid.UUID `json:"id"`
	Title     string    `json:"title"`
	Subtitle  *string   `json:"subtitle"`
	ItemCount int       `json:"item_count"`
}
type KnowledgeItem struct {
	ID           uuid.UUID       `json:"id"`
	CollectionID uuid.UUID       `json:"collection_id"`
	Name         string          `json:"name"`
	Description  *string         `json:"description"`
	Instructions *string         `json:"instructions"`
	Content      json.RawMessage `json:"content"`
	Position     int             `json:"position"`
}

func (h *Handler) collections(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	page, err := pagination(r)
	if err != nil {
		respond(w, err)
		return
	}
	q, err := search(r)
	if err != nil {
		respond(w, err)
		return
	}
	ctx, cancel := h.requestContext(r)
	defer cancel()
	const filter = ` WHERE $3='' OR strpos(lower(l.title||' '||COALESCE(l.subtitle,'')),lower($3))>0`
	var total int
	if err = h.db.QueryRow(ctx, accessCTE+` SELECT count(*) FROM visible_collections l`+filter, p.OrganizationID, p.UserID, q).Scan(&total); err != nil {
		respond(w, err)
		return
	}
	rows, err := h.db.Query(ctx, accessCTE+` SELECT l.id,l.title,l.subtitle,(SELECT count(*)::int FROM lmsapp.dishes d WHERE d.organization_id=$1 AND d.layout_id=l.id) FROM visible_collections l`+filter+` ORDER BY l.title,l.id LIMIT $4 OFFSET $5`, p.OrganizationID, p.UserID, q, page.Size, page.Offset)
	if err != nil {
		respond(w, err)
		return
	}
	defer rows.Close()
	items := []Collection{}
	for rows.Next() {
		var item Collection
		if err = rows.Scan(&item.ID, &item.Title, &item.Subtitle, &item.ItemCount); err != nil {
			respond(w, err)
			return
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		respond(w, err)
		return
	}
	listJSON(w, items, total, page)
}
func (h *Handler) collection(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := idParam(w, r, "id")
	if !ok {
		return
	}
	ctx, cancel := h.requestContext(r)
	defer cancel()
	var item Collection
	err := h.db.QueryRow(ctx, accessCTE+` SELECT l.id,l.title,l.subtitle,(SELECT count(*)::int FROM lmsapp.dishes d WHERE d.organization_id=$1 AND d.layout_id=l.id) FROM visible_collections l WHERE l.id=$3`, p.OrganizationID, p.UserID, id).Scan(&item.ID, &item.Title, &item.Subtitle, &item.ItemCount)
	if err != nil {
		respond(w, err)
		return
	}
	adminapi.JSON(w, 200, item)
}
func (h *Handler) items(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := idParam(w, r, "id")
	if !ok {
		return
	}
	page, err := pagination(r)
	if err != nil {
		respond(w, err)
		return
	}
	q, err := search(r)
	if err != nil {
		respond(w, err)
		return
	}
	ctx, cancel := h.requestContext(r)
	defer cancel()
	if err = checkCollection(ctx, h.db, p, id); err != nil {
		respond(w, err)
		return
	}
	const filter = ` WHERE organization_id=$1 AND layout_id=$2 AND ($3='' OR strpos(lower(name||' '||COALESCE(description,'')),lower($3))>0)`
	var total int
	if err = h.db.QueryRow(ctx, `SELECT count(*) FROM lmsapp.dishes`+filter, p.OrganizationID, id, q).Scan(&total); err != nil {
		respond(w, err)
		return
	}
	rows, err := h.db.Query(ctx, `SELECT id,layout_id,name,description,cooking_method,components,position FROM lmsapp.dishes`+filter+` ORDER BY position,id LIMIT $4 OFFSET $5`, p.OrganizationID, id, q, page.Size, page.Offset)
	if err != nil {
		respond(w, err)
		return
	}
	defer rows.Close()
	items := []KnowledgeItem{}
	for rows.Next() {
		var item KnowledgeItem
		if err = rows.Scan(&item.ID, &item.CollectionID, &item.Name, &item.Description, &item.Instructions, &item.Content, &item.Position); err != nil {
			respond(w, err)
			return
		}
		item.Content = employeeAttachments(item.Content)
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		respond(w, err)
		return
	}
	listJSON(w, items, total, page)
}
func (h *Handler) item(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := idParam(w, r, "id")
	if !ok {
		return
	}
	iid, ok := idParam(w, r, "item_id")
	if !ok {
		return
	}
	ctx, cancel := h.requestContext(r)
	defer cancel()
	if err := checkCollection(ctx, h.db, p, id); err != nil {
		respond(w, err)
		return
	}
	var item KnowledgeItem
	err := h.db.QueryRow(ctx, `SELECT id,layout_id,name,description,cooking_method,components,position FROM lmsapp.dishes WHERE organization_id=$1 AND layout_id=$2 AND id=$3`, p.OrganizationID, id, iid).Scan(&item.ID, &item.CollectionID, &item.Name, &item.Description, &item.Instructions, &item.Content, &item.Position)
	if err != nil {
		respond(w, err)
		return
	}
	item.Content = employeeAttachments(item.Content)
	adminapi.JSON(w, 200, item)
}
func employeeAttachments(raw json.RawMessage) json.RawMessage {
	var object map[string]any
	if json.Unmarshal(raw, &object) != nil {
		return raw
	}
	items, _ := object["attachments"].([]any)
	if _, present := object["media_asset_id"]; present {
		items = append(items, object)
	}
	for _, value := range items {
		item, ok := value.(map[string]any)
		if !ok {
			continue
		}
		id, ok := item["media_asset_id"].(string)
		if !ok {
			continue
		}
		parsed, err := uuid.Parse(id)
		if err != nil || parsed == uuid.Nil {
			continue
		}
		item["url"] = "/api/v1/employee/media/" + parsed.String() + "/content"
	}
	out, err := json.Marshal(object)
	if err != nil {
		return raw
	}
	return out
}
