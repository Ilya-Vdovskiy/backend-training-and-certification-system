package adminauth

import (
	"context"
	"crypto/sha256"
	"net/http"
	"strings"
	"time"
	"unicode"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	"github.com/google/uuid"
)

func tokenHash(token string) []byte { sum := sha256.Sum256([]byte(token)); return sum[:] }
func deviceLabel(raw string) string {
	raw = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, raw)
	runes := []rune(strings.Join(strings.Fields(raw), " "))
	if len(runes) > 160 {
		runes = runes[:160]
	}
	if len(runes) == 0 {
		return "Неизвестное устройство"
	}
	return string(runes)
}
func (h *Handler) issueSession(ctx context.Context, r *http.Request, c claims) (string, error) {
	c.Session = uuid.New()
	token, err := h.sign(c)
	if err != nil {
		return "", err
	}
	var actorSession *uuid.UUID
	if c.ActorSession != uuid.Nil {
		actorSession = &c.ActorSession
	}
	// The revision predicate closes the password/role-change race between verification and issuance.
	tag, err := h.pool.Exec(ctx, `INSERT INTO lmsapp.user_sessions(id,user_id,token_hash,security_revision,actor_session_id,device_label,expires_at)
 SELECT $1,u.id,$3,$4,$5,$6,$7 FROM lmsapp.users u WHERE u.id=$2 AND u.security_revision=$4`, c.Session, c.Subject, tokenHash(token), c.Revision, actorSession, deviceLabel(r.UserAgent()), time.Unix(c.Expires, 0))
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() != 1 {
		return "", ErrUnauthorized
	}
	return token, nil
}
func (h *Handler) revokeToken(ctx context.Context, token string) error {
	// A one-way hash lookup also permits logout after account eligibility changed.
	_, err := h.pool.Exec(ctx, `UPDATE lmsapp.user_sessions SET revoked_at=COALESCE(revoked_at,now()) WHERE token_hash=$1 OR actor_session_id IN (SELECT id FROM lmsapp.user_sessions WHERE token_hash=$1)`, tokenHash(token))
	return err
}
func (h *Handler) Sessions(w http.ResponseWriter, r *http.Request) {
	p, ok := coreauth.FromContext(r.Context())
	if !ok {
		adminapi.Error(w, 401, "unauthorized")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	rows, err := h.pool.Query(ctx, `SELECT id,device_label,created_at,last_seen_at,expires_at,actor_session_id IS NOT NULL FROM lmsapp.user_sessions WHERE user_id=$1 AND revoked_at IS NULL AND expires_at>now() ORDER BY last_seen_at DESC,id LIMIT 100`, p.UserID)
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	defer rows.Close()
	result := []map[string]any{}
	for rows.Next() {
		var id uuid.UUID
		var label string
		var created, seen, expires time.Time
		var delegated bool
		if rows.Scan(&id, &label, &created, &seen, &expires, &delegated) != nil {
			adminapi.Error(w, 503, "service unavailable")
			return
		}
		result = append(result, map[string]any{"id": id, "device_label": label, "created_at": created, "last_seen_at": seen, "expires_at": expires, "current": id == p.SessionID, "delegated": delegated})
	}
	if rows.Err() != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	adminapi.JSON(w, 200, result)
}
func (h *Handler) RevokeSession(w http.ResponseWriter, r *http.Request) {
	p, ok := coreauth.FromContext(r.Context())
	if !ok {
		adminapi.Error(w, 401, "unauthorized")
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil {
		adminapi.Error(w, 400, "invalid session")
		return
	}
	if p.ActorID != uuid.Nil {
		adminapi.Error(w, 403, "direct session required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	tag, err := h.pool.Exec(ctx, `UPDATE lmsapp.user_sessions SET revoked_at=COALESCE(revoked_at,now()) WHERE (id=$1 AND user_id=$2) OR actor_session_id IN (SELECT id FROM lmsapp.user_sessions WHERE id=$1 AND user_id=$2)`, id, p.UserID)
	if err != nil {
		adminapi.Error(w, 503, "could not revoke session")
		return
	}
	if tag.RowsAffected() == 0 {
		adminapi.Error(w, 404, "session not found")
		return
	}
	if id == p.SessionID {
		h.clearCookie(w, SessionCookie)
		h.clearCookie(w, PlatformCookie)
	}
	w.WriteHeader(204)
}
func (h *Handler) RevokeSessions(w http.ResponseWriter, r *http.Request) {
	p, ok := coreauth.FromContext(r.Context())
	if !ok {
		adminapi.Error(w, 401, "unauthorized")
		return
	}
	if p.ActorID != uuid.Nil {
		adminapi.Error(w, 403, "direct session required")
		return
	}
	var body struct {
		Scope string `json:"scope"`
	}
	if adminapi.Decode(r, &body) != nil || (body.Scope != "others" && body.Scope != "all") {
		adminapi.Error(w, 400, "invalid scope")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	_, err := h.pool.Exec(ctx, `UPDATE lmsapp.user_sessions SET revoked_at=COALESCE(revoked_at,now()) WHERE (user_id=$1 AND ($3 OR id<>$2)) OR actor_session_id IN (SELECT id FROM lmsapp.user_sessions WHERE user_id=$1 AND ($3 OR id<>$2))`, p.UserID, p.SessionID, body.Scope == "all")
	if err != nil {
		adminapi.Error(w, 503, "could not revoke sessions")
		return
	}
	if body.Scope == "all" {
		h.clearCookie(w, SessionCookie)
		h.clearCookie(w, PlatformCookie)
	}
	w.WriteHeader(204)
}
