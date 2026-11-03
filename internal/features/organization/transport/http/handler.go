package organizationhttp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"

	core_auth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	core_http_server "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/server"
	core_postgres_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

type Handler struct {
	pool core_postgres_pool.TransactionalPool
}

func NewHandler(pool core_postgres_pool.TransactionalPool) *Handler { return &Handler{pool: pool} }

type Organization struct {
	ID          uuid.UUID  `json:"id"`
	Name        string     `json:"name"`
	Email       string     `json:"email"`
	City        string     `json:"city"`
	Street      string     `json:"street"`
	HouseNumber string     `json:"house_number"`
	VenueType   string     `json:"venue_type"`
	LogoURL     *string    `json:"logo_url"`
	PhoneNumber *string    `json:"phone_number"`
	IsActive    bool       `json:"is_active"`
	ArchivedAt  *time.Time `json:"archived_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type input struct {
	Name        string  `json:"name"`
	Email       string  `json:"email"`
	City        string  `json:"city"`
	Street      string  `json:"street"`
	HouseNumber string  `json:"house_number"`
	VenueType   string  `json:"venue_type"`
	LogoURL     *string `json:"logo_url"`
	PhoneNumber *string `json:"phone_number"`
}

const columns = `id, name, email, city, street, house_number, venue_type, logo_url, phone_number, is_active, archived_at, created_at, updated_at`

func (h *Handler) Routes() []core_http_server.Route {
	return []core_http_server.Route{
		core_http_server.NewRoute(http.MethodGet, "/admin/organizations", h.list),
		core_http_server.NewRoute(http.MethodPost, "/admin/organizations", h.create),
		core_http_server.NewRoute(http.MethodGet, "/admin/organizations/{id}", h.get),
		core_http_server.NewRoute(http.MethodPatch, "/admin/organizations/{id}", h.patch),
		core_http_server.NewRoute(http.MethodDelete, "/admin/organizations/{id}", h.deactivate),
		core_http_server.NewRoute(http.MethodPost, "/admin/organizations/{id}/activate", h.activate),
		core_http_server.NewRoute(http.MethodPost, "/admin/organizations/{id}/initial-admin", h.initialAdmin),
	}
}

func principal(r *http.Request) (core_auth.Principal, bool) {
	p, ok := core_auth.FromContext(r.Context())
	return p, ok && core_auth.CanManage(p.Role)
}

func parseID(r *http.Request, p core_auth.Principal) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	return id, err == nil && (p.Role == "super_admin" || id == p.OrganizationID)
}

func scan(row core_postgres_pool.Row) (Organization, error) {
	var o Organization
	err := row.Scan(&o.ID, &o.Name, &o.Email, &o.City, &o.Street, &o.HouseNumber,
		&o.VenueType, &o.LogoURL, &o.PhoneNumber, &o.IsActive, &o.ArchivedAt, &o.CreatedAt, &o.UpdatedAt)
	return o, err
}

func write(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func fail(w http.ResponseWriter, status int) {
	write(w, status, map[string]string{"error": http.StatusText(status)})
}

func decode(r *http.Request, dst any) error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return errors.New("JSON required")
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20+1))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("trailing JSON")
	}
	if dec.InputOffset() > 1<<20 {
		return errors.New("body too large")
	}
	return nil
}

func valid(in input) bool {
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.TrimSpace(in.Email)
	if len([]rune(in.Name)) < 3 || len([]rune(in.Name)) > 100 || len(in.Email) > 100 || len(in.City) < 2 || len(in.City) > 100 || len(in.Street) < 2 || len(in.Street) > 100 || len(in.HouseNumber) < 1 || len(in.HouseNumber) > 20 || len(in.VenueType) < 1 || len(in.VenueType) > 50 {
		return false
	}
	address, err := mail.ParseAddress(in.Email)
	if err != nil || !strings.EqualFold(address.Address, in.Email) {
		return false
	}
	if in.LogoURL != nil {
		u, err := url.Parse(*in.LogoURL)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
			return false
		}
	}
	if in.PhoneNumber != nil {
		phone := *in.PhoneNumber
		if len(phone) < 10 || len(phone) > 15 || phone[0] != '+' {
			return false
		}
		for _, c := range phone[1:] {
			if c < '0' || c > '9' {
				return false
			}
		}
	}
	return true
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(r)
	if !ok {
		fail(w, http.StatusForbidden)
		return
	}
	limit, offset := 50, 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 100 {
			fail(w, 400)
			return
		}
		limit = value
	}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 || value > 1000000 {
			fail(w, 400)
			return
		}
		offset = value
	}
	ctx, cancel := h.context(r)
	defer cancel()
	query := `SELECT ` + columns + ` FROM lmsapp.organizations WHERE id=$1 ORDER BY created_at DESC LIMIT $2 OFFSET $3`
	args := []any{p.OrganizationID, limit, offset}
	if p.Role == "super_admin" {
		query = `SELECT ` + columns + ` FROM lmsapp.organizations ORDER BY created_at DESC LIMIT $1 OFFSET $2`
		args = []any{limit, offset}
	}
	rows, err := h.pool.Query(ctx, query, args...)
	if err != nil {
		fail(w, 500)
		return
	}
	defer rows.Close()
	items := make([]Organization, 0)
	for rows.Next() {
		var o Organization
		if err := rows.Scan(&o.ID, &o.Name, &o.Email, &o.City, &o.Street, &o.HouseNumber, &o.VenueType, &o.LogoURL, &o.PhoneNumber, &o.IsActive, &o.ArchivedAt, &o.CreatedAt, &o.UpdatedAt); err != nil {
			fail(w, 500)
			return
		}
		items = append(items, o)
	}
	if rows.Err() != nil {
		fail(w, 500)
		return
	}
	write(w, 200, items)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(r)
	if !ok {
		fail(w, 403)
		return
	}
	id, ok := parseID(r, p)
	if !ok {
		fail(w, 404)
		return
	}
	ctx, cancel := h.context(r)
	defer cancel()
	o, err := scan(h.pool.QueryRow(ctx, `SELECT `+columns+` FROM lmsapp.organizations WHERE id=$1`, id))
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		fail(w, 404)
		return
	}
	if err != nil {
		fail(w, 500)
		return
	}
	write(w, 200, o)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(r)
	if !ok || p.Role != "super_admin" {
		fail(w, 403)
		return
	}
	var in input
	if decode(r, &in) != nil || !valid(in) {
		fail(w, 400)
		return
	}
	ctx, cancel := h.context(r)
	defer cancel()
	o, err := scan(h.pool.QueryRow(ctx, `INSERT INTO lmsapp.organizations(name,email,city,street,house_number,venue_type,logo_url,phone_number) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING `+columns, in.Name, strings.ToLower(in.Email), in.City, in.Street, in.HouseNumber, in.VenueType, in.LogoURL, in.PhoneNumber))
	if err != nil {
		if conflict(err) {
			fail(w, 409)
		} else {
			fail(w, 500)
		}
		return
	}
	write(w, 201, o)
}

func (h *Handler) patch(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(r)
	if !ok || (p.Role != "admin" && p.Role != "super_admin") {
		fail(w, 403)
		return
	}
	id, ok := parseID(r, p)
	if !ok {
		fail(w, 404)
		return
	}
	ctx, cancel := h.context(r)
	defer cancel()
	current, err := scan(h.pool.QueryRow(ctx, `SELECT `+columns+` FROM lmsapp.organizations WHERE id=$1`, id))
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		fail(w, 404)
		return
	}
	if err != nil {
		fail(w, 500)
		return
	}
	var raw map[string]json.RawMessage
	if decode(r, &raw) != nil || len(raw) == 0 {
		fail(w, 400)
		return
	}
	for key, value := range raw {
		switch key {
		case "name":
			if json.Unmarshal(value, &current.Name) != nil || string(value) == "null" {
				fail(w, 400)
				return
			}
		case "email":
			if json.Unmarshal(value, &current.Email) != nil || string(value) == "null" {
				fail(w, 400)
				return
			}
		case "city":
			if json.Unmarshal(value, &current.City) != nil || string(value) == "null" {
				fail(w, 400)
				return
			}
		case "street":
			if json.Unmarshal(value, &current.Street) != nil || string(value) == "null" {
				fail(w, 400)
				return
			}
		case "house_number":
			if json.Unmarshal(value, &current.HouseNumber) != nil || string(value) == "null" {
				fail(w, 400)
				return
			}
		case "venue_type":
			if json.Unmarshal(value, &current.VenueType) != nil || string(value) == "null" {
				fail(w, 400)
				return
			}
		case "logo_url":
			if json.Unmarshal(value, &current.LogoURL) != nil {
				fail(w, 400)
				return
			}
		case "phone_number":
			if json.Unmarshal(value, &current.PhoneNumber) != nil {
				fail(w, 400)
				return
			}
		default:
			fail(w, 400)
			return
		}
	}
	in := input{Name: current.Name, Email: current.Email, City: current.City, Street: current.Street, HouseNumber: current.HouseNumber, VenueType: current.VenueType, LogoURL: current.LogoURL, PhoneNumber: current.PhoneNumber}
	if !valid(in) {
		fail(w, 400)
		return
	}
	o, err := scan(h.pool.QueryRow(ctx, `UPDATE lmsapp.organizations SET name=$1,email=$2,city=$3,street=$4,house_number=$5,venue_type=$6,logo_url=$7,phone_number=$8 WHERE id=$9 AND updated_at=$10 RETURNING `+columns, in.Name, strings.ToLower(in.Email), in.City, in.Street, in.HouseNumber, in.VenueType, in.LogoURL, in.PhoneNumber, id, current.UpdatedAt))
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		fail(w, 409)
		return
	}
	if err != nil {
		if conflict(err) {
			fail(w, 409)
		} else {
			fail(w, 500)
		}
		return
	}
	write(w, 200, o)
}

func (h *Handler) deactivate(w http.ResponseWriter, r *http.Request) { h.setActive(w, r, false) }
func (h *Handler) activate(w http.ResponseWriter, r *http.Request)   { h.setActive(w, r, true) }

func (h *Handler) setActive(w http.ResponseWriter, r *http.Request, active bool) {
	p, ok := principal(r)
	if !ok || p.Role != "super_admin" {
		fail(w, 403)
		return
	}
	id, ok := parseID(r, p)
	if !ok {
		fail(w, 404)
		return
	}
	if id == p.OrganizationID && !active {
		fail(w, 409)
		return
	}
	ctx, cancel := h.context(r)
	defer cancel()
	var archived any
	if !active {
		archived = time.Now().UTC()
	}
	o, err := scan(h.pool.QueryRow(ctx, `UPDATE lmsapp.organizations SET is_active=$1, archived_at=$2 WHERE id=$3 RETURNING `+columns, active, archived, id))
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		fail(w, 404)
		return
	}
	if err != nil {
		fail(w, 500)
		return
	}
	write(w, 200, o)
}

func conflict(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (h *Handler) context(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), h.pool.OpTimeout())
}
