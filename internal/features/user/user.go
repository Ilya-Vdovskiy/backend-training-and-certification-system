package user

import (
	"context"
	"errors"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"

	core_auth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	core_http_server "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/server"
	core_http_types "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/types"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	core_postgres_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

type Handler struct{ pool core_postgres_pool.Pool }

func NewHandler(pool core_postgres_pool.Pool) *Handler { return &Handler{pool: pool} }

func (h *Handler) Routes() []core_http_server.Route {
	return []core_http_server.Route{
		{Method: http.MethodPost, Path: "/admin/users", Handler: h.Create},
		{Method: http.MethodGet, Path: "/admin/users", Handler: h.List},
		{Method: http.MethodGet, Path: "/admin/users/{id}", Handler: h.Get},
		{Method: http.MethodGet, Path: "/admin/users/{id}/progress", Handler: h.Progress},
		{Method: http.MethodPatch, Path: "/admin/users/{id}", Handler: h.Patch},
		{Method: http.MethodPatch, Path: "/admin/users/{id}/credentials", Handler: h.ResetCredentials},
		{Method: http.MethodDelete, Path: "/admin/users/{id}", Handler: h.Delete},
	}
}

type User struct {
	ID             uuid.UUID  `json:"id"`
	OrganizationID uuid.UUID  `json:"organization_id"`
	SubdivisionID  uuid.UUID  `json:"subdivision_id"`
	LastName       string     `json:"last_name"`
	FirstName      string     `json:"first_name"`
	MiddleName     *string    `json:"middle_name"`
	Role           string     `json:"role"`
	Status         string     `json:"status"`
	Position       string     `json:"position"`
	Email          string     `json:"email"`
	HiredAt        *time.Time `json:"hired_at"`
	AvatarURL      *string    `json:"avatar_url"`
	LastLogin      *time.Time `json:"last_login"`
	ArchivedAt     *time.Time `json:"archived_at"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	PhoneNumber    *string    `json:"phone_number"`
}

const columns = `id, organization_id, subdivision_id, last_name, first_name, middle_name, role::text, status::text, position, email, hired_at, avatar_url, last_login, archived_at, created_at, updated_at, phone_number`

func scan(s interface{ Scan(...any) error }) (User, error) {
	var u User
	err := s.Scan(&u.ID, &u.OrganizationID, &u.SubdivisionID, &u.LastName, &u.FirstName, &u.MiddleName, &u.Role, &u.Status, &u.Position, &u.Email, &u.HiredAt, &u.AvatarURL, &u.LastLogin, &u.ArchivedAt, &u.CreatedAt, &u.UpdatedAt, &u.PhoneNumber)
	return u, err
}

var loginPattern = regexp.MustCompile(`^[a-zA-Z0-9_.@+-]{3,100}$`)
var phonePattern = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

func parseHiredAt(value string) (time.Time, bool) {
	date, err := time.Parse("2006-01-02", value)
	return date, err == nil && date.Format("2006-01-02") == value
}

func validAvatarURL(value string) bool {
	if len(value) > 2048 {
		return false
	}
	u, err := url.Parse(value)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
}

func validLength(s string, min, max int) bool {
	n := len([]rune(strings.TrimSpace(s)))
	return n >= min && n <= max
}
func validEmail(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Address == s && len(s) <= 100
}
func validRole(actor core_auth.Principal, role string) bool {
	if actor.Role == "super_admin" {
		return role == "admin" || role == "manager" || role == "employee"
	}
	if actor.Role == "admin" {
		return role == "manager" || role == "employee"
	}
	return role == "employee"
}
func validStatus(s string) bool {
	return s == "active" || s == "training" || s == "vacation" || s == "blocked"
}
func dbStatus(err error) int {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505":
			return http.StatusConflict
		case "23503", "23514", "22P02", "22001":
			return http.StatusBadRequest
		}
	}
	return http.StatusServiceUnavailable
}

type createRequest struct {
	SubdivisionID uuid.UUID `json:"subdivision_id"`
	LastName      string    `json:"last_name"`
	FirstName     string    `json:"first_name"`
	MiddleName    *string   `json:"middle_name"`
	Role          string    `json:"role"`
	Status        string    `json:"status"`
	Position      string    `json:"position"`
	Email         string    `json:"email"`
	Login         string    `json:"login"`
	Password      string    `json:"password"`
	PhoneNumber   *string   `json:"phone_number"`
	HiredAt       *string   `json:"hired_at"`
	AvatarURL     *string   `json:"avatar_url"`
}

func (v createRequest) valid(p core_auth.Principal) bool {
	if v.SubdivisionID == uuid.Nil || !validLength(v.LastName, 1, 50) || !validLength(v.FirstName, 1, 50) || !validLength(v.Position, 1, 50) || !validEmail(v.Email) || !loginPattern.MatchString(v.Login) || !validRole(p, v.Role) || !validStatus(v.Status) || len(v.Password) < 12 || len(v.Password) > 72 {
		return false
	}
	if v.MiddleName != nil && !validLength(*v.MiddleName, 1, 50) {
		return false
	}
	if v.PhoneNumber != nil && !phonePattern.MatchString(*v.PhoneNumber) {
		return false
	}
	if v.HiredAt != nil {
		if _, ok := parseHiredAt(*v.HiredAt); !ok {
			return false
		}
	}
	if v.AvatarURL != nil && !validAvatarURL(*v.AvatarURL) {
		return false
	}
	return true
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	p, ok := adminapi.Principal(r)
	if !ok {
		adminapi.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var v createRequest
	if adminapi.Decode(r, &v) != nil || !v.valid(p) {
		adminapi.Error(w, http.StatusBadRequest, "invalid request")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(v.Password), 12)
	if err != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	var hiredAt *time.Time
	if v.HiredAt != nil {
		date, _ := parseHiredAt(*v.HiredAt)
		hiredAt = &date
	}
	// Both inserts execute atomically as one SQL statement. The tenant-qualified SELECT blocks foreign subdivision IDs.
	query := `WITH inserted AS (
		INSERT INTO lmsapp.users (organization_id,subdivision_id,last_name,first_name,middle_name,role,status,position,email,phone_number,hired_at,avatar_url)
		SELECT $1,s.id,$3,$4,$5,$6::lmsapp.user_role,$7::lmsapp.user_status,$8,$9,$10,$11,$12
		FROM lmsapp.subdivisions s WHERE s.id=$2 AND s.organization_id=$1 AND s.is_active=true AND s.archived_at IS NULL
		RETURNING ` + columns + `), credential AS (
		INSERT INTO lmsapp.auth_details(user_id,login,password_hash)
		SELECT id,$13,$14 FROM inserted RETURNING user_id)
		SELECT ` + columns + ` FROM inserted JOIN credential ON credential.user_id=inserted.id`
	u, err := scan(h.pool.QueryRow(ctx, query, p.OrganizationID, v.SubdivisionID, strings.TrimSpace(v.LastName), strings.TrimSpace(v.FirstName), v.MiddleName, v.Role, v.Status, strings.TrimSpace(v.Position), strings.ToLower(v.Email), v.PhoneNumber, hiredAt, v.AvatarURL, strings.ToLower(v.Login), string(hash)))
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		adminapi.Error(w, http.StatusBadRequest, "invalid subdivision")
		return
	}
	if err != nil {
		adminapi.Error(w, dbStatus(err), "could not create user")
		return
	}
	adminapi.JSON(w, http.StatusCreated, u)
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	p, ok := adminapi.Principal(r)
	if !ok {
		adminapi.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	limit, offset, err := adminapi.Page(r)
	if err != nil {
		adminapi.Error(w, http.StatusBadRequest, "invalid pagination")
		return
	}
	filters, err := parseListFilters(r)
	if err != nil {
		adminapi.Error(w, http.StatusBadRequest, "invalid filters")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	rows, err := h.pool.Query(ctx, `SELECT `+columns+` FROM lmsapp.users
		WHERE organization_id=$1 AND ($2='' OR first_name ILIKE $2 ESCAPE '\' OR last_name ILIKE $2 ESCAPE '\' OR email ILIKE $2 ESCAPE '\' OR position ILIKE $2 ESCAPE '\' OR (first_name || ' ' || last_name) ILIKE $2 ESCAPE '\')
		AND ($3='' OR role::text=$3) AND ($4='' OR status::text=$4)
		AND ($4='archived' OR archived_at IS NULL)
		AND ($5::uuid IS NULL OR subdivision_id=$5)
		ORDER BY created_at DESC,id LIMIT $6 OFFSET $7`, p.OrganizationID, filters.Pattern, filters.Role, filters.Status, filters.SubdivisionID, limit, offset)
	if err != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	defer rows.Close()
	result := make([]User, 0)
	for rows.Next() {
		u, e := scan(rows)
		if e != nil {
			adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
			return
		}
		result = append(result, u)
	}
	if rows.Err() != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	adminapi.JSON(w, http.StatusOK, result)
}

type listFilters struct {
	Pattern       string
	Role          string
	Status        string
	SubdivisionID *uuid.UUID
}

func parseListFilters(r *http.Request) (listFilters, error) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(q)) > 100 {
		return listFilters{}, adminapi.ErrInvalid
	}
	f := listFilters{Role: r.URL.Query().Get("role"), Status: r.URL.Query().Get("status")}
	if q != "" {
		q = strings.ReplaceAll(q, `\`, `\\`)
		q = strings.ReplaceAll(q, `%`, `\%`)
		q = strings.ReplaceAll(q, `_`, `\_`)
		f.Pattern = "%" + q + "%"
	}
	if f.Role != "" && f.Role != "super_admin" && f.Role != "admin" && f.Role != "manager" && f.Role != "employee" {
		return listFilters{}, adminapi.ErrInvalid
	}
	if f.Status != "" && f.Status != "active" && f.Status != "training" && f.Status != "vacation" && f.Status != "blocked" && f.Status != "archived" {
		return listFilters{}, adminapi.ErrInvalid
	}
	if raw := r.URL.Query().Get("subdivision_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			return listFilters{}, adminapi.ErrInvalid
		}
		f.SubdivisionID = &id
	}
	return f, nil
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	p, ok := adminapi.Principal(r)
	if !ok {
		adminapi.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id, err := adminapi.ID(r)
	if err != nil {
		adminapi.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	u, err := scan(h.pool.QueryRow(ctx, `SELECT `+columns+` FROM lmsapp.users WHERE id=$1 AND organization_id=$2 AND archived_at IS NULL`, id, p.OrganizationID))
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		adminapi.Error(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	adminapi.JSON(w, http.StatusOK, u)
}

type patchRequest struct {
	SubdivisionID *uuid.UUID                       `json:"subdivision_id"`
	LastName      *string                          `json:"last_name"`
	FirstName     *string                          `json:"first_name"`
	MiddleName    core_http_types.Nullable[string] `json:"middle_name"`
	Role          *string                          `json:"role"`
	Status        *string                          `json:"status"`
	Position      *string                          `json:"position"`
	Email         *string                          `json:"email"`
	HiredAt       core_http_types.Nullable[string] `json:"hired_at"`
	PhoneNumber   core_http_types.Nullable[string] `json:"phone_number"`
	AvatarURL     core_http_types.Nullable[string] `json:"avatar_url"`
}

func (v patchRequest) valid(p core_auth.Principal) bool {
	if v.SubdivisionID == nil && v.LastName == nil && v.FirstName == nil && !v.MiddleName.Set && v.Role == nil && v.Status == nil && v.Position == nil && v.Email == nil && !v.HiredAt.Set && !v.PhoneNumber.Set && !v.AvatarURL.Set {
		return false
	}
	if v.SubdivisionID != nil && *v.SubdivisionID == uuid.Nil {
		return false
	}
	if v.LastName != nil && !validLength(*v.LastName, 1, 50) {
		return false
	}
	if v.FirstName != nil && !validLength(*v.FirstName, 1, 50) {
		return false
	}
	if v.Position != nil && !validLength(*v.Position, 1, 50) {
		return false
	}
	if v.Role != nil && !validRole(p, *v.Role) {
		return false
	}
	if v.Status != nil && !validStatus(*v.Status) {
		return false
	}
	if v.Email != nil && !validEmail(*v.Email) {
		return false
	}
	if v.PhoneNumber.Set && v.PhoneNumber.Value != nil && !phonePattern.MatchString(*v.PhoneNumber.Value) {
		return false
	}
	if v.MiddleName.Set && v.MiddleName.Value != nil && !validLength(*v.MiddleName.Value, 1, 50) {
		return false
	}
	if v.AvatarURL.Set && v.AvatarURL.Value != nil && !validAvatarURL(*v.AvatarURL.Value) {
		return false
	}
	if v.HiredAt.Set && v.HiredAt.Value != nil {
		if _, ok := parseHiredAt(*v.HiredAt.Value); !ok {
			return false
		}
	}
	return true
}
func (h *Handler) Patch(w http.ResponseWriter, r *http.Request) {
	p, ok := adminapi.Principal(r)
	if !ok {
		adminapi.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id, err := adminapi.ID(r)
	if err != nil {
		adminapi.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	if id == p.UserID {
		adminapi.Error(w, http.StatusForbidden, "cannot modify own account")
		return
	}
	var v patchRequest
	if adminapi.Decode(r, &v) != nil || !v.valid(p) {
		adminapi.Error(w, http.StatusBadRequest, "invalid request")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	var hiredAt *time.Time
	if v.HiredAt.Value != nil {
		date, _ := parseHiredAt(*v.HiredAt.Value)
		hiredAt = &date
	}
	// Current target role is checked in SQL, so tenant admins cannot alter admins or super admins.
	query := `UPDATE lmsapp.users u SET
		subdivision_id=COALESCE($4,u.subdivision_id),last_name=COALESCE($5,u.last_name),first_name=COALESCE($6,u.first_name),
		role=COALESCE($7::lmsapp.user_role,u.role),status=COALESCE($8::lmsapp.user_status,u.status),
		position=COALESCE($9,u.position),email=COALESCE($10,u.email),
		phone_number=CASE WHEN $11 THEN $12 ELSE u.phone_number END,
		middle_name=CASE WHEN $13 THEN $14 ELSE u.middle_name END,
		avatar_url=CASE WHEN $15 THEN $16 ELSE u.avatar_url END,
		hired_at=CASE WHEN $17 THEN $18 ELSE u.hired_at END
		WHERE u.id=$1 AND u.organization_id=$2 AND u.archived_at IS NULL
		AND ($3='super_admin' OR ($3='admin' AND u.role IN ('manager','employee')) OR ($3='manager' AND u.role='employee'))
		AND (COALESCE($4,u.subdivision_id)=u.subdivision_id OR EXISTS(SELECT 1 FROM lmsapp.subdivisions s WHERE s.id=$4 AND s.organization_id=$2 AND s.is_active=true AND s.archived_at IS NULL))
		RETURNING ` + columns
	u, err := scan(h.pool.QueryRow(ctx, query, id, p.OrganizationID, p.Role, v.SubdivisionID, v.LastName, v.FirstName, v.Role, v.Status, v.Position, v.Email, v.PhoneNumber.Set, v.PhoneNumber.Value, v.MiddleName.Set, v.MiddleName.Value, v.AvatarURL.Set, v.AvatarURL.Value, v.HiredAt.Set, hiredAt))
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		adminapi.Error(w, http.StatusNotFound, "user not found or change not allowed")
		return
	}
	if err != nil {
		adminapi.Error(w, dbStatus(err), "could not update user")
		return
	}
	adminapi.JSON(w, http.StatusOK, u)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	p, ok := adminapi.Principal(r)
	if !ok {
		adminapi.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id, err := adminapi.ID(r)
	if err != nil {
		adminapi.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	if id == p.UserID {
		adminapi.Error(w, http.StatusForbidden, "cannot archive own account")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	tag, err := h.pool.Exec(ctx, `UPDATE lmsapp.users SET status='archived',archived_at=now() WHERE id=$1 AND organization_id=$2 AND archived_at IS NULL AND ($3='super_admin' OR ($3='admin' AND role IN ('manager','employee')) OR ($3='manager' AND role='employee'))`, id, p.OrganizationID, p.Role)
	if err != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	if tag.RowsAffected() == 0 {
		adminapi.Error(w, http.StatusNotFound, "user not found or change not allowed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ResetCredentials lets a manager reset credentials only for a lower-ranked account.
func (h *Handler) ResetCredentials(w http.ResponseWriter, r *http.Request) {
	p, ok := adminapi.Principal(r)
	if !ok {
		adminapi.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id, err := adminapi.ID(r)
	if err != nil {
		adminapi.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	if id == p.UserID {
		adminapi.Error(w, http.StatusForbidden, "use change-password for own account")
		return
	}
	var v struct {
		Login    *string `json:"login"`
		Password *string `json:"password"`
	}
	if adminapi.Decode(r, &v) != nil || (v.Login == nil && v.Password == nil) || (v.Login != nil && !loginPattern.MatchString(*v.Login)) || (v.Password != nil && (len(*v.Password) < 12 || len(*v.Password) > 72)) {
		adminapi.Error(w, http.StatusBadRequest, "invalid request")
		return
	}
	var hash *string
	if v.Password != nil {
		b, e := bcrypt.GenerateFromPassword([]byte(*v.Password), 12)
		if e != nil {
			adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
			return
		}
		s := string(b)
		hash = &s
	}
	if v.Login != nil {
		s := strings.ToLower(*v.Login)
		v.Login = &s
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	var updatedID uuid.UUID
	err = h.pool.QueryRow(ctx, `UPDATE lmsapp.auth_details a SET login=COALESCE($4,a.login),password_hash=COALESCE($5,a.password_hash)
		FROM lmsapp.users u WHERE a.user_id=u.id AND u.id=$1 AND u.organization_id=$2 AND u.archived_at IS NULL
		AND ($3='super_admin' OR ($3='admin' AND u.role IN ('manager','employee')) OR ($3='manager' AND u.role='employee'))
		RETURNING a.user_id`, id, p.OrganizationID, p.Role, v.Login, hash).Scan(&updatedID)
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		adminapi.Error(w, http.StatusNotFound, "user not found or change not allowed")
		return
	}
	if err != nil {
		adminapi.Error(w, dbStatus(err), "could not update credentials")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
