package learning

import (
	"encoding/json"
	"net/http"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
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
	Type         string          `json:"type"`
	Name         string          `json:"name"`
	Description  *string         `json:"description"`
	Instructions *string         `json:"instructions"`
	Content      json.RawMessage `json:"content"`
	Position     int             `json:"position"`
}

const collectionSelect = `SELECT l.id,l.title,l.subtitle,
	(SELECT count(*)::int FROM lmsapp.dishes d WHERE d.organization_id=$1 AND d.layout_id=l.id)
	FROM visible_collections l`

const itemSelect = `SELECT d.id,d.layout_id,d.item_type::text,d.name,d.description,d.cooking_method,d.components,d.position,
	COALESCE((SELECT jsonb_object_agg(m.id,CASE WHEN m.storage_key IS NOT NULL
		THEN '/api/v1/employee/media/' || m.id || '/content' ELSE m.url END)
		FROM lmsapp.knowledge_item_media km
		JOIN lmsapp.media_assets m ON m.organization_id=km.organization_id AND m.id=km.media_asset_id
		WHERE km.organization_id=$1 AND km.item_id=d.id
			AND (cardinality(m.subdivision_ids)=0 OR me.subdivision_id=ANY(m.subdivision_ids))), '{}'::jsonb)
	FROM lmsapp.dishes d JOIN visible_collections l ON l.id=d.layout_id CROSS JOIN me
	WHERE d.organization_id=$1 AND l.id=$3`

func scanCollection(row pool.Row) (Collection, error) {
	var collection Collection
	err := row.Scan(&collection.ID, &collection.Title, &collection.Subtitle, &collection.ItemCount)
	return collection, err
}

func scanKnowledgeItem(row pool.Row) (KnowledgeItem, error) {
	var item KnowledgeItem
	var assetURLs map[uuid.UUID]string
	err := row.Scan(&item.ID, &item.CollectionID, &item.Type, &item.Name, &item.Description, &item.Instructions, &item.Content, &item.Position, &assetURLs)
	if err == nil {
		item.Content = employeeAttachments(item.Content, assetURLs)
	}
	return item, err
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
	search, err := search(r)
	if err != nil {
		respond(w, err)
		return
	}
	ctx, cancel := h.requestContext(r)
	defer cancel()
	const filter = ` WHERE $3='' OR strpos(lower(l.title||' '||COALESCE(l.subtitle,'')),lower($3))>0`
	var total int
	if err = h.db.QueryRow(ctx, accessCTE+` SELECT count(*) FROM visible_collections l`+filter, p.OrganizationID, p.UserID, search).Scan(&total); err != nil {
		respond(w, err)
		return
	}
	rows, err := h.db.Query(ctx, accessCTE+collectionSelect+filter+` ORDER BY l.title,l.id LIMIT $4 OFFSET $5`, p.OrganizationID, p.UserID, search, page.Size, page.Offset)
	if err != nil {
		respond(w, err)
		return
	}
	defer rows.Close()
	items := []Collection{}
	for rows.Next() {
		collection, err := scanCollection(rows)
		if err != nil {
			respond(w, err)
			return
		}
		items = append(items, collection)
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
	collection, err := scanCollection(h.db.QueryRow(ctx, accessCTE+collectionSelect+` WHERE l.id=$3`, p.OrganizationID, p.UserID, id))
	if err != nil {
		respond(w, err)
		return
	}
	adminapi.JSON(w, 200, collection)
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
	search, err := search(r)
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
	const filter = ` AND ($4='' OR strpos(lower(d.name||' '||COALESCE(d.description,'')),lower($4))>0)`
	var total int
	if err = h.db.QueryRow(ctx, accessCTE+`
		SELECT count(*) FROM lmsapp.dishes d JOIN visible_collections l ON l.id=d.layout_id
		WHERE d.organization_id=$1 AND l.id=$3`+filter, p.OrganizationID, p.UserID, id, search).Scan(&total); err != nil {
		respond(w, err)
		return
	}
	rows, err := h.db.Query(ctx, accessCTE+itemSelect+filter+` ORDER BY d.position,d.id LIMIT $5 OFFSET $6`, p.OrganizationID, p.UserID, id, search, page.Size, page.Offset)
	if err != nil {
		respond(w, err)
		return
	}
	defer rows.Close()
	items := []KnowledgeItem{}
	for rows.Next() {
		item, err := scanKnowledgeItem(rows)
		if err != nil {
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
	item, err := scanKnowledgeItem(h.db.QueryRow(ctx, accessCTE+itemSelect+` AND d.id=$4`, p.OrganizationID, p.UserID, id, iid))
	if err != nil {
		respond(w, err)
		return
	}
	adminapi.JSON(w, 200, item)
}

func employeeAttachments(raw json.RawMessage, assetURLs map[uuid.UUID]string) json.RawMessage {
	var object map[string]any
	if json.Unmarshal(raw, &object) != nil || object == nil {
		return raw
	}
	items, _ := object["attachments"].([]any)
	if _, present := object["media_asset_id"]; present {
		items = append(items, object)
	}
	rewrite := func(values []any, urlField string) {
		for _, value := range values {
			item, ok := value.(map[string]any)
			if !ok {
				continue
			}
			delete(item, urlField)
			id, _ := item["media_asset_id"].(string)
			parsed, err := uuid.Parse(id)
			if err == nil && parsed != uuid.Nil {
				if url := assetURLs[parsed]; validEmployeeMediaLink(url, &parsed) {
					item[urlField] = url
					continue
				}
			}
			delete(item, "media_asset_id")
		}
	}
	rewrite(items, "url")
	if blocks, ok := object["blocks"].([]any); ok {
		rewrite(blocks, "media_url")
	}
	out, err := json.Marshal(object)
	if err != nil {
		return raw
	}
	return out
}
