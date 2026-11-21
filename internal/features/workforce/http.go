package workforce

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	auth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	server "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/server"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

type Handler struct {
	db               pool.TransactionalPool
	materialRecorder func(context.Context, pool.Tx, auth.Principal, uuid.UUID, uuid.UUID) error
}

func NewHandler(db pool.TransactionalPool) *Handler { return &Handler{db: db} }

// SetMaterialRecorder connects the existing baseline course progress to initial
// program reading without coupling workforce to the learning package.
func (h *Handler) SetMaterialRecorder(recorder func(context.Context, pool.Tx, auth.Principal, uuid.UUID, uuid.UUID) error) {
	h.materialRecorder = recorder
}

func (h *Handler) Routes() []server.Route {
	return []server.Route{
		{Method: "GET", Path: "/admin/positions", Handler: h.positions}, {Method: "POST", Path: "/admin/positions", Handler: h.savePosition}, {Method: "PUT", Path: "/admin/positions/{id}", Handler: h.savePosition},
		{Method: "GET", Path: "/admin/position-memberships", Handler: h.memberships}, {Method: "PUT", Path: "/admin/position-memberships", Handler: h.assignPosition},
		{Method: "GET", Path: "/admin/programs", Handler: h.programs}, {Method: "POST", Path: "/admin/programs", Handler: h.saveProgram}, {Method: "GET", Path: "/admin/programs/{id}", Handler: h.program}, {Method: "PUT", Path: "/admin/programs/{id}", Handler: h.saveProgram}, {Method: "POST", Path: "/admin/programs/{id}/enroll", Handler: h.enroll}, {Method: "POST", Path: "/admin/programs/{id}/run", Handler: h.runProgram},
		{Method: "GET", Path: "/admin/competencies", Handler: h.competencies}, {Method: "POST", Path: "/admin/competencies", Handler: h.saveCompetency}, {Method: "PUT", Path: "/admin/competencies/{id}", Handler: h.saveCompetency}, {Method: "GET", Path: "/admin/competency-matrix", Handler: h.matrix},
		{Method: "GET", Path: "/admin/practice-templates", Handler: h.templates}, {Method: "POST", Path: "/admin/practice-templates", Handler: h.saveTemplate}, {Method: "PUT", Path: "/admin/practice-templates/{id}", Handler: h.saveTemplate},
		{Method: "GET", Path: "/admin/practice-assignments", Handler: h.practices}, {Method: "POST", Path: "/admin/practice-assignments", Handler: h.assignPractice}, {Method: "POST", Path: "/admin/practice-assignments/{id}/submit", Handler: h.submitPractice},
		{Method: "GET", Path: "/admin/workforce-analytics", Handler: h.analytics},
		{Method: "GET", Path: "/employee/programs", Handler: h.employeePrograms}, {Method: "GET", Path: "/employee/programs/{id}", Handler: h.employeeProgram}, {Method: "POST", Path: "/employee/programs/{id}/steps/{step_id}/materials/{block_id}/complete", Handler: h.completeMaterial},
		{Method: "GET", Path: "/employee/skills", Handler: h.matrix}, {Method: "GET", Path: "/employee/mentoring", Handler: h.practices}, {Method: "POST", Path: "/employee/mentoring/{id}/submit", Handler: h.submitPractice},
	}
}

var errInvalid = errors.New("invalid request")
var errDenied = errors.New("forbidden")

func fail(w http.ResponseWriter, err error) {
	code := 503
	message := "service unavailable"
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, pool.ErrNoRows):
		code = 404
		message = "resource not found"
	case errors.Is(err, errInvalid):
		code = 400
		message = err.Error()
	case errors.Is(err, errDenied):
		code = 403
		message = "forbidden"
	case errors.As(err, &pg):
		if pg.Code == "23505" {
			code = 409
			message = "conflicting resource"
		} else if pg.Code == "23503" || pg.Code == "23514" || pg.Code == "22001" {
			code = 400
			message = "invalid references or data"
		}
	}
	if code == 503 {
		slog.Error("workforce request", "error", err)
	}
	adminapi.Error(w, code, message)
}
func identity(w http.ResponseWriter, r *http.Request) (auth.Principal, bool) {
	p, ok := auth.FromContext(r.Context())
	if !ok || p.OrganizationID == uuid.Nil || p.UserID == uuid.Nil {
		adminapi.Error(w, 401, "authentication required")
		return p, false
	}
	employee := strings.HasPrefix(r.URL.Path, "/api/v1/employee/") || strings.HasPrefix(r.URL.Path, "/employee/")
	if employee {
		if p.Role != "employee" || p.ActorID != uuid.Nil || len(p.SubdivisionIDs) != 1 {
			adminapi.Error(w, 403, "employee access required")
			return p, false
		}
	} else if p.Role != "owner" && p.Role != "admin" {
		adminapi.Error(w, 403, "manager access required")
		return p, false
	}
	return p, true
}
func scopeAllowed(p auth.Principal, id *uuid.UUID) bool {
	return id == nil && p.Role == "owner" || id != nil && p.CanAccessSubdivision(*id)
}
func (h *Handler) ctx(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), h.db.OpTimeout())
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := adminapi.Decode(r, v); err != nil {
		fail(w, errInvalid)
		return false
	}
	return true
}
func pathID(r *http.Request) (uuid.UUID, error) {
	v, e := uuid.Parse(r.PathValue("id"))
	if e != nil || v == uuid.Nil {
		return uuid.Nil, errInvalid
	}
	return v, nil
}
func titleOK(s string, max int) bool {
	n := len([]rune(strings.TrimSpace(s)))
	return n > 0 && n <= max
}
func (h *Handler) json(w http.ResponseWriter, ctx context.Context, sql string, args ...any) {
	var raw json.RawMessage
	if err := h.db.QueryRow(ctx, sql, args...).Scan(&raw); err != nil {
		fail(w, err)
		return
	}
	adminapi.JSON(w, 200, raw)
}
func paging(r *http.Request) (int, int, error) {
	if !strings.Contains(r.URL.Path, "/employee/") {
		return adminapi.Page(r)
	}
	p, s := 1, 20
	for key, target := range map[string]*int{"page": &p, "page_size": &s} {
		if raw := r.URL.Query().Get(key); raw != "" {
			n, e := strconv.Atoi(raw)
			if e != nil || n < 1 || key == "page_size" && n > 100 || key == "page" && n > 50000 {
				return 0, 0, errInvalid
			}
			*target = n
		}
	}
	return s, (p - 1) * s, nil
}
func listSQL(base string) string {
	return `WITH found AS (` + base + `) SELECT jsonb_build_object('items',COALESCE((SELECT jsonb_agg(x.row) FROM (SELECT row FROM found LIMIT $4 OFFSET $5)x),'[]'::jsonb),'total',(SELECT count(*) FROM found),'page_size',$4::int,'page',($5::int/$4::int)+1) `
}
func (h *Handler) list(w http.ResponseWriter, r *http.Request, p auth.Principal, base string, args ...any) {
	limit, offset, e := paging(r)
	if e != nil {
		fail(w, e)
		return
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	params := []any{p.OrganizationID, p.ScopeIDs(), p.UserID, limit, offset}
	params = append(params, args...)
	h.json(w, ctx, listSQL(base), params...)
}
func validID(v *uuid.UUID) bool { return v == nil || *v != uuid.Nil }
func invalidf(s string) error   { return fmt.Errorf("%s: %w", s, errInvalid) }
