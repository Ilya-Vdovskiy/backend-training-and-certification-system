package organizationhttp

import (
	"errors"
	"net/http"
	"net/mail"
	"regexp"
	"strings"

	core_postgres_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

var initialLoginPattern = regexp.MustCompile(`^[a-zA-Z0-9_.@+-]{3,100}$`)

type initialOwnerInput struct {
	FirstName       string `json:"first_name"`
	LastName        string `json:"last_name"`
	Email           string `json:"email"`
	Login           string `json:"login"`
	Password        string `json:"password"`
	SubdivisionName string `json:"subdivision_name"`
}

func (in *initialOwnerInput) normalizeAndValidate() bool {
	in.FirstName = strings.TrimSpace(in.FirstName)
	in.LastName = strings.TrimSpace(in.LastName)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Login = strings.ToLower(strings.TrimSpace(in.Login))
	in.SubdivisionName = strings.TrimSpace(in.SubdivisionName)
	if in.SubdivisionName == "" {
		in.SubdivisionName = "Main"
	}
	if n := len([]rune(in.FirstName)); n < 1 || n > 50 {
		return false
	}
	if n := len([]rune(in.LastName)); n < 1 || n > 50 {
		return false
	}
	if n := len([]rune(in.SubdivisionName)); n < 1 || n > 50 {
		return false
	}
	if len(in.Password) < 12 || len(in.Password) > 72 || !initialLoginPattern.MatchString(in.Login) || len(in.Email) > 100 {
		return false
	}
	address, err := mail.ParseAddress(in.Email)
	return err == nil && address.Address == in.Email
}

// initialOwner provisions the first organization owner. The organization row
// lock makes concurrent first-owner requests mutually exclusive.
func (h *Handler) initialOwner(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(r)
	if !ok || p.Role != "super_admin" {
		fail(w, http.StatusForbidden)
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil {
		fail(w, http.StatusBadRequest)
		return
	}
	var in initialOwnerInput
	if decode(r, &in) != nil || !in.normalizeAndValidate() {
		fail(w, http.StatusBadRequest)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), 12)
	if err != nil {
		fail(w, http.StatusInternalServerError)
		return
	}
	ctx, cancel := h.context(r)
	defer cancel()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		fail(w, http.StatusInternalServerError)
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var active bool
	if err := tx.QueryRow(ctx, `SELECT is_active AND archived_at IS NULL FROM lmsapp.organizations WHERE id=$1 FOR UPDATE`, id).Scan(&active); errors.Is(err, core_postgres_pool.ErrNoRows) {
		fail(w, http.StatusNotFound)
		return
	} else if err != nil {
		fail(w, http.StatusInternalServerError)
		return
	}
	if !active {
		fail(w, http.StatusConflict)
		return
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.users WHERE organization_id=$1 AND role IN ('owner','super_admin') AND archived_at IS NULL)`, id).Scan(&exists); err != nil {
		fail(w, http.StatusInternalServerError)
		return
	}
	if exists {
		fail(w, http.StatusConflict)
		return
	}
	var subdivisionID uuid.UUID
	err = tx.QueryRow(ctx, `SELECT id FROM lmsapp.subdivisions WHERE organization_id=$1 AND is_active=true AND archived_at IS NULL ORDER BY name,id LIMIT 1`, id).Scan(&subdivisionID)
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		err = tx.QueryRow(ctx, `INSERT INTO lmsapp.subdivisions(organization_id,name) VALUES($1,$2) RETURNING id`, id, in.SubdivisionName).Scan(&subdivisionID)
	}
	if err != nil {
		if conflict(err) {
			fail(w, http.StatusConflict)
		} else {
			fail(w, http.StatusInternalServerError)
		}
		return
	}
	var userID uuid.UUID
	err = tx.QueryRow(ctx, `INSERT INTO lmsapp.users(organization_id,subdivision_id,last_name,first_name,role,status,position,email) VALUES($1,$2,$3,$4,'owner','active','Руководитель',$5) RETURNING id`, id, subdivisionID, in.LastName, in.FirstName, in.Email).Scan(&userID)
	if err != nil {
		if conflict(err) {
			fail(w, http.StatusConflict)
		} else {
			fail(w, http.StatusInternalServerError)
		}
		return
	}
	_, err = tx.Exec(ctx, `INSERT INTO lmsapp.auth_details(user_id,login,password_hash) VALUES($1,$2,$3)`, userID, in.Login, string(hash))
	if err != nil {
		if conflict(err) {
			fail(w, http.StatusConflict)
		} else {
			fail(w, http.StatusInternalServerError)
		}
		return
	}
	if _, err := tx.Exec(ctx, `INSERT INTO lmsapp.platform_audit_events(actor_id,organization_id,target_user_id,action) VALUES($1,$2,$3,'assign_owner')`, p.UserID, id, userID); err != nil {
		fail(w, http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		fail(w, http.StatusInternalServerError)
		return
	}
	write(w, http.StatusCreated, map[string]any{"id": userID, "organization_id": id, "subdivision_id": subdivisionID, "email": in.Email, "role": "owner"})
}
