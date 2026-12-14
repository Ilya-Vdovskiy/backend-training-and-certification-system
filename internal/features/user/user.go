package user

import (
	"context"
	"errors"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/resourcescope"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	core_auth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	core_http_server "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/server"
	core_http_types "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/types"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	core_postgres_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

type Handler struct {
	pool core_postgres_pool.TransactionalPool
}

func NewHandler(pool core_postgres_pool.TransactionalPool) *Handler { return &Handler{pool: pool} }

func (h *Handler) Routes() []core_http_server.Route {
	return []core_http_server.Route{
		{Method: http.MethodPost, Path: "/admin/users", Handler: h.Create},
		{Method: http.MethodGet, Path: "/admin/users", Handler: h.List},
		{Method: http.MethodGet, Path: "/admin/users/{id}", Handler: h.Get},
		{Method: http.MethodGet, Path: "/admin/users/{id}/progress", Handler: h.Progress},
		{Method: http.MethodPatch, Path: "/admin/users/{id}", Handler: h.Patch},
		{Method: http.MethodPatch, Path: "/admin/users/{id}/credentials", Handler: h.ResetCredentials},
		{Method: http.MethodDelete, Path: "/admin/users/{id}", Handler: h.Delete},
		{Method: http.MethodPost, Path: "/admin/users/{id}/restore", Handler: h.Restore},
	}
}

type User struct {
	ID             uuid.UUID   `json:"id"`
	OrganizationID uuid.UUID   `json:"organization_id"`
	SubdivisionID  *uuid.UUID  `json:"subdivision_id"`
	LastName       string      `json:"last_name"`
	FirstName      string      `json:"first_name"`
	MiddleName     *string     `json:"middle_name"`
	Role           string      `json:"role"`
	Status         string      `json:"status"`
	Position       string      `json:"position"`
	Email          string      `json:"email"`
	HiredAt        *time.Time  `json:"hired_at"`
	AvatarURL      *string     `json:"avatar_url"`
	LastLogin      *time.Time  `json:"last_login"`
	ArchivedAt     *time.Time  `json:"archived_at"`
	CreatedAt      time.Time   `json:"created_at"`
	UpdatedAt      time.Time   `json:"updated_at"`
	PhoneNumber    *string     `json:"phone_number"`
	Telegram       *string     `json:"telegram"`
	Whatsapp       *string     `json:"whatsapp"`
	VK             *string     `json:"vk"`
	SubdivisionIDs []uuid.UUID `json:"subdivision_ids"`
}

const columns = `id, organization_id, subdivision_id, last_name, first_name, middle_name, role::text, status::text, position, COALESCE(email,''), hired_at, avatar_url, last_login, archived_at, created_at, updated_at, phone_number, telegram, whatsapp, vk`

func scan(s interface{ Scan(...any) error }) (User, error) {
	var u User
	err := s.Scan(&u.ID, &u.OrganizationID, &u.SubdivisionID, &u.LastName, &u.FirstName, &u.MiddleName, &u.Role, &u.Status, &u.Position, &u.Email, &u.HiredAt, &u.AvatarURL, &u.LastLogin, &u.ArchivedAt, &u.CreatedAt, &u.UpdatedAt, &u.PhoneNumber, &u.Telegram, &u.Whatsapp, &u.VK)
	return u, err
}

var loginPattern = regexp.MustCompile(`^[a-zA-Z0-9_.@+-]{3,100}$`)
var emailPattern = regexp.MustCompile(`(?i)^[A-Z0-9._%+-]+@[A-Z0-9.-]+\.[A-Z]{2,}$`)
var phonePattern = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

func parseHiredAt(value string) (time.Time, bool) {
	date, err := time.Parse("2006-01-02", value)
	return date, err == nil && date.Format("2006-01-02") == value
}

func validAvatarURL(value string) bool {
	if _, ok := localAssetID(value); ok {
		return true
	}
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
	return err == nil && a.Address == s && len(s) <= 100 && emailPattern.MatchString(s)
}
func validUserEmail(email, role string) bool {
	return email == "" && role == "employee" || validEmail(email)
}
func validRole(actor core_auth.Principal, role string) bool {
	if actor.Role == "owner" {
		return role == "owner" || role == "admin" || role == "employee"
	}
	return actor.Role == "admin" && role == "employee"
}
func validContact(v *string) bool {
	if v == nil {
		return true
	}
	if !validLength(*v, 1, 255) {
		return false
	}
	for _, r := range *v {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
func validStatus(s string) bool {
	return s == "active" || s == "training" || s == "vacation" || s == "blocked"
}
func dbStatus(err error) int {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		if pg.Code == "23514" && pg.ConstraintName == "organization_users_quota" {
			return http.StatusConflict
		}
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
	SubdivisionID  uuid.UUID   `json:"subdivision_id"`
	LastName       string      `json:"last_name"`
	FirstName      string      `json:"first_name"`
	MiddleName     *string     `json:"middle_name"`
	Role           string      `json:"role"`
	Status         string      `json:"status"`
	Position       string      `json:"position"`
	Email          string      `json:"email"`
	Login          string      `json:"login"`
	Password       string      `json:"password"`
	PhoneNumber    *string     `json:"phone_number"`
	HiredAt        *string     `json:"hired_at"`
	AvatarURL      *string     `json:"avatar_url"`
	Telegram       *string     `json:"telegram"`
	Whatsapp       *string     `json:"whatsapp"`
	VK             *string     `json:"vk"`
	SubdivisionIDs []uuid.UUID `json:"subdivision_ids"`
}

func (v createRequest) valid(p core_auth.Principal) bool {
	if !validContact(v.Telegram) || !validContact(v.Whatsapp) || !validContact(v.VK) || !resourcescope.ValidIDs(v.SubdivisionIDs) || v.Role != "admin" && len(v.SubdivisionIDs) > 0 {
		return false
	}
	if v.SubdivisionID == uuid.Nil || !validLength(v.LastName, 1, 50) || !validLength(v.FirstName, 1, 50) || !validLength(v.Position, 1, 50) || !validUserEmail(v.Email, v.Role) || !loginPattern.MatchString(v.Login) || !validRole(p, v.Role) || !validStatus(v.Status) || len(v.Password) < 12 || len(v.Password) > 72 {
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
		adminapi.Error(w, 403, "forbidden")
		return
	}
	var v createRequest
	if adminapi.Decode(r, &v) != nil || !v.valid(p) {
		adminapi.Error(w, 400, "invalid request")
		return
	}
	if !p.CanAccessSubdivision(v.SubdivisionID) {
		adminapi.Error(w, 403, "subdivision outside permitted scope")
		return
	}
	if v.Role == "admin" && len(v.SubdivisionIDs) == 0 {
		v.SubdivisionIDs = []uuid.UUID{v.SubdivisionID}
	}
	if v.Role == "admin" && !resourcescope.Contains(v.SubdivisionIDs, v.SubdivisionID) {
		adminapi.Error(w, 400, "primary subdivision must be managed")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(v.Password), 12)
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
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
	var orgID uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT id FROM lmsapp.organizations WHERE id=$1 FOR UPDATE`, p.OrganizationID).Scan(&orgID); err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	if err = resourcescope.Validate(ctx, tx, p, appendUnique(v.SubdivisionIDs, v.SubdivisionID)); err != nil {
		adminapi.Error(w, 400, "invalid subdivisions")
		return
	}
	if err = validateAvatar(ctx, tx, p, v.AvatarURL, []uuid.UUID{v.SubdivisionID}); err != nil {
		adminapi.Error(w, 400, "invalid avatar")
		return
	}
	var hiredAt *time.Time
	if v.HiredAt != nil {
		date, _ := parseHiredAt(*v.HiredAt)
		hiredAt = &date
	}
	u, err := scan(tx.QueryRow(ctx, `INSERT INTO lmsapp.users(organization_id,subdivision_id,last_name,first_name,middle_name,role,status,position,email,phone_number,hired_at,avatar_url,telegram,whatsapp,vk) VALUES($1,$2,$3,$4,$5,$6,$7,$8,NULLIF($9,''),$10,$11,$12,$13,$14,$15) RETURNING `+columns, p.OrganizationID, v.SubdivisionID, strings.TrimSpace(v.LastName), strings.TrimSpace(v.FirstName), v.MiddleName, v.Role, v.Status, strings.TrimSpace(v.Position), strings.ToLower(v.Email), v.PhoneNumber, hiredAt, v.AvatarURL, v.Telegram, v.Whatsapp, v.VK))
	if err == nil {
		_, err = tx.Exec(ctx, `INSERT INTO lmsapp.auth_details(user_id,login,password_hash,must_change_password) VALUES($1,$2,$3,true)`, u.ID, strings.ToLower(v.Login), string(hash))
	}
	if err == nil && v.Role == "admin" {
		err = replaceScopes(ctx, tx, p.OrganizationID, u.ID, v.SubdivisionIDs)
	}
	if err != nil {
		adminapi.Error(w, dbStatus(err), "could not create user")
		return
	}
	if err = tx.Commit(ctx); err != nil {
		adminapi.Error(w, dbStatus(err), "could not create user")
		return
	}
	u.SubdivisionIDs = []uuid.UUID{}
	if v.Role == "admin" {
		u.SubdivisionIDs = v.SubdivisionIDs
	}
	adminapi.JSON(w, 201, u)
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
		WHERE organization_id=$1 AND role<>'super_admin' AND ($2='' OR first_name ILIKE $2 ESCAPE '\' OR last_name ILIKE $2 ESCAPE '\' OR email ILIKE $2 ESCAPE '\' OR position ILIKE $2 ESCAPE '\' OR (first_name || ' ' || last_name) ILIKE $2 ESCAPE '\')
		AND ($3='' OR role::text=$3) AND ($4='' OR status::text=$4)
		AND ($4='archived' OR archived_at IS NULL)
		AND ($5::uuid IS NULL OR subdivision_id=$5)
 AND ($8::uuid[] IS NULL OR subdivision_id=ANY($8::uuid[]) AND role IN ('employee','admin'))
		ORDER BY created_at DESC,id LIMIT $6 OFFSET $7`, p.OrganizationID, filters.Pattern, filters.Role, filters.Status, filters.SubdivisionID, limit, offset, p.ScopeIDs())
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
	rows.Close()
	if err := h.loadScopes(ctx, result); err != nil {
		adminapi.Error(w, 503, "service unavailable")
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
	if f.Role != "" && f.Role != "owner" && f.Role != "admin" && f.Role != "employee" {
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
	u, err := scan(h.pool.QueryRow(ctx, `SELECT `+columns+` FROM lmsapp.users WHERE id=$1 AND organization_id=$2 AND role<>'super_admin' AND ($3::uuid[] IS NULL OR subdivision_id=ANY($3::uuid[]) AND role IN ('employee','admin'))`, id, p.OrganizationID, p.ScopeIDs()))
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		adminapi.Error(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	items := []User{u}
	if err := h.loadScopes(ctx, items); err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	adminapi.JSON(w, http.StatusOK, items[0])
}

type patchRequest struct {
	SubdivisionID  *uuid.UUID                       `json:"subdivision_id"`
	LastName       *string                          `json:"last_name"`
	FirstName      *string                          `json:"first_name"`
	MiddleName     core_http_types.Nullable[string] `json:"middle_name"`
	Role           *string                          `json:"role"`
	Status         *string                          `json:"status"`
	Position       *string                          `json:"position"`
	Email          core_http_types.Nullable[string] `json:"email"`
	HiredAt        core_http_types.Nullable[string] `json:"hired_at"`
	PhoneNumber    core_http_types.Nullable[string] `json:"phone_number"`
	AvatarURL      core_http_types.Nullable[string] `json:"avatar_url"`
	Telegram       core_http_types.Nullable[string] `json:"telegram"`
	Whatsapp       core_http_types.Nullable[string] `json:"whatsapp"`
	VK             core_http_types.Nullable[string] `json:"vk"`
	SubdivisionIDs *[]uuid.UUID                     `json:"subdivision_ids"`
}

func (v patchRequest) valid(p core_auth.Principal) bool {
	if !validContact(v.Telegram.Value) || !validContact(v.Whatsapp.Value) || !validContact(v.VK.Value) {
		return false
	}
	if v.SubdivisionIDs != nil && (p.Role != "owner" || !resourcescope.ValidIDs(*v.SubdivisionIDs)) {
		return false
	}
	if v.SubdivisionID == nil && v.LastName == nil && v.FirstName == nil && !v.MiddleName.Set && v.Role == nil && v.Status == nil && v.Position == nil && !v.Email.Set && !v.HiredAt.Set && !v.PhoneNumber.Set && !v.AvatarURL.Set && !v.Telegram.Set && !v.Whatsapp.Set && !v.VK.Set && v.SubdivisionIDs == nil {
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
	if v.Email.Value != nil && *v.Email.Value != "" && !validEmail(*v.Email.Value) {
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
		adminapi.Error(w, 403, "forbidden")
		return
	}
	id, err := adminapi.ID(r)
	if err != nil {
		adminapi.Error(w, 400, "invalid id")
		return
	}
	if id == p.UserID {
		adminapi.Error(w, 403, "cannot modify own account")
		return
	}
	var v patchRequest
	if adminapi.Decode(r, &v) != nil || !v.valid(p) {
		adminapi.Error(w, 400, "invalid request")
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
	// Serialize organization role/scope mutations, including concurrent ownership transfers.
	var orgID uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT id FROM lmsapp.organizations WHERE id=$1 FOR UPDATE`, p.OrganizationID).Scan(&orgID); err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	current, err := scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM lmsapp.users WHERE id=$1 AND organization_id=$2 AND archived_at IS NULL FOR UPDATE`, id, p.OrganizationID))
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		adminapi.Error(w, 404, "user not found")
		return
	}
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	if current.Role == "super_admin" || current.Role == "owner" || p.Role == "admin" && (current.Role != "employee" || current.SubdivisionID == nil || !p.CanAccessSubdivision(*current.SubdivisionID)) {
		adminapi.Error(w, 403, "change not allowed")
		return
	}
	if current.SubdivisionID == nil {
		adminapi.Error(w, 409, "operational user requires subdivision")
		return
	}
	sub := *current.SubdivisionID
	if v.SubdivisionID != nil {
		sub = *v.SubdivisionID
	}
	if !p.CanAccessSubdivision(sub) {
		adminapi.Error(w, 403, "subdivision outside permitted scope")
		return
	}
	role := current.Role
	if v.Role != nil {
		role = *v.Role
	}
	email := current.Email
	if v.Email.Set {
		email = ""
		if v.Email.Value != nil {
			email = strings.ToLower(*v.Email.Value)
		}
	}
	if !validUserEmail(email, role) {
		adminapi.Error(w, 400, "administrators and owners require an email")
		return
	}
	scopes := []uuid.UUID{}
	if role == "admin" {
		if v.SubdivisionIDs != nil {
			scopes = *v.SubdivisionIDs
		} else if current.Role == "admin" {
			if err = tx.QueryRow(ctx, `SELECT ARRAY(SELECT subdivision_id FROM lmsapp.admin_subdivisions WHERE user_id=$1 AND organization_id=$2 ORDER BY subdivision_id)`, id, p.OrganizationID).Scan(&scopes); err != nil {
				adminapi.Error(w, 503, "service unavailable")
				return
			}
		} else {
			scopes = []uuid.UUID{sub}
		}
		if len(scopes) == 0 || !resourcescope.Contains(scopes, sub) {
			adminapi.Error(w, 400, "administrator requires managed subdivisions including primary subdivision")
			return
		}
	} else if v.SubdivisionIDs != nil && len(*v.SubdivisionIDs) > 0 {
		adminapi.Error(w, 400, "only administrators have managed subdivisions")
		return
	}
	if err = resourcescope.Validate(ctx, tx, p, appendUnique(scopes, sub)); err != nil {
		adminapi.Error(w, 400, "invalid subdivisions")
		return
	}
	avatar := current.AvatarURL
	if v.AvatarURL.Set {
		avatar = v.AvatarURL.Value
	}
	if v.AvatarURL.Set || sub != *current.SubdivisionID {
		if err = validateAvatar(ctx, tx, p, avatar, []uuid.UUID{sub}); err != nil {
			adminapi.Error(w, 400, "invalid avatar")
			return
		}
	}
	if role == "owner" {
		status := current.Status
		if v.Status != nil {
			status = *v.Status
		}
		if status != "active" {
			adminapi.Error(w, 400, "new owner must be active")
			return
		}
		// A leader transfer never creates a second owner or leaves the organization without one.
		tag, e := tx.Exec(ctx, `UPDATE lmsapp.users SET role='admin',subdivision_id=COALESCE(subdivision_id,$3) WHERE id=$1 AND organization_id=$2 AND role='owner' AND archived_at IS NULL`, p.UserID, p.OrganizationID, sub)
		if e != nil || tag.RowsAffected() != 1 {
			adminapi.Error(w, 409, "organization owner changed")
			return
		}
		if _, e = tx.Exec(ctx, `INSERT INTO lmsapp.admin_subdivisions(organization_id,user_id,subdivision_id) SELECT $1,$2,id FROM lmsapp.subdivisions WHERE organization_id=$1 AND is_active AND archived_at IS NULL ON CONFLICT DO NOTHING`, p.OrganizationID, p.UserID); e != nil {
			adminapi.Error(w, 503, "service unavailable")
			return
		}
	}
	var hiredAt *time.Time
	if v.HiredAt.Value != nil {
		date, _ := parseHiredAt(*v.HiredAt.Value)
		hiredAt = &date
	}
	u, err := scan(tx.QueryRow(ctx, `UPDATE lmsapp.users SET subdivision_id=$3,last_name=COALESCE($4,last_name),first_name=COALESCE($5,first_name),role=$6,status=COALESCE($7::lmsapp.user_status,status),position=COALESCE($8,position),email=NULLIF($9,''),phone_number=CASE WHEN $10 THEN $11 ELSE phone_number END,middle_name=CASE WHEN $12 THEN $13 ELSE middle_name END,avatar_url=CASE WHEN $14 THEN $15 ELSE avatar_url END,hired_at=CASE WHEN $16 THEN $17 ELSE hired_at END,telegram=CASE WHEN $18 THEN $19 ELSE telegram END,whatsapp=CASE WHEN $20 THEN $21 ELSE whatsapp END,vk=CASE WHEN $22 THEN $23 ELSE vk END WHERE id=$1 AND organization_id=$2 RETURNING `+columns, id, p.OrganizationID, sub, v.LastName, v.FirstName, role, v.Status, v.Position, email, v.PhoneNumber.Set, v.PhoneNumber.Value, v.MiddleName.Set, v.MiddleName.Value, v.AvatarURL.Set, v.AvatarURL.Value, v.HiredAt.Set, hiredAt, v.Telegram.Set, v.Telegram.Value, v.Whatsapp.Set, v.Whatsapp.Value, v.VK.Set, v.VK.Value))
	if err == nil {
		err = replaceScopes(ctx, tx, p.OrganizationID, id, scopes)
	}
	if err != nil {
		adminapi.Error(w, dbStatus(err), "could not update user")
		return
	}
	if err = tx.Commit(ctx); err != nil {
		adminapi.Error(w, dbStatus(err), "could not update user")
		return
	}
	u.SubdivisionIDs = scopes
	adminapi.JSON(w, 200, u)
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
	tag, err := h.pool.Exec(ctx, `UPDATE lmsapp.users SET status='archived',archived_at=now() WHERE id=$1 AND organization_id=$2 AND archived_at IS NULL AND ($3='owner' AND role IN ('admin','employee') OR $3='admin' AND role='employee' AND subdivision_id=ANY($4::uuid[]))`, id, p.OrganizationID, p.Role, p.ScopeIDs())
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

// ResetCredentials enforces the same role and subdivision boundary as profile edits.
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
	err = h.pool.QueryRow(ctx, `WITH managed_user AS MATERIALIZED (SELECT u.id FROM lmsapp.users u WHERE u.id=$1 AND u.organization_id=$2 AND u.archived_at IS NULL
 AND ($3='owner' AND u.role IN ('admin','employee') OR $3='admin' AND u.role='employee' AND u.subdivision_id=ANY($6::uuid[])) FOR UPDATE)
 UPDATE lmsapp.auth_details a SET login=COALESCE($4,a.login),password_hash=COALESCE($5,a.password_hash),must_change_password=CASE WHEN $5::text IS NOT NULL THEN true ELSE a.must_change_password END
 FROM managed_user u WHERE a.user_id=u.id RETURNING a.user_id`, id, p.OrganizationID, p.Role, v.Login, hash, p.ScopeIDs()).Scan(&updatedID)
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
