package onboarding

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/resourcescope"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/user"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const manageableUser = `u.organization_id=$2 AND u.archived_at IS NULL AND u.role IN ('admin','employee') AND (u.status='active' OR (u.role='employee' AND u.status='training')) AND ($3='owner' OR ($3='admin' AND u.role='employee' AND u.subdivision_id=ANY($4::uuid[])))`

func lockOrganization(ctx context.Context, tx pool.Tx, p coreauth.Principal) error {
	var id uuid.UUID
	return tx.QueryRow(ctx, `SELECT id FROM lmsapp.organizations WHERE id=$1 AND is_active AND archived_at IS NULL FOR UPDATE`, p.OrganizationID).Scan(&id)
}
func (h *Handler) CreateInvitation(w http.ResponseWriter, r *http.Request) {
	p, ok := manager(r)
	if !ok {
		adminapi.Error(w, 403, "forbidden")
		return
	}
	var body struct {
		UserID uuid.UUID        `json:"user_id"`
		User   *user.BulkRecord `json:"user"`
	}
	if adminapi.Decode(r, &body) != nil || (body.UserID == uuid.Nil) == (body.User == nil) || body.User != nil && !body.User.Valid(p) || body.UserID == p.UserID {
		adminapi.Error(w, 400, "invalid request")
		return
	}
	token, hash, err := secret()
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	var passwordHash []byte
	if body.User != nil {
		random, _, e := secret()
		if e != nil {
			adminapi.Error(w, 503, "service unavailable")
			return
		}
		passwordHash, err = bcrypt.GenerateFromPassword([]byte(random), 12)
		if err != nil {
			adminapi.Error(w, 503, "service unavailable")
			return
		}
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	defer tx.Rollback(ctx)
	if lockOrganization(ctx, tx, p) != nil {
		adminapi.Error(w, 409, "organization unavailable")
		return
	}
	if body.User != nil {
		if resourcescope.Validate(ctx, tx, p, []uuid.UUID{body.User.SubdivisionID}) != nil {
			adminapi.Error(w, 400, "invalid subdivision")
			return
		}
		body.UserID, err = user.InsertBulk(ctx, tx, p, *body.User, string(passwordHash))
		if err != nil {
			adminapi.Error(w, dbStatus(err), "could not create account")
			return
		}
	}
	var revision int64
	var login string
	err = tx.QueryRow(ctx, `SELECT u.security_revision,a.login FROM lmsapp.users u JOIN lmsapp.auth_details a ON a.user_id=u.id WHERE u.id=$1 AND `+manageableUser+` FOR UPDATE OF u`, body.UserID, p.OrganizationID, p.Role, p.ScopeIDs()).Scan(&revision, &login)
	if errors.Is(err, pool.ErrNoRows) {
		adminapi.Error(w, 404, "user not found or invitation not allowed")
		return
	}
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	expires := time.Now().Add(72 * time.Hour)
	var id uuid.UUID
	err = tx.QueryRow(ctx, `INSERT INTO lmsapp.user_invitations(organization_id,user_id,created_by,user_revision,token_hash,expires_at) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, p.OrganizationID, body.UserID, p.UserID, revision, hash, expires).Scan(&id)
	if err != nil {
		adminapi.Error(w, dbStatus(err), "pending invitation already exists; rotate its link")
		return
	}
	if err = tx.Commit(ctx); err != nil {
		adminapi.Error(w, dbStatus(err), "could not create invitation")
		return
	}
	invitationLink(w, 201, id, body.UserID, token, login, expires)
}
func invitationLink(w http.ResponseWriter, status int, id, userID uuid.UUID, token, login string, expires time.Time) {
	adminapi.JSON(w, status, map[string]any{"id": id, "user_id": userID, "accept_path": "/invite#token=" + token, "login": login, "expires_at": expires})
}
func (h *Handler) ListInvitations(w http.ResponseWriter, r *http.Request) {
	p, ok := manager(r)
	if !ok {
		adminapi.Error(w, 403, "forbidden")
		return
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	rows, err := h.pool.Query(ctx, `SELECT i.id,i.user_id,u.first_name,u.last_name,u.email,i.created_at,i.expires_at,i.accepted_at,i.revoked_at FROM lmsapp.user_invitations i JOIN lmsapp.users u ON u.id=i.user_id WHERE i.organization_id=$1 AND ($2='owner' OR ($2='admin' AND u.role='employee' AND u.subdivision_id=ANY($3::uuid[]))) ORDER BY i.created_at DESC LIMIT 100`, p.OrganizationID, p.Role, p.ScopeIDs())
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	defer rows.Close()
	result := []map[string]any{}
	for rows.Next() {
		var id, userID uuid.UUID
		var first, last, email string
		var created, expires time.Time
		var accepted, revoked *time.Time
		if rows.Scan(&id, &userID, &first, &last, &email, &created, &expires, &accepted, &revoked) != nil {
			adminapi.Error(w, 503, "service unavailable")
			return
		}
		status := "pending"
		if revoked != nil {
			status = "revoked"
		} else if accepted != nil {
			status = "accepted"
		} else if !expires.After(time.Now()) {
			status = "expired"
		}
		result = append(result, map[string]any{"id": id, "user_id": userID, "first_name": first, "last_name": last, "email": email, "created_at": created, "expires_at": expires, "status": status})
	}
	if rows.Err() != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	adminapi.JSON(w, 200, result)
}
func (h *Handler) RotateInvitation(w http.ResponseWriter, r *http.Request) {
	h.changeInvitation(w, r, true)
}
func (h *Handler) RevokeInvitation(w http.ResponseWriter, r *http.Request) {
	h.changeInvitation(w, r, false)
}
func (h *Handler) changeInvitation(w http.ResponseWriter, r *http.Request, rotate bool) {
	p, ok := manager(r)
	if !ok {
		adminapi.Error(w, 403, "forbidden")
		return
	}
	id, err := adminapi.ID(r)
	if err != nil || id == uuid.Nil {
		adminapi.Error(w, 400, "invalid invitation")
		return
	}
	token, hash, err := secret()
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	expires := time.Now().Add(72 * time.Hour)
	ctx, cancel := h.ctx(r)
	defer cancel()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	defer tx.Rollback(ctx)
	if lockOrganization(ctx, tx, p) != nil {
		adminapi.Error(w, 409, "organization unavailable")
		return
	}
	var userID uuid.UUID
	var login string
	err = tx.QueryRow(ctx, `SELECT u.id,a.login FROM lmsapp.users u JOIN lmsapp.user_invitations i ON i.user_id=u.id JOIN lmsapp.auth_details a ON a.user_id=u.id WHERE i.id=$1 AND `+manageableUser+` AND i.organization_id=$2 AND i.accepted_at IS NULL AND i.revoked_at IS NULL FOR UPDATE OF u`, id, p.OrganizationID, p.Role, p.ScopeIDs()).Scan(&userID, &login)
	if errors.Is(err, pool.ErrNoRows) {
		adminapi.Error(w, 404, "pending invitation not found")
		return
	}
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	var tag pool.CommandTag
	if rotate {
		tag, err = tx.Exec(ctx, `UPDATE lmsapp.user_invitations i SET token_hash=$2,expires_at=$3,created_by=$4,user_revision=u.security_revision FROM lmsapp.users u WHERE i.id=$1 AND u.id=i.user_id AND i.accepted_at IS NULL AND i.revoked_at IS NULL`, id, hash, expires, p.UserID)
	} else {
		tag, err = tx.Exec(ctx, `UPDATE lmsapp.user_invitations SET revoked_at=now() WHERE id=$1 AND accepted_at IS NULL AND revoked_at IS NULL`, id)
	}
	if err != nil {
		adminapi.Error(w, dbStatus(err), "could not change invitation")
		return
	}
	if tag.RowsAffected() != 1 {
		adminapi.Error(w, 409, "invitation changed concurrently")
		return
	}
	if tx.Commit(ctx) != nil {
		adminapi.Error(w, 503, "could not change invitation")
		return
	}
	if rotate {
		invitationLink(w, 200, id, userID, token, login, expires)
	} else {
		w.WriteHeader(204)
	}
}

// Creator authority is checked again at acceptance, including current department scope.
const validInvitation = `i.token_hash=$1 AND i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.expires_at>now() AND i.user_revision=u.security_revision
 AND u.archived_at IS NULL AND u.role IN ('admin','employee') AND (u.status='active' OR (u.role='employee' AND u.status='training'))
 AND o.is_active AND o.archived_at IS NULL AND c.organization_id=u.organization_id AND c.status='active' AND c.archived_at IS NULL
 AND (c.role='owner' OR (c.role='admin' AND u.role='employee' AND EXISTS(SELECT 1 FROM lmsapp.admin_subdivisions a WHERE a.user_id=c.id AND a.organization_id=u.organization_id AND a.subdivision_id=u.subdivision_id)))
 AND EXISTS(SELECT 1 FROM lmsapp.subdivisions s WHERE s.id=u.subdivision_id AND s.organization_id=u.organization_id AND s.is_active AND s.archived_at IS NULL)`
const invitationJoins = ` FROM lmsapp.user_invitations i JOIN lmsapp.users u ON u.id=i.user_id JOIN lmsapp.organizations o ON o.id=i.organization_id JOIN lmsapp.users c ON c.id=i.created_by `

func (h *Handler) InspectInvitation(w http.ResponseWriter, r *http.Request) {
	if !h.publicAllowed(w, r) {
		return
	}
	defer func() { <-h.slots }()
	var body struct {
		Token string `json:"token"`
	}
	if adminapi.Decode(r, &body) != nil {
		adminapi.Error(w, 400, "invalid invitation")
		return
	}
	hash, ok := hashToken(body.Token)
	if !ok {
		adminapi.Error(w, 400, "invalid invitation")
		return
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	var org string
	var expires time.Time
	err := h.pool.QueryRow(ctx, `SELECT o.name,i.expires_at`+invitationJoins+`WHERE `+validInvitation, hash).Scan(&org, &expires)
	if err != nil {
		if errors.Is(err, pool.ErrNoRows) {
			adminapi.Error(w, 410, "invitation unavailable")
		} else {
			adminapi.Error(w, 503, "service unavailable")
		}
		return
	}
	adminapi.JSON(w, 200, map[string]any{"organization_name": org, "expires_at": expires})
}
func (h *Handler) AcceptInvitation(w http.ResponseWriter, r *http.Request) {
	if !h.publicAllowed(w, r) {
		return
	}
	defer func() { <-h.slots }()
	var body struct {
		Token       string `json:"token"`
		NewPassword string `json:"new_password"`
	}
	if adminapi.Decode(r, &body) != nil || len(body.NewPassword) < 12 || len(body.NewPassword) > 72 || strings.TrimSpace(body.NewPassword) == "" {
		adminapi.Error(w, 400, "invalid request")
		return
	}
	hash, ok := hashToken(body.Token)
	if !ok {
		adminapi.Error(w, 400, "invalid invitation")
		return
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(body.NewPassword), 12)
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	defer tx.Rollback(ctx)
	// Lock organization, then users, then invitation: same order as account administration.
	var org, userID, inviteID uuid.UUID
	err = tx.QueryRow(ctx, `SELECT i.organization_id`+invitationJoins+`WHERE `+validInvitation, hash).Scan(&org)
	if errors.Is(err, pool.ErrNoRows) {
		adminapi.Error(w, 410, "invitation unavailable")
		return
	}
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	if lockOrganization(ctx, tx, coreauth.Principal{OrganizationID: org}) != nil {
		adminapi.Error(w, 410, "invitation unavailable")
		return
	}
	err = tx.QueryRow(ctx, `SELECT u.id,i.id`+invitationJoins+`WHERE `+validInvitation+` FOR UPDATE OF u,c,i`, hash).Scan(&userID, &inviteID)
	if errors.Is(err, pool.ErrNoRows) {
		adminapi.Error(w, 410, "invitation unavailable")
		return
	}
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	tag, err := tx.Exec(ctx, `UPDATE lmsapp.user_invitations SET accepted_at=now() WHERE id=$1 AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at>now()`, inviteID)
	if err != nil || tag.RowsAffected() != 1 {
		adminapi.Error(w, 409, "invitation changed concurrently")
		return
	}
	tag, err = tx.Exec(ctx, `UPDATE lmsapp.auth_details SET password_hash=$2,must_change_password=false WHERE user_id=$1`, userID, string(passwordHash))
	if err != nil || tag.RowsAffected() != 1 {
		adminapi.Error(w, 503, "could not set password")
		return
	}
	if tx.Commit(ctx) != nil {
		adminapi.Error(w, 503, "could not accept invitation")
		return
	}
	adminapi.JSON(w, 200, map[string]any{"accepted": true, "login_path": "/login"})
}
