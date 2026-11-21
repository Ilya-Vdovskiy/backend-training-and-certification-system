package operations

import (
	"net/http"
	"time"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	"github.com/google/uuid"
)

type Limits struct {
	OrganizationID   uuid.UUID  `json:"organization_id"`
	Name             string     `json:"organization_name"`
	PlanName         string     `json:"plan_name"`
	MaxUsers         int        `json:"max_users"`
	MaxStorageBytes  int64      `json:"max_storage_bytes"`
	MaxUploadBytes   int64      `json:"max_upload_bytes"`
	ServiceUntil     *time.Time `json:"service_until"`
	UsedUsers        int        `json:"used_users"`
	UsedStorageBytes int64      `json:"used_storage_bytes"`
}

const limitsSelect = `SELECT o.id,o.name,l.plan_name,l.max_users,l.max_storage_bytes,l.max_upload_bytes,l.service_until,(SELECT count(*) FROM lmsapp.users u WHERE u.organization_id=o.id AND u.role<>'super_admin' AND u.archived_at IS NULL AND u.status<>'archived'),(SELECT COALESCE(sum(size_bytes),0) FROM lmsapp.media_assets m WHERE m.organization_id=o.id) FROM lmsapp.organization_limits l JOIN lmsapp.organizations o ON o.id=l.organization_id`

func scanLimits(row interface{ Scan(...any) error }) (Limits, error) {
	var v Limits
	err := row.Scan(&v.OrganizationID, &v.Name, &v.PlanName, &v.MaxUsers, &v.MaxStorageBytes, &v.MaxUploadBytes, &v.ServiceUntil, &v.UsedUsers, &v.UsedStorageBytes)
	return v, err
}
func (h *Handler) usage(w http.ResponseWriter, r *http.Request) {
	p, ok := coreauth.FromContext(r.Context())
	if !ok || (p.Role != "owner" && p.Role != "admin") {
		adminapi.Error(w, 403, "insufficient permissions")
		return
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	v, err := scanLimits(h.db.QueryRow(ctx, limitsSelect+` WHERE o.id=$1`, p.OrganizationID))
	if err != nil {
		databaseError(w, err)
		return
	}
	if p.Role == "admin" {
		v.UsedUsers = 0
		v.UsedStorageBytes = 0
	}
	adminapi.JSON(w, 200, v)
}
func (h *Handler) allLimits(w http.ResponseWriter, r *http.Request) {
	if _, ok := platform(r); !ok {
		adminapi.Error(w, 403, "platform access required")
		return
	}
	limit, offset, err := adminapi.Page(r)
	if err != nil {
		adminapi.Error(w, 400, "invalid pagination")
		return
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	rows, err := h.db.Query(ctx, limitsSelect+` ORDER BY o.name,o.id LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	items := []Limits{}
	for rows.Next() {
		v, e := scanLimits(rows)
		if e != nil {
			databaseError(w, e)
			return
		}
		items = append(items, v)
	}
	if rows.Err() != nil {
		databaseError(w, rows.Err())
		return
	}
	adminapi.JSON(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}
func (h *Handler) updateLimits(w http.ResponseWriter, r *http.Request) {
	if _, ok := platform(r); !ok {
		adminapi.Error(w, 403, "platform access required")
		return
	}
	id, err := adminapi.ID(r)
	if err != nil || id == uuid.Nil {
		adminapi.Error(w, 400, "invalid organization")
		return
	}
	var in struct {
		PlanName        string     `json:"plan_name"`
		MaxUsers        int        `json:"max_users"`
		MaxStorageBytes int64      `json:"max_storage_bytes"`
		MaxUploadBytes  int64      `json:"max_upload_bytes"`
		ServiceUntil    *time.Time `json:"service_until"`
	}
	if adminapi.Decode(r, &in) != nil || len([]rune(in.PlanName)) < 1 || len([]rune(in.PlanName)) > 80 || in.MaxUsers < 1 || in.MaxUsers > 100000 || in.MaxStorageBytes < 1048576 || in.MaxStorageBytes > 1099511627776 || in.MaxUploadBytes < 65536 || in.MaxUploadBytes > 1073741824 || in.MaxUploadBytes > in.MaxStorageBytes {
		adminapi.Error(w, 400, "invalid limits")
		return
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	var locked uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT id FROM lmsapp.organizations WHERE id=$1 FOR UPDATE`, id).Scan(&locked); err != nil {
		databaseError(w, err)
		return
	}
	var users int
	var storage int64
	if err = tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM lmsapp.users WHERE organization_id=$1 AND role<>'super_admin' AND archived_at IS NULL AND status<>'archived'),(SELECT COALESCE(sum(size_bytes),0) FROM lmsapp.media_assets WHERE organization_id=$1)`, id).Scan(&users, &storage); err != nil {
		databaseError(w, err)
		return
	}
	if in.MaxUsers < users || in.MaxStorageBytes < storage {
		adminapi.Error(w, 409, "limits cannot be lower than current usage")
		return
	}
	if _, err = tx.Exec(ctx, `UPDATE lmsapp.organization_limits SET plan_name=$2,max_users=$3,max_storage_bytes=$4,max_upload_bytes=$5,service_until=$6,updated_at=NOW() WHERE organization_id=$1`, id, in.PlanName, in.MaxUsers, in.MaxStorageBytes, in.MaxUploadBytes, in.ServiceUntil); err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	v, err := scanLimits(h.db.QueryRow(ctx, limitsSelect+` WHERE o.id=$1`, id))
	if err != nil {
		databaseError(w, err)
		return
	}
	adminapi.JSON(w, 200, v)
}

// Access pauses organization business operations after an explicitly configured
// service date. Owners retain access to their limits, export and deletion request.
func (h *Handler) Access(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := coreauth.FromContext(r.Context())
		if !ok || p.Role == "super_admin" || len(r.URL.Path) < 14 || r.URL.Path[:13] == "/api/v1/auth/" {
			next.ServeHTTP(w, r)
			return
		}
		if p.Role == "owner" && (r.URL.Path == "/api/v1/admin/organization/usage" || r.URL.Path == "/api/v1/admin/organization/export.zip" || r.URL.Path == "/api/v1/admin/organization/deletion-request") {
			next.ServeHTTP(w, r)
			return
		}
		ctx, cancel := h.ctx(r)
		defer cancel()
		var expired bool
		if err := h.db.QueryRow(ctx, `SELECT service_until IS NOT NULL AND service_until<NOW() FROM lmsapp.organization_limits WHERE organization_id=$1`, p.OrganizationID).Scan(&expired); err != nil {
			databaseError(w, err)
			return
		}
		if expired {
			adminapi.Error(w, 403, "organization service period expired")
			return
		}
		next.ServeHTTP(w, r)
	})
}
