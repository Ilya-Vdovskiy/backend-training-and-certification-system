package adminauth

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

var loginPattern = regexp.MustCompile(`^[a-z0-9_.@+-]{3,100}$`)

func (h *Handler) ChangeLogin(w http.ResponseWriter, r *http.Request) {
	p, ok := coreauth.FromContext(r.Context())
	if !ok || !coreauth.CanAuthenticate(p.Role) {
		adminapi.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if p.ActorID != uuid.Nil || p.MustChangePassword {
		adminapi.Error(w, http.StatusForbidden, "login changes require a direct session and a permanent password")
		return
	}
	var body struct {
		Login           string `json:"login"`
		CurrentPassword string `json:"current_password"`
	}
	if adminapi.Decode(r, &body) != nil || body.CurrentPassword == "" || len(body.CurrentPassword) > 1024 {
		adminapi.Error(w, http.StatusBadRequest, "invalid request")
		return
	}
	body.Login = strings.ToLower(strings.TrimSpace(body.Login))
	if !loginPattern.MatchString(body.Login) {
		adminapi.Error(w, http.StatusBadRequest, "invalid login")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	var login, passwordHash string
	var revision int64
	err := h.pool.QueryRow(ctx, `SELECT a.login,a.password_hash,u.security_revision
		FROM lmsapp.auth_details a JOIN lmsapp.users u ON u.id=a.user_id
		WHERE u.id=$1 AND u.organization_id=$2 AND `+eligibleUser, p.UserID, p.OrganizationID).Scan(&login, &passwordHash, &revision)
	if errors.Is(err, pool.ErrNoRows) {
		adminapi.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if err != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(body.CurrentPassword)) != nil {
		adminapi.Error(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if strings.EqualFold(login, body.Login) {
		adminapi.Error(w, http.StatusBadRequest, "new login must differ from current login")
		return
	}
	tag, err := h.pool.Exec(ctx, `WITH locked_user AS MATERIALIZED (
		SELECT u.id FROM lmsapp.users u WHERE u.id=$1 AND u.organization_id=$2
		AND u.security_revision=$3 AND `+eligibleUser+` FOR UPDATE
	) UPDATE lmsapp.auth_details a SET login=$4 FROM locked_user u WHERE a.user_id=u.id`, p.UserID, p.OrganizationID, revision, body.Login)
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" {
			adminapi.Error(w, http.StatusConflict, "login already in use")
			return
		}
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	if tag.RowsAffected() != 1 {
		adminapi.Error(w, http.StatusConflict, "credentials changed concurrently")
		return
	}
	h.clearCookie(w, SessionCookie)
	h.clearCookie(w, PlatformCookie)
	w.WriteHeader(http.StatusNoContent)
}
