package user

import (
	"context"
	"errors"
	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"net/http"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/resourcescope"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

// Restore keeps the account, credentials and training history, and requires an
// active primary subdivision and all managed subdivisions before reactivation.
func (h *Handler) Restore(w http.ResponseWriter, r *http.Request) {
	p, ok := adminapi.Principal(r)
	if !ok {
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
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	defer tx.Rollback(ctx)
	var org uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT id FROM lmsapp.organizations WHERE id=$1 FOR UPDATE`, p.OrganizationID).Scan(&org); err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	current, err := scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM lmsapp.users WHERE organization_id=$1 AND id=$2 FOR UPDATE`, p.OrganizationID, id))
	if errors.Is(err, pool.ErrNoRows) {
		adminapi.Error(w, 404, "user not found")
		return
	}
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	if !canRestoreUser(p, current) {
		adminapi.Error(w, 403, "change not allowed")
		return
	}
	if current.Status != "archived" || current.ArchivedAt == nil {
		adminapi.Error(w, 409, "user is not archived")
		return
	}
	ids := []uuid.UUID{*current.SubdivisionID}
	scopes := []uuid.UUID{}
	if current.Role == "admin" {
		if err = tx.QueryRow(ctx, `SELECT ARRAY(SELECT subdivision_id FROM lmsapp.admin_subdivisions WHERE organization_id=$1 AND user_id=$2 ORDER BY subdivision_id)`, p.OrganizationID, id).Scan(&scopes); err != nil {
			adminapi.Error(w, 503, "service unavailable")
			return
		}
		if len(scopes) == 0 || !resourcescope.Contains(scopes, *current.SubdivisionID) {
			adminapi.Error(w, 409, "administrator requires managed primary subdivision")
			return
		}
		ids = appendUnique(scopes, *current.SubdivisionID)
	}
	if err = resourcescope.Validate(ctx, tx, p, ids); err != nil {
		adminapi.Error(w, 409, "restore subdivisions before restoring user")
		return
	}
	restored, err := scan(tx.QueryRow(ctx, `UPDATE lmsapp.users SET status='active',archived_at=NULL WHERE organization_id=$1 AND id=$2 RETURNING `+columns, p.OrganizationID, id))
	if err != nil {
		adminapi.Error(w, dbStatus(err), "could not restore user")
		return
	}
	if err = tx.Commit(ctx); err != nil {
		adminapi.Error(w, 503, "could not restore user")
		return
	}
	restored.SubdivisionIDs = scopes
	adminapi.JSON(w, 200, restored)
}

func canRestoreUser(p coreauth.Principal, u User) bool {
	if u.SubdivisionID == nil {
		return false
	}
	if p.Role == "owner" {
		return u.Role == "admin" || u.Role == "employee"
	}
	return p.Role == "admin" && u.Role == "employee" && p.CanAccessSubdivision(*u.SubdivisionID)
}
