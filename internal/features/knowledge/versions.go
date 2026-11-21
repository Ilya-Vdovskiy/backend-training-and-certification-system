package knowledge

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/resourcescope"
	"github.com/google/uuid"
)

type Version struct {
	PublishedByName *string         `json:"published_by_name"`
	ID              uuid.UUID       `json:"id"`
	Version         int             `json:"version"`
	PublishedAt     time.Time       `json:"published_at"`
	PublishedBy     *uuid.UUID      `json:"published_by"`
	Notes           string          `json:"notes"`
	Snapshot        json.RawMessage `json:"snapshot"`
}
type publishInput struct {
	ExpectedVersion int    `json:"expected_version"`
	Notes           string `json:"notes"`
}

const snapshotSelect = `SELECT jsonb_build_object('id',l.id,'title',l.title,'subtitle',l.subtitle,'subdivision_ids',COALESCE((SELECT jsonb_agg(s.subdivision_id ORDER BY s.subdivision_id) FROM lmsapp.layout_subdivisions s WHERE s.organization_id=l.organization_id AND s.layout_id=l.id),'[]'::jsonb),'items',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',d.id,'collection_id',d.layout_id,'type',d.item_type,'name',d.name,'description',d.description,'instructions',d.cooking_method,'content',d.components,'position',d.position) ORDER BY d.position,d.id) FROM lmsapp.dishes d WHERE d.organization_id=l.organization_id AND d.layout_id=l.id),'[]'::jsonb)) FROM lmsapp.layouts l WHERE l.organization_id=$1 AND l.id=$2`

func (h *Handler) publishCollection(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := collectionID(w, r)
	if !ok {
		return
	}
	var body struct {
		ExpectedVersion *int   `json:"expected_version"`
		Notes           string `json:"notes"`
	}
	if err := adminapi.Decode(r, &body); err != nil || body.ExpectedVersion == nil || *body.ExpectedVersion < 0 || utf8.RuneCountInString(body.Notes) > 4000 {
		adminapi.Error(w, 400, "invalid publication input")
		return
	}
	ctx, cancel := requestContext(r)
	defer cancel()
	v, err := h.publishSnapshot(ctx, p, id, publishInput{ExpectedVersion: *body.ExpectedVersion, Notes: body.Notes})
	if err != nil {
		databaseError(w, err)
		return
	}
	adminapi.JSON(w, 201, v)
}
func (h *Handler) publishSnapshot(ctx context.Context, p coreauth.Principal, id uuid.UUID, input publishInput) (Version, error) {
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return Version{}, err
	}
	defer tx.Rollback(ctx)
	if err = lockCollection(ctx, tx, p, id); err != nil {
		return Version{}, err
	}
	var current int
	if err = tx.QueryRow(ctx, `SELECT published_version FROM lmsapp.layouts WHERE organization_id=$1 AND id=$2`, p.OrganizationID, id).Scan(&current); err != nil {
		return Version{}, err
	}
	if current != input.ExpectedVersion {
		return Version{}, fmt.Errorf("published version changed; reload before publishing: %w", errConflict)
	}
	var snapshot json.RawMessage
	if err = tx.QueryRow(ctx, snapshotSelect, p.OrganizationID, id).Scan(&snapshot); err != nil {
		return Version{}, err
	}
	var same bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.collection_versions WHERE organization_id=$1 AND collection_id=$2 AND version=$3 AND snapshot=$4::jsonb)`, p.OrganizationID, id, current, []byte(snapshot)).Scan(&same); err != nil {
		return Version{}, err
	}
	if same {
		return Version{}, fmt.Errorf("draft has no changes: %w", errConflict)
	}
	// Validate the exact assets and scope captured by this publication, including legacy attachments.
	var data struct {
		SubdivisionIDs []uuid.UUID `json:"subdivision_ids"`
		Items          []Item      `json:"items"`
	}
	if err = json.Unmarshal(snapshot, &data); err != nil {
		return Version{}, err
	}
	if err = resourcescope.Validate(ctx, tx, p, data.SubdivisionIDs); err != nil {
		return Version{}, err
	}
	for _, item := range data.Items {
		if _, err = attachmentsForScope(ctx, tx, p, data.SubdivisionIDs, item.Content); err != nil {
			return Version{}, err
		}
	}
	var v Version
	err = tx.QueryRow(ctx, `INSERT INTO lmsapp.collection_versions(organization_id,collection_id,version,snapshot,published_by,notes) VALUES($1,$2,$3,$4,$5,$6) RETURNING id,version,published_at,published_by,notes,snapshot,(SELECT u.last_name||' '||u.first_name FROM lmsapp.users u WHERE u.organization_id=collection_versions.organization_id AND u.id=collection_versions.published_by)`, p.OrganizationID, id, current+1, []byte(snapshot), p.UserID, strings.TrimSpace(input.Notes)).Scan(&v.ID, &v.Version, &v.PublishedAt, &v.PublishedBy, &v.Notes, &v.Snapshot, &v.PublishedByName)
	if err != nil {
		return v, err
	}
	if _, err = tx.Exec(ctx, `UPDATE lmsapp.layouts SET published_version=$3 WHERE organization_id=$1 AND id=$2`, p.OrganizationID, id, v.Version); err != nil {
		return v, err
	}
	return v, tx.Commit(ctx)
}
func (h *Handler) collectionVersions(w http.ResponseWriter, r *http.Request) {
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
	if _, err := h.loadCollection(ctx, p, id); err != nil {
		databaseError(w, err)
		return
	}
	rows, err := h.db.Query(ctx, `SELECT v.id,v.version,v.published_at,v.published_by,v.notes,v.snapshot,(SELECT u.last_name||' '||u.first_name FROM lmsapp.users u WHERE u.organization_id=v.organization_id AND u.id=v.published_by) FROM lmsapp.collection_versions v WHERE v.organization_id=$1 AND v.collection_id=$2 ORDER BY v.version DESC`, p.OrganizationID, id)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	out := []Version{}
	for rows.Next() {
		var v Version
		if err = rows.Scan(&v.ID, &v.Version, &v.PublishedAt, &v.PublishedBy, &v.Notes, &v.Snapshot, &v.PublishedByName); err != nil {
			databaseError(w, err)
			return
		}
		out = append(out, v)
	}
	if err = rows.Err(); err != nil {
		databaseError(w, err)
		return
	}
	adminapi.JSON(w, 200, map[string]any{"items": out})
}

type acknowledgmentRow struct {
	UserID         uuid.UUID  `json:"user_id"`
	FirstName      string     `json:"first_name"`
	LastName       string     `json:"last_name"`
	SubdivisionID  uuid.UUID  `json:"subdivision_id"`
	AcknowledgedAt *time.Time `json:"acknowledged_at"`
}

func (h *Handler) acknowledgments(w http.ResponseWriter, r *http.Request) {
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
	c, err := h.loadCollection(ctx, p, id)
	if err != nil {
		databaseError(w, err)
		return
	}
	version := c.PublishedVersion
	if raw := r.URL.Query().Get("version"); raw != "" {
		version, err = strconv.Atoi(raw)
		if err != nil || version < 1 {
			adminapi.Error(w, 400, "invalid version")
			return
		}
	}
	var vid uuid.UUID
	var snapshot json.RawMessage
	if err = h.db.QueryRow(ctx, `SELECT id,snapshot FROM lmsapp.collection_versions WHERE organization_id=$1 AND collection_id=$2 AND version=$3`, p.OrganizationID, id, version).Scan(&vid, &snapshot); err != nil {
		databaseError(w, err)
		return
	}
	var data struct {
		SubdivisionIDs []uuid.UUID `json:"subdivision_ids"`
	}
	if err = json.Unmarshal(snapshot, &data); err != nil {
		databaseError(w, err)
		return
	}
	rows, err := h.db.Query(ctx, `SELECT u.id,u.first_name,u.last_name,u.subdivision_id,a.acknowledged_at FROM lmsapp.users u LEFT JOIN lmsapp.standard_acknowledgments a ON a.organization_id=u.organization_id AND a.user_id=u.id AND a.version_id=$2 WHERE u.organization_id=$1 AND u.role='employee' AND (u.archived_at IS NULL OR a.user_id IS NOT NULL) AND (u.status IN('active','training') OR a.user_id IS NOT NULL) AND (cardinality($3::uuid[])=0 OR u.subdivision_id=ANY($3::uuid[]) OR a.user_id IS NOT NULL) AND (NOT $4 OR u.subdivision_id=ANY($5::uuid[])) ORDER BY u.last_name,u.first_name,u.id`, p.OrganizationID, vid, data.SubdivisionIDs, p.Role == "admin", p.ScopeIDs())
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	out := []acknowledgmentRow{}
	count := 0
	for rows.Next() {
		var row acknowledgmentRow
		if err = rows.Scan(&row.UserID, &row.FirstName, &row.LastName, &row.SubdivisionID, &row.AcknowledgedAt); err != nil {
			databaseError(w, err)
			return
		}
		if row.AcknowledgedAt != nil {
			count++
		}
		out = append(out, row)
	}
	if err = rows.Err(); err != nil {
		databaseError(w, err)
		return
	}
	adminapi.JSON(w, 200, map[string]any{"version": version, "version_id": vid, "total": len(out), "acknowledged": count, "items": out})
}
