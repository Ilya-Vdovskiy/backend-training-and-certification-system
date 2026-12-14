package subdivision

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	core_auth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	core_http_server "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/server"
	core_http_types "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/types"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/resourcescope"
	core_postgres_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

type Handler struct {
	pool core_postgres_pool.TransactionalPool
}

func NewHandler(pool core_postgres_pool.TransactionalPool) *Handler { return &Handler{pool: pool} }
func (h *Handler) Routes() []core_http_server.Route {
	return []core_http_server.Route{
		{Method: http.MethodPost, Path: "/admin/subdivisions", Handler: h.Create},
		{Method: http.MethodGet, Path: "/admin/subdivisions", Handler: h.List},
		{Method: http.MethodGet, Path: "/admin/subdivisions/{id}", Handler: h.Get},
		{Method: http.MethodPatch, Path: "/admin/subdivisions/{id}", Handler: h.Patch},
		{Method: http.MethodDelete, Path: "/admin/subdivisions/{id}", Handler: h.Delete},
		{Method: http.MethodPost, Path: "/admin/subdivisions/{id}/restore", Handler: h.Restore},
	}
}

type Subdivision struct {
	ID             uuid.UUID  `json:"id"`
	OrganizationID uuid.UUID  `json:"organization_id"`
	Name           string     `json:"name"`
	Description    *string    `json:"description"`
	IsActive       bool       `json:"is_active"`
	ArchivedAt     *time.Time `json:"archived_at"`
}

const columns = `id, organization_id, name, description, is_active, archived_at`

func scan(s interface{ Scan(...any) error }) (Subdivision, error) {
	var v Subdivision
	err := s.Scan(&v.ID, &v.OrganizationID, &v.Name, &v.Description, &v.IsActive, &v.ArchivedAt)
	return v, err
}
func canWrite(p core_auth.Principal) bool { return p.Role == "owner" }
func nameOK(s string) bool                { n := len([]rune(strings.TrimSpace(s))); return n >= 1 && n <= 50 }
func descriptionOK(s *string) bool        { return s == nil || len([]rune(*s)) <= 150 }
func dbStatus(err error) int {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505":
			return http.StatusConflict
		case "23503", "23514", "22001":
			return http.StatusBadRequest
		}
	}
	return http.StatusServiceUnavailable
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	p, ok := adminapi.Principal(r)
	if !ok {
		adminapi.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !canWrite(p) {
		adminapi.Error(w, http.StatusForbidden, "forbidden")
		return
	}
	var v struct {
		Name        string  `json:"name"`
		Description *string `json:"description"`
	}
	if adminapi.Decode(r, &v) != nil || !nameOK(v.Name) || !descriptionOK(v.Description) {
		adminapi.Error(w, http.StatusBadRequest, "invalid request")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	s, err := scan(h.pool.QueryRow(ctx, `INSERT INTO lmsapp.subdivisions(organization_id,name,description) VALUES($1,$2,$3) RETURNING `+columns, p.OrganizationID, strings.TrimSpace(v.Name), v.Description))
	if err != nil {
		adminapi.Error(w, dbStatus(err), "could not create subdivision")
		return
	}
	adminapi.JSON(w, http.StatusCreated, s)
}
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	p, ok := adminapi.Principal(r)
	if !ok {
		adminapi.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	limit, offset, err := adminapi.Page(r)
	if err != nil {
		adminapi.Error(w, http.StatusBadRequest, "invalid pagination")
		return
	}
	status, valid := resourcescope.ArchiveStatus(r.URL.Query().Get("status"))
	if !valid {
		adminapi.Error(w, 400, "invalid status")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	rows, err := h.pool.Query(ctx, `SELECT `+columns+` FROM lmsapp.subdivisions WHERE organization_id=$1 AND ($5='all' OR ($5='archived')=(archived_at IS NOT NULL)) AND ($4::uuid[] IS NULL OR id=ANY($4::uuid[])) ORDER BY name,id LIMIT $2 OFFSET $3`, p.OrganizationID, limit, offset, p.ScopeIDs(), status)
	if err != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	defer rows.Close()
	result := make([]Subdivision, 0)
	for rows.Next() {
		s, e := scan(rows)
		if e != nil {
			adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
			return
		}
		result = append(result, s)
	}
	if rows.Err() != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	adminapi.JSON(w, http.StatusOK, result)
}
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	p, ok := adminapi.Principal(r)
	if !ok {
		adminapi.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id, err := adminapi.ID(r)
	if err != nil {
		adminapi.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	s, err := scan(h.pool.QueryRow(ctx, `SELECT `+columns+` FROM lmsapp.subdivisions WHERE id=$1 AND organization_id=$2 AND ($3::uuid[] IS NULL OR id=ANY($3::uuid[]))`, id, p.OrganizationID, p.ScopeIDs()))
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		adminapi.Error(w, http.StatusNotFound, "subdivision not found")
		return
	}
	if err != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	adminapi.JSON(w, http.StatusOK, s)
}
func (h *Handler) Patch(w http.ResponseWriter, r *http.Request) {
	p, ok := adminapi.Principal(r)
	if !ok {
		adminapi.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !canWrite(p) {
		adminapi.Error(w, http.StatusForbidden, "forbidden")
		return
	}
	id, err := adminapi.ID(r)
	if err != nil {
		adminapi.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	var v struct {
		Name        core_http_types.Nullable[string] `json:"name"`
		Description core_http_types.Nullable[string] `json:"description"`
	}
	if adminapi.Decode(r, &v) != nil || (!v.Name.Set && !v.Description.Set) || (v.Name.Set && (v.Name.Value == nil || !nameOK(*v.Name.Value))) || !descriptionOK(v.Description.Value) {
		adminapi.Error(w, http.StatusBadRequest, "invalid request")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	s, err := scan(h.pool.QueryRow(ctx, `UPDATE lmsapp.subdivisions SET name=COALESCE($3,name),description=CASE WHEN $4 THEN $5 ELSE description END WHERE id=$1 AND organization_id=$2 AND archived_at IS NULL RETURNING `+columns, id, p.OrganizationID, v.Name.Value, v.Description.Set, v.Description.Value))
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		adminapi.Error(w, http.StatusNotFound, "subdivision not found")
		return
	}
	if err != nil {
		adminapi.Error(w, dbStatus(err), "could not update subdivision")
		return
	}
	adminapi.JSON(w, http.StatusOK, s)
}
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	p, ok := adminapi.Principal(r)
	if !ok {
		adminapi.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !canWrite(p) {
		adminapi.Error(w, http.StatusForbidden, "forbidden")
		return
	}
	id, err := adminapi.ID(r)
	if err != nil {
		adminapi.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	var moveTo uuid.UUID
	if raw := r.URL.Query().Get("move_to"); raw != "" {
		moveTo, err = uuid.Parse(raw)
		if err != nil || moveTo == uuid.Nil || moveTo == id {
			adminapi.Error(w, http.StatusBadRequest, "invalid destination subdivision")
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	defer tx.Rollback(ctx)

	// Employee creation, transfer and restoration take the same organization lock.
	var orgID uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT id FROM lmsapp.organizations WHERE id=$1 FOR UPDATE`, p.OrganizationID).Scan(&orgID); err != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	var active bool
	err = tx.QueryRow(ctx, `SELECT is_active FROM lmsapp.subdivisions WHERE id=$1 AND organization_id=$2 FOR UPDATE`, id, orgID).Scan(&active)
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		adminapi.Error(w, http.StatusNotFound, "subdivision not found")
		return
	}
	if err != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	if !active {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	var inUse bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(
		SELECT 1 FROM lmsapp.users u WHERE u.organization_id=$1 AND u.archived_at IS NULL
		AND (u.subdivision_id=$2 OR EXISTS (
			SELECT 1 FROM lmsapp.admin_subdivisions a
			WHERE a.organization_id=u.organization_id AND a.user_id=u.id AND a.subdivision_id=$2
		)))`, orgID, id).Scan(&inUse)
	if err != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	if inUse && moveTo == uuid.Nil {
		adminapi.Error(w, http.StatusConflict, "choose an active subdivision before archiving")
		return
	}
	if inUse {
		if err = resourcescope.Validate(ctx, tx, p, []uuid.UUID{moveTo}); errors.Is(err, resourcescope.ErrInvalid) {
			adminapi.Error(w, http.StatusBadRequest, "invalid destination subdivision")
			return
		}
		if err != nil || moveAccounts(ctx, tx, orgID, id, moveTo) != nil {
			adminapi.Error(w, http.StatusServiceUnavailable, "could not move accounts")
			return
		}
	}

	if _, err = tx.Exec(ctx, `UPDATE lmsapp.subdivisions SET is_active=false,archived_at=now() WHERE id=$1 AND organization_id=$2`, id, orgID); err != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "could not archive subdivision")
		return
	}
	if err = tx.Commit(ctx); err != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "could not archive subdivision")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func moveAccounts(ctx context.Context, tx core_postgres_pool.Tx, org, from, to uuid.UUID) error {
	// Move an administrator's primary scope with their account. Administrators
	// based elsewhere lose the archived scope and retain their existing scopes.
	if _, err := tx.Exec(ctx, `INSERT INTO lmsapp.admin_subdivisions(organization_id,user_id,subdivision_id)
		SELECT organization_id,id,$3 FROM lmsapp.users
		WHERE organization_id=$1 AND subdivision_id=$2 AND role='admin' AND archived_at IS NULL
		ON CONFLICT DO NOTHING`, org, from, to); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM lmsapp.admin_subdivisions a USING lmsapp.users u
		WHERE a.organization_id=$1 AND a.subdivision_id=$2
		AND u.id=a.user_id AND u.organization_id=a.organization_id AND u.archived_at IS NULL`, org, from); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE lmsapp.users SET subdivision_id=$3
		WHERE organization_id=$1 AND subdivision_id=$2 AND archived_at IS NULL`, org, from, to)
	return err
}

func (h *Handler) Restore(w http.ResponseWriter, r *http.Request) {
	p, ok := adminapi.Principal(r)
	if !ok || !canWrite(p) {
		adminapi.Error(w, 403, "forbidden")
		return
	}
	id, err := adminapi.ID(r)
	if err != nil || id == uuid.Nil {
		adminapi.Error(w, 400, "invalid id")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	item, err := scan(h.pool.QueryRow(ctx, `UPDATE lmsapp.subdivisions SET is_active=true,archived_at=NULL WHERE organization_id=$1 AND id=$2 AND archived_at IS NOT NULL RETURNING `+columns, p.OrganizationID, id))
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		adminapi.Error(w, 404, "archived subdivision not found")
		return
	}
	if err != nil {
		adminapi.Error(w, dbStatus(err), "could not restore subdivision")
		return
	}
	adminapi.JSON(w, 200, item)
}
