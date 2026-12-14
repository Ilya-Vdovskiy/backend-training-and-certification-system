package onboarding

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

func lockOrganization(ctx context.Context, tx pool.Tx, p coreauth.Principal) error {
	var id uuid.UUID
	return tx.QueryRow(ctx, `SELECT id FROM lmsapp.organizations WHERE id=$1 AND is_active AND archived_at IS NULL FOR UPDATE`, p.OrganizationID).Scan(&id)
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
