package organizationhttp

import (
	"errors"
	"net/http"
	"strings"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type platformOwner struct {
	ID        uuid.UUID `json:"id"`
	FirstName string    `json:"first_name"`
	LastName  string    `json:"last_name"`
	Email     string    `json:"email"`
	Login     string    `json:"login"`
	Status    string    `json:"status"`
}
type platformOrganization struct {
	Organization
	Owner *platformOwner `json:"owner"`
}

func platformPrincipal(r *http.Request) (coreauth.Principal, bool) {
	p, ok := coreauth.FromContext(r.Context())
	return p, ok && p.Role == "super_admin" && p.ActorID == uuid.Nil
}

func (h *Handler) platformList(w http.ResponseWriter, r *http.Request) {
	if _, ok := platformPrincipal(r); !ok {
		fail(w, 403)
		return
	}
	limit, offset, err := adminapi.Page(r)
	if err != nil {
		fail(w, 400)
		return
	}
	search := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(search)) > 100 {
		fail(w, 400)
		return
	}
	ctx, cancel := h.context(r)
	defer cancel()
	var total int
	if err = h.pool.QueryRow(ctx, `SELECT count(*) FROM lmsapp.organizations WHERE $1='' OR strpos(lower(name||' '||email),lower($1))>0`, search).Scan(&total); err != nil {
		fail(w, 503)
		return
	}
	// The owner index guarantees at most one non-archived leader per organization.
	rows, err := h.pool.Query(ctx, `SELECT o.id,o.name,o.email,o.city,o.street,o.house_number,o.venue_type,o.logo_url,o.phone_number,o.is_active,o.archived_at,o.created_at,o.updated_at,u.id,u.first_name,u.last_name,u.email,a.login,u.status::text FROM lmsapp.organizations o LEFT JOIN lmsapp.users u ON u.organization_id=o.id AND u.role='owner' AND u.archived_at IS NULL LEFT JOIN lmsapp.auth_details a ON a.user_id=u.id WHERE $3='' OR strpos(lower(o.name||' '||o.email),lower($3))>0 ORDER BY o.created_at DESC,o.id LIMIT $1 OFFSET $2`, limit, offset, search)
	if err != nil {
		fail(w, 503)
		return
	}
	defer rows.Close()
	items := []platformOrganization{}
	for rows.Next() {
		var item platformOrganization
		var id *uuid.UUID
		var first, last, email, login, status *string
		o := &item.Organization
		if err = rows.Scan(&o.ID, &o.Name, &o.Email, &o.City, &o.Street, &o.HouseNumber, &o.VenueType, &o.LogoURL, &o.PhoneNumber, &o.IsActive, &o.ArchivedAt, &o.CreatedAt, &o.UpdatedAt, &id, &first, &last, &email, &login, &status); err != nil {
			fail(w, 503)
			return
		}
		if id != nil && first != nil && last != nil && email != nil && login != nil && status != nil {
			item.Owner = &platformOwner{*id, *first, *last, *email, *login, *status}
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		fail(w, 503)
		return
	}
	write(w, 200, map[string]any{"items": items, "total": total, "limit": limit, "offset": offset})
}

func (h *Handler) platformCreate(w http.ResponseWriter, r *http.Request) {
	p, ok := platformPrincipal(r)
	if !ok {
		fail(w, 403)
		return
	}
	var body struct {
		Organization input             `json:"organization"`
		Owner        initialOwnerInput `json:"owner"`
	}
	if decode(r, &body) != nil {
		fail(w, 400)
		return
	}
	if body.Organization.PhoneNumber != nil && strings.TrimSpace(*body.Organization.PhoneNumber) == "" {
		body.Organization.PhoneNumber = nil
	}
	if !valid(body.Organization) || !body.Owner.normalizeAndValidate() || body.Organization.LogoURL != nil {
		fail(w, 400)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(body.Owner.Password), 12)
	if err != nil {
		fail(w, 503)
		return
	}
	ctx, cancel := h.context(r)
	defer cancel()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		fail(w, 503)
		return
	}
	defer tx.Rollback(ctx)
	in := body.Organization
	o, err := scan(tx.QueryRow(ctx, `INSERT INTO lmsapp.organizations(name,email,city,street,house_number,venue_type,phone_number) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING `+columns, strings.TrimSpace(in.Name), strings.ToLower(strings.TrimSpace(in.Email)), strings.TrimSpace(in.City), strings.TrimSpace(in.Street), strings.TrimSpace(in.HouseNumber), in.VenueType, in.PhoneNumber))
	if err != nil {
		platformError(w, err)
		return
	}
	var user uuid.UUID
	owner := body.Owner
	if err = tx.QueryRow(ctx, `INSERT INTO lmsapp.users(organization_id,last_name,first_name,role,status,position,email) VALUES($1,$2,$3,'owner','active','Руководитель',$4) RETURNING id`, o.ID, owner.LastName, owner.FirstName, owner.Email).Scan(&user); err != nil {
		platformError(w, err)
		return
	}
	if _, err = tx.Exec(ctx, `INSERT INTO lmsapp.auth_details(user_id,login,password_hash,must_change_password) VALUES($1,$2,$3,true)`, user, owner.Login, string(hash)); err != nil {
		platformError(w, err)
		return
	}
	if _, err = tx.Exec(ctx, `INSERT INTO lmsapp.platform_audit_events(actor_id,organization_id,target_user_id,action) VALUES($1,$2,$3,'create_organization')`, p.UserID, o.ID, user); err != nil {
		platformError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		platformError(w, err)
		return
	}
	write(w, 201, platformOrganization{Organization: o, Owner: &platformOwner{ID: user, FirstName: owner.FirstName, LastName: owner.LastName, Email: owner.Email, Login: owner.Login, Status: "active"}})
}
func platformError(w http.ResponseWriter, err error) {
	if conflict(err) {
		fail(w, 409)
	} else if errors.Is(err, pool.ErrNoRows) {
		fail(w, 404)
	} else {
		fail(w, 503)
	}
}

// platformRestore re-enables a historical organization without changing any
// individual account, department, resource or training record.
func (h *Handler) platformRestore(w http.ResponseWriter, r *http.Request) {
	p, ok := platformPrincipal(r)
	if !ok {
		fail(w, http.StatusForbidden)
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil {
		fail(w, http.StatusBadRequest)
		return
	}
	ctx, cancel := h.context(r)
	defer cancel()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		platformError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	restored, err := scan(tx.QueryRow(ctx, `UPDATE lmsapp.organizations SET is_active=true,archived_at=NULL WHERE id=$1 AND (NOT is_active OR archived_at IS NOT NULL) RETURNING `+columns, id))
	if errors.Is(err, pool.ErrNoRows) {
		var exists bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.organizations WHERE id=$1)`, id).Scan(&exists); err != nil {
			platformError(w, err)
		} else if exists {
			fail(w, http.StatusConflict)
		} else {
			fail(w, http.StatusNotFound)
		}
		return
	}
	if err != nil {
		platformError(w, err)
		return
	}
	if _, err = tx.Exec(ctx, `INSERT INTO lmsapp.platform_audit_events(actor_id,organization_id,action) VALUES($1,$2,'restore_organization')`, p.UserID, id); err != nil {
		platformError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		platformError(w, err)
		return
	}
	write(w, http.StatusOK, restored)
}
