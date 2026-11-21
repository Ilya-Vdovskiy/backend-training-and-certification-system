package learning

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

type Collection struct {
	ID             uuid.UUID  `json:"id"`
	Title          string     `json:"title"`
	Subtitle       *string    `json:"subtitle"`
	ItemCount      int        `json:"item_count"`
	Version        int        `json:"version"`
	VersionID      uuid.UUID  `json:"version_id"`
	PublishedAt    time.Time  `json:"published_at"`
	AcknowledgedAt *time.Time `json:"acknowledged_at"`
}
type KnowledgeItem struct {
	ID             uuid.UUID       `json:"id"`
	CollectionID   uuid.UUID       `json:"collection_id"`
	Type           string          `json:"type"`
	Name           string          `json:"name"`
	Description    *string         `json:"description"`
	Instructions   *string         `json:"instructions"`
	Content        json.RawMessage `json:"content"`
	Position       int             `json:"position"`
	Version        int             `json:"version"`
	VersionID      uuid.UUID       `json:"version_id"`
	AcknowledgedAt *time.Time      `json:"acknowledged_at"`
}
type collectionSnapshot struct {
	ID       uuid.UUID       `json:"id"`
	Title    string          `json:"title"`
	Subtitle *string         `json:"subtitle"`
	Items    []KnowledgeItem `json:"items"`
}

func requestedVersion(r *http.Request) (int, error) {
	raw := r.URL.Query().Get("version")
	if raw == "" {
		return 0, nil
	}
	n, e := strconv.Atoi(raw)
	if e != nil || n < 1 {
		return 0, invalid("invalid version")
	}
	return n, nil
}

// Historical versions require the employee's own acknowledgment and both the
// currently published scope and original snapshot scope. Editable drafts never participate.
func loadPublishedCollection(ctx context.Context, q queryer, p coreauth.Principal, id uuid.UUID, version int) (Collection, []KnowledgeItem, error) {
	var c Collection
	var raw json.RawMessage
	err := q.QueryRow(ctx, accessCTE+` SELECT v.id,v.version,v.snapshot,v.published_at,a.acknowledged_at FROM visible_collections l JOIN lmsapp.collection_versions v ON v.organization_id=$1 AND v.collection_id=l.id LEFT JOIN lmsapp.standard_acknowledgments a ON a.organization_id=$1 AND a.version_id=v.id AND a.user_id=$2 CROSS JOIN me WHERE l.id=$3 AND v.version=CASE WHEN $4=0 THEN l.published_version ELSE $4 END AND (v.version=l.published_version OR a.user_id IS NOT NULL) AND (jsonb_array_length(v.snapshot->'subdivision_ids')=0 OR v.snapshot->'subdivision_ids' @> to_jsonb(ARRAY[me.subdivision_id]::uuid[]))`, p.OrganizationID, p.UserID, id, version).Scan(&c.VersionID, &c.Version, &raw, &c.PublishedAt, &c.AcknowledgedAt)
	if err != nil {
		return c, nil, err
	}
	var snapshot collectionSnapshot
	if err = json.Unmarshal(raw, &snapshot); err != nil {
		return c, nil, err
	}
	c.ID, c.Title, c.Subtitle, c.ItemCount = snapshot.ID, snapshot.Title, snapshot.Subtitle, len(snapshot.Items)
	for i := range snapshot.Items {
		snapshot.Items[i].Version = c.Version
		snapshot.Items[i].VersionID = c.VersionID
		snapshot.Items[i].AcknowledgedAt = c.AcknowledgedAt
		snapshot.Items[i].Content = employeeAttachments(snapshot.Items[i].Content)
	}
	return c, snapshot.Items, nil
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
	const filter = ` AND ($3='' OR strpos(lower(v.snapshot->>'title'||' '||COALESCE(v.snapshot->>'subtitle','')),lower($3))>0)`
	var total int
	if err = h.db.QueryRow(ctx, accessCTE+` SELECT count(*) FROM visible_collections l JOIN lmsapp.collection_versions v ON v.organization_id=$1 AND v.collection_id=l.id AND v.version=l.published_version WHERE true`+filter, p.OrganizationID, p.UserID, search).Scan(&total); err != nil {
		respond(w, err)
		return
	}
	rows, err := h.db.Query(ctx, accessCTE+` SELECT l.id FROM visible_collections l JOIN lmsapp.collection_versions v ON v.organization_id=$1 AND v.collection_id=l.id AND v.version=l.published_version WHERE true`+filter+` ORDER BY v.snapshot->>'title',l.id LIMIT $4 OFFSET $5`, p.OrganizationID, p.UserID, search, page.Size, page.Offset)
	if err != nil {
		respond(w, err)
		return
	}
	ids := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		if err = rows.Scan(&id); err != nil {
			break
		}
		ids = append(ids, id)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		respond(w, err)
		return
	}
	items := []Collection{}
	for _, id := range ids {
		c, _, e := loadPublishedCollection(ctx, h.db, p, id, 0)
		if e != nil {
			respond(w, e)
			return
		}
		items = append(items, c)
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
	version, err := requestedVersion(r)
	if err != nil {
		respond(w, err)
		return
	}
	ctx, cancel := h.requestContext(r)
	defer cancel()
	c, _, err := loadPublishedCollection(ctx, h.db, p, id, version)
	if err != nil {
		respond(w, err)
		return
	}
	adminapi.JSON(w, 200, c)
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
	version, err := requestedVersion(r)
	if err != nil {
		respond(w, err)
		return
	}
	ctx, cancel := h.requestContext(r)
	defer cancel()
	_, items, err := loadPublishedCollection(ctx, h.db, p, id, version)
	if err != nil {
		respond(w, err)
		return
	}
	filtered := []KnowledgeItem{}
	for _, item := range items {
		text := item.Name
		if item.Description != nil {
			text += " " + *item.Description
		}
		if search == "" || strings.Contains(strings.ToLower(text), strings.ToLower(search)) {
			filtered = append(filtered, item)
		}
	}
	total := len(filtered)
	start := min(page.Offset, total)
	end := min(start+page.Size, total)
	listJSON(w, filtered[start:end], total, page)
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
	version, err := requestedVersion(r)
	if err != nil {
		respond(w, err)
		return
	}
	ctx, cancel := h.requestContext(r)
	defer cancel()
	_, items, err := loadPublishedCollection(ctx, h.db, p, id, version)
	if err != nil {
		respond(w, err)
		return
	}
	for _, item := range items {
		if item.ID == iid {
			adminapi.JSON(w, 200, item)
			return
		}
	}
	respond(w, pool.ErrNoRows)
}
func (h *Handler) acknowledge(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := idParam(w, r, "id")
	if !ok {
		return
	}
	var input struct {
		VersionID uuid.UUID `json:"version_id"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.VersionID == uuid.Nil {
		respond(w, invalid("version_id required"))
		return
	}
	ctx, cancel := h.requestContext(r)
	defer cancel()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		respond(w, err)
		return
	}
	defer tx.Rollback(ctx)
	var locked uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT id FROM lmsapp.layouts WHERE organization_id=$1 AND id=$2 FOR UPDATE`, p.OrganizationID, id).Scan(&locked); err != nil {
		respond(w, err)
		return
	}
	c, _, err := loadPublishedCollection(ctx, tx, p, id, 0)
	if err != nil {
		respond(w, err)
		return
	}
	if c.VersionID != input.VersionID {
		respond(w, conflict("published version changed; read the current version before acknowledging"))
		return
	}
	var at time.Time
	err = tx.QueryRow(ctx, `INSERT INTO lmsapp.standard_acknowledgments(organization_id,version_id,user_id) VALUES($1,$2,$3) ON CONFLICT(organization_id,version_id,user_id) DO UPDATE SET acknowledged_at=lmsapp.standard_acknowledgments.acknowledged_at RETURNING acknowledged_at`, p.OrganizationID, input.VersionID, p.UserID).Scan(&at)
	if err != nil {
		respond(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		respond(w, err)
		return
	}
	adminapi.JSON(w, 200, map[string]any{"version_id": input.VersionID, "acknowledged_at": at})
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

func (h *Handler) acknowledgedVersions(w http.ResponseWriter, r *http.Request) {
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
	rows, err := h.db.Query(ctx, accessCTE+` SELECT v.version FROM visible_collections l JOIN lmsapp.collection_versions v ON v.organization_id=$1 AND v.collection_id=l.id LEFT JOIN lmsapp.standard_acknowledgments a ON a.organization_id=$1 AND a.version_id=v.id AND a.user_id=$2 CROSS JOIN me WHERE l.id=$3 AND (v.version=l.published_version OR a.user_id IS NOT NULL) AND (jsonb_array_length(v.snapshot->'subdivision_ids')=0 OR v.snapshot->'subdivision_ids' @> to_jsonb(ARRAY[me.subdivision_id]::uuid[])) ORDER BY v.version DESC`, p.OrganizationID, p.UserID, id)
	if err != nil {
		respond(w, err)
		return
	}
	versions := []int{}
	for rows.Next() {
		var version int
		if err = rows.Scan(&version); err != nil {
			break
		}
		versions = append(versions, version)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		respond(w, err)
		return
	}
	items := []Collection{}
	for _, version := range versions {
		c, _, e := loadPublishedCollection(ctx, h.db, p, id, version)
		if e != nil {
			respond(w, e)
			return
		}
		items = append(items, c)
	}
	if len(items) == 0 {
		respond(w, pool.ErrNoRows)
		return
	}
	adminapi.JSON(w, 200, map[string]any{"items": items})
}
