package adminauth

import (
	"context"
	"errors"
	"net/http"
	"time"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

// Impersonate issues a short session as the organization's existing owner, with
// the original operator bound to every subsequent authorization check.
func (h *Handler) Impersonate(w http.ResponseWriter, r *http.Request) {
	p, ok := coreauth.FromContext(r.Context())
	if !ok || p.Role != "super_admin" || p.ActorID != uuid.Nil {
		adminapi.Error(w, 403, "platform access required")
		return
	}
	org, err := uuid.Parse(r.PathValue("id"))
	if err != nil || org == uuid.Nil {
		adminapi.Error(w, 400, "invalid organization")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	var target uuid.UUID
	var hash string
	var revised int64
	err = h.pool.QueryRow(ctx, `SELECT u.id,a.password_hash,u.security_revision FROM lmsapp.users u JOIN lmsapp.auth_details a ON a.user_id=u.id JOIN lmsapp.organizations o ON o.id=u.organization_id WHERE u.organization_id=$1 AND u.role='owner' AND u.status='active' AND u.archived_at IS NULL AND o.is_active AND o.archived_at IS NULL`, org).Scan(&target, &hash, &revised)
	if errors.Is(err, pool.ErrNoRows) {
		adminapi.Error(w, 404, "active organization owner not found")
		return
	}
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	var actorHash string
	var actorRevision int64
	if err = h.pool.QueryRow(ctx, `SELECT a.password_hash,u.security_revision FROM lmsapp.users u JOIN lmsapp.auth_details a ON a.user_id=u.id WHERE u.id=$1 AND u.role='super_admin' AND u.status='active' AND u.archived_at IS NULL`, p.UserID).Scan(&actorHash, &actorRevision); err != nil {
		adminapi.Error(w, 401, "unauthorized")
		return
	}
	ttl := 30 * time.Minute
	if h.ttl < ttl {
		ttl = h.ttl
	}
	token, err := h.issueSession(ctx, r, claims{Subject: target, Expires: time.Now().Add(ttl).Unix(), Role: "owner", Revision: revised, PasswordDigest: passwordDigest(hash), Actor: p.UserID, ActorSession: p.SessionID, ActorRevision: actorRevision, ActorPasswordDigest: passwordDigest(actorHash)})
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	if _, err = h.pool.Exec(ctx, `INSERT INTO lmsapp.platform_audit_events(actor_id,organization_id,target_user_id,action) VALUES($1,$2,$3,'impersonate')`, p.UserID, org, target); err != nil {
		adminapi.Error(w, 503, "could not record platform access")
		return
	}
	if r.Header.Get("Authorization") == "" {
		if original, ok := h.CookieToken(r); ok {
			var expires time.Time
			if err := h.pool.QueryRow(ctx, `SELECT expires_at FROM lmsapp.user_sessions WHERE id=$1 AND revoked_at IS NULL AND expires_at>now()`, p.SessionID).Scan(&expires); err != nil {
				adminapi.Error(w, 503, "original session unavailable")
				return
			}
			h.setCookie(w, PlatformCookie, original, time.Until(expires))
			h.setCookie(w, SessionCookie, token, ttl)
			adminapi.JSON(w, 200, map[string]any{"expires_in": int64(ttl.Seconds())})
			return
		}
	}
	adminapi.JSON(w, 200, map[string]any{"access_token": token, "token_type": "Bearer", "expires_in": int64(ttl.Seconds())})
}

// ReturnToPlatform restores the original verified operator session without exposing it to JavaScript.
func (h *Handler) ReturnToPlatform(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "" || !h.CheckCSRF(r) {
		adminapi.Error(w, http.StatusForbidden, "browser session required")
		return
	}
	original, err := r.Cookie(h.cookieName(PlatformCookie))
	if err != nil || original.Value == "" {
		adminapi.Error(w, http.StatusUnauthorized, "original session unavailable")
		return
	}
	operator, err := h.VerifyToken(r.Context(), original.Value)
	if errors.Is(err, coreauth.ErrStorageUnavailable) {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	if err != nil || operator.Role != "super_admin" || operator.ActorID != uuid.Nil {
		h.clearCookie(w, SessionCookie)
		h.clearCookie(w, PlatformCookie)
		adminapi.Error(w, http.StatusUnauthorized, "original session expired")
		return
	}
	if current, ok := h.CookieToken(r); ok && current != original.Value {
		ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
		defer cancel()
		if h.revokeToken(ctx, current) != nil {
			adminapi.Error(w, 503, "could not finish delegated session")
			return
		}
	}
	// Keep the original server expiry; restoring a cookie never renews the session.
	var expires time.Time
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	err = h.pool.QueryRow(ctx, `SELECT expires_at FROM lmsapp.user_sessions WHERE id=$1 AND revoked_at IS NULL AND expires_at>now()`, operator.SessionID).Scan(&expires)
	if errors.Is(err, pool.ErrNoRows) {
		adminapi.Error(w, 401, "original session expired")
		return
	}
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	h.setCookie(w, SessionCookie, original.Value, time.Until(expires))
	h.clearCookie(w, PlatformCookie)
	w.WriteHeader(http.StatusNoContent)
}
