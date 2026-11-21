package workforce

import (
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	"github.com/google/uuid"
	"net/http"
	"strings"
)

func (h *Handler) positions(w http.ResponseWriter, r *http.Request) {
	p, ok := identity(w, r)
	if !ok {
		return
	}
	h.list(w, r, p, `SELECT to_jsonb(p) row FROM lmsapp.job_positions p WHERE organization_id=$1 AND ($2::uuid[] IS NULL OR true) AND $3::uuid IS NOT NULL ORDER BY name,id`)
}
func (h *Handler) savePosition(w http.ResponseWriter, r *http.Request) {
	p, ok := identity(w, r)
	if !ok {
		return
	}
	if p.Role != "owner" {
		fail(w, errDenied)
		return
	}
	var v struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		IsActive    bool   `json:"is_active"`
	}
	if !decode(w, r, &v) {
		return
	}
	if !titleOK(v.Name, 50) || len(v.Description) > 10000 {
		fail(w, errInvalid)
		return
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	if r.Method == "POST" {
		h.json(w, ctx, `INSERT INTO lmsapp.job_positions(organization_id,name,description,is_active) VALUES($1,$2,$3,$4) RETURNING to_jsonb(job_positions)`, p.OrganizationID, strings.TrimSpace(v.Name), v.Description, v.IsActive)
	} else {
		id, e := pathID(r)
		if e != nil {
			fail(w, e)
			return
		}
		h.json(w, ctx, `UPDATE lmsapp.job_positions SET name=$3,description=$4,is_active=$5 WHERE organization_id=$1 AND id=$2 RETURNING to_jsonb(job_positions)`, p.OrganizationID, id, strings.TrimSpace(v.Name), v.Description, v.IsActive)
	}
}
func (h *Handler) memberships(w http.ResponseWriter, r *http.Request) {
	p, ok := identity(w, r)
	if !ok {
		return
	}
	h.list(w, r, p, `SELECT jsonb_build_object('user_id',u.id,'name',u.last_name||' '||u.first_name,'subdivision_id',u.subdivision_id,'position_id',m.position_id,'position_name',j.name) row FROM lmsapp.users u LEFT JOIN lmsapp.position_memberships m ON m.user_id=u.id AND m.organization_id=$1 LEFT JOIN lmsapp.job_positions j ON j.id=m.position_id WHERE u.organization_id=$1 AND u.role='employee' AND u.archived_at IS NULL AND ($2::uuid[] IS NULL OR u.subdivision_id=ANY($2)) AND $3::uuid IS NOT NULL ORDER BY u.last_name,u.id`)
}
func (h *Handler) assignPosition(w http.ResponseWriter, r *http.Request) {
	p, ok := identity(w, r)
	if !ok {
		return
	}
	var v struct {
		UserID     uuid.UUID `json:"user_id"`
		PositionID uuid.UUID `json:"position_id"`
	}
	if !decode(w, r, &v) {
		return
	}
	if v.UserID == uuid.Nil || v.PositionID == uuid.Nil {
		fail(w, errInvalid)
		return
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	tx, e := h.db.Begin(ctx)
	if e != nil {
		fail(w, e)
		return
	}
	defer tx.Rollback(ctx)
	var name string
	e = tx.QueryRow(ctx, `SELECT j.name FROM lmsapp.users u JOIN lmsapp.job_positions j ON j.organization_id=u.organization_id AND j.id=$3 AND j.is_active WHERE u.organization_id=$1 AND u.id=$2 AND u.role='employee' AND u.archived_at IS NULL AND ($4::uuid[] IS NULL OR u.subdivision_id=ANY($4)) FOR UPDATE OF u`, p.OrganizationID, v.UserID, v.PositionID, p.ScopeIDs()).Scan(&name)
	if e != nil {
		fail(w, e)
		return
	}
	_, e = tx.Exec(ctx, `INSERT INTO lmsapp.position_memberships(organization_id,user_id,position_id) VALUES($1,$2,$3) ON CONFLICT(user_id) DO UPDATE SET position_id=excluded.position_id,assigned_at=now()`, p.OrganizationID, v.UserID, v.PositionID)
	if e == nil {
		_, e = tx.Exec(ctx, `UPDATE lmsapp.users SET position=$3 WHERE organization_id=$1 AND id=$2`, p.OrganizationID, v.UserID, name)
	}
	if e == nil {
		e = tx.Commit(ctx)
	}
	if e != nil {
		fail(w, e)
		return
	}
	adminapi.JSON(w, 200, map[string]any{"user_id": v.UserID, "position_id": v.PositionID})
}
