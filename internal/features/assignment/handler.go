package assignment

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	core_auth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	core_http_server "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/server"
	core_postgres_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

type Handler struct{ pool core_postgres_pool.Pool }

func NewHandler(pool core_postgres_pool.Pool) *Handler { return &Handler{pool: pool} }

func (h *Handler) Routes() []core_http_server.Route {
	return []core_http_server.Route{
		{Method: http.MethodGet, Path: "/admin/assignments", Handler: h.List},
		{Method: http.MethodPost, Path: "/admin/assignments", Handler: h.Create},
		{Method: http.MethodPost, Path: "/admin/assignments/{id}/cancel", Handler: h.Cancel},
	}
}

type Assignment struct {
	ID            string     `json:"id"`
	CourseID      string     `json:"course_id"`
	CourseTitle   string     `json:"course_title"`
	TargetType    string     `json:"target_type"`
	SubdivisionID *string    `json:"subdivision_id"`
	UserID        *string    `json:"user_id"`
	Status        string     `json:"status"`
	AssignedAt    time.Time  `json:"assigned_at"`
	DueAt         *time.Time `json:"due_at"`
	StartedAt     *time.Time `json:"started_at"`
	CompletedAt   *time.Time `json:"completed_at"`
}

type createRequest struct {
	CourseID      string     `json:"course_id"`
	TargetType    string     `json:"target_type"`
	SubdivisionID *string    `json:"subdivision_id"`
	UserID        *string    `json:"user_id"`
	DueAt         *time.Time `json:"due_at"`
}

func (r createRequest) validate() (uuid.UUID, *uuid.UUID, *uuid.UUID, bool) {
	courseID, err := uuid.Parse(r.CourseID)
	if err != nil || courseID == uuid.Nil {
		return uuid.Nil, nil, nil, false
	}
	switch r.TargetType {
	case "organization":
		return courseID, nil, nil, r.SubdivisionID == nil && r.UserID == nil
	case "subdivision":
		if r.SubdivisionID == nil || r.UserID != nil {
			return uuid.Nil, nil, nil, false
		}
		id, err := uuid.Parse(*r.SubdivisionID)
		if err != nil || id == uuid.Nil {
			return uuid.Nil, nil, nil, false
		}
		return courseID, &id, nil, true
	case "user":
		if r.UserID == nil || r.SubdivisionID != nil {
			return uuid.Nil, nil, nil, false
		}
		id, err := uuid.Parse(*r.UserID)
		if err != nil || id == uuid.Nil {
			return uuid.Nil, nil, nil, false
		}
		return courseID, nil, &id, true
	default:
		return uuid.Nil, nil, nil, false
	}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	p, ok := adminPrincipal(w, r)
	if !ok {
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	var req createRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if decoder.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusBadRequest, "expected one JSON object")
		return
	}
	courseID, subdivisionID, userID, valid := req.validate()
	if !valid || (req.DueAt != nil && !req.DueAt.After(time.Now())) {
		writeError(w, http.StatusBadRequest, "invalid assignment target, course or due_at")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	const query = `
		INSERT INTO lmsapp.course_assignments (organization_id, course_id, subdivision_id, user_id, due_at)
		SELECT $1::uuid, c.id, $3::uuid, $4::uuid, $5::timestamptz
		FROM lmsapp.courses c
		WHERE c.id = $2::uuid AND c.organization_id = $1::uuid AND c.status = 'published'
		  AND ($3::uuid IS NULL OR EXISTS (
		      SELECT 1 FROM lmsapp.subdivisions s
		      WHERE s.id = $3::uuid AND s.organization_id = $1::uuid AND s.is_active))
		  AND ($4::uuid IS NULL OR EXISTS (
		      SELECT 1 FROM lmsapp.users u
		      WHERE u.id = $4::uuid AND u.organization_id = $1::uuid
		        AND u.role = 'employee' AND u.status <> 'archived'))
		RETURNING id::text`
	var id string
	err = h.pool.QueryRow(ctx, query, p.OrganizationID.String(), courseID.String(), uuidArg(subdivisionID), uuidArg(userID), req.DueAt).Scan(&id)
	if err != nil {
		if errors.Is(err, core_postgres_pool.ErrNoRows) {
			writeError(w, http.StatusNotFound, "published course or target not found")
			return
		}
		var pgerr *pgconn.PgError
		if errors.As(err, &pgerr) && pgerr.Code == "23505" {
			writeError(w, http.StatusConflict, "active assignment already exists")
			return
		}
		slog.Error("create assignment", "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	assignment, err := h.get(ctx, p.OrganizationID.String(), id)
	if err != nil {
		slog.Error("load created assignment", "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusCreated, assignment)
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	p, ok := adminPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, ok := pagination(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid limit or offset")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	var total int
	if err := h.pool.QueryRow(ctx, `SELECT count(*) FROM lmsapp.course_assignments WHERE organization_id = $1::uuid`, p.OrganizationID.String()).Scan(&total); err != nil {
		slog.Error("count assignments", "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	rows, err := h.pool.Query(ctx, assignmentSelect+` ORDER BY a.assigned_at DESC, a.id DESC LIMIT $2 OFFSET $3`, p.OrganizationID.String(), limit, offset)
	if err != nil {
		slog.Error("list assignments", "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	defer rows.Close()
	items := make([]Assignment, 0)
	for rows.Next() {
		item, err := scanAssignment(rows)
		if err != nil {
			slog.Error("scan assignment", "error", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		slog.Error("iterate assignments", "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "limit": limit, "offset": offset})
}

func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request) {
	p, ok := adminPrincipal(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil {
		writeError(w, http.StatusBadRequest, "invalid assignment id")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	tag, err := h.pool.Exec(ctx, `UPDATE lmsapp.course_assignments SET status = 'cancelled' WHERE id = $1::uuid AND organization_id = $2::uuid AND status IN ('assigned', 'in_progress', 'overdue')`, id.String(), p.OrganizationID.String())
	if err != nil {
		slog.Error("cancel assignment", "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if tag.RowsAffected() == 0 {
		var status string
		err := h.pool.QueryRow(ctx, `SELECT status::text FROM lmsapp.course_assignments WHERE id = $1::uuid AND organization_id = $2::uuid`, id.String(), p.OrganizationID.String()).Scan(&status)
		if errors.Is(err, core_postgres_pool.ErrNoRows) {
			writeError(w, http.StatusNotFound, "assignment not found")
		} else if err != nil {
			slog.Error("load assignment status", "error", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
		} else {
			writeError(w, http.StatusConflict, "assignment cannot be cancelled")
		}
		return
	}
	item, err := h.get(ctx, p.OrganizationID.String(), id.String())
	if err != nil {
		slog.Error("load cancelled assignment", "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

const assignmentSelect = `
	SELECT a.id::text, a.course_id::text, c.title,
		CASE WHEN a.user_id IS NOT NULL THEN 'user' WHEN a.subdivision_id IS NOT NULL THEN 'subdivision' ELSE 'organization' END,
		a.subdivision_id::text, a.user_id::text, a.status::text,
		a.assigned_at, a.due_at, a.started_at, a.completed_at
	FROM lmsapp.course_assignments a
	JOIN lmsapp.courses c ON c.id = a.course_id AND c.organization_id = a.organization_id
	WHERE a.organization_id = $1::uuid`

func (h *Handler) get(ctx context.Context, organizationID, id string) (Assignment, error) {
	return scanAssignment(h.pool.QueryRow(ctx, assignmentSelect+` AND a.id = $2::uuid`, organizationID, id))
}

type scanner interface{ Scan(...any) error }

func scanAssignment(row scanner) (Assignment, error) {
	var item Assignment
	var subdivision, user sql.NullString
	var due, started, completed sql.NullTime
	err := row.Scan(&item.ID, &item.CourseID, &item.CourseTitle, &item.TargetType, &subdivision, &user, &item.Status, &item.AssignedAt, &due, &started, &completed)
	if err != nil {
		return Assignment{}, err
	}
	if subdivision.Valid {
		item.SubdivisionID = &subdivision.String
	}
	if user.Valid {
		item.UserID = &user.String
	}
	if due.Valid {
		item.DueAt = &due.Time
	}
	if started.Valid {
		item.StartedAt = &started.Time
	}
	if completed.Valid {
		item.CompletedAt = &completed.Time
	}
	return item, nil
}

func uuidArg(id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	return id.String()
}

func adminPrincipal(w http.ResponseWriter, r *http.Request) (core_auth.Principal, bool) {
	p, ok := core_auth.FromContext(r.Context())
	if !ok || p.UserID == uuid.Nil || p.OrganizationID == uuid.Nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return core_auth.Principal{}, false
	}
	if !core_auth.CanManage(p.Role) {
		writeError(w, http.StatusForbidden, "insufficient permissions")
		return core_auth.Principal{}, false
	}
	return p, true
}

func pagination(r *http.Request) (int, int, bool) {
	limit, offset := 50, 0
	if value := strings.TrimSpace(r.URL.Query().Get("limit")); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 200 {
			return 0, 0, false
		}
		limit = n
	}
	if value := strings.TrimSpace(r.URL.Query().Get("offset")); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 || n > 1000000 {
			return 0, 0, false
		}
		offset = n
	}
	return limit, offset, true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
