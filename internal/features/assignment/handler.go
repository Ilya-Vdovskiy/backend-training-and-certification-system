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

type Handler struct {
	pool core_postgres_pool.TransactionalPool
}

func NewHandler(pool core_postgres_pool.TransactionalPool) *Handler { return &Handler{pool: pool} }
func (h *Handler) Routes() []core_http_server.Route {
	return []core_http_server.Route{
		{Method: http.MethodGet, Path: "/admin/assignments", Handler: h.List},
		{Method: http.MethodPost, Path: "/admin/assignments", Handler: h.Create},
		{Method: http.MethodPost, Path: "/admin/assignments/{id}/cancel", Handler: h.Cancel},
		{Method: http.MethodDelete, Path: "/admin/assignments/{id}", Handler: h.Delete},
	}
}

type Assignment struct {
	ID            string      `json:"id"`
	ContentType   string      `json:"content_type"`
	CourseID      *string     `json:"course_id"`
	CourseTitle   string      `json:"course_title"`
	ExamID        *string     `json:"exam_id"`
	ExamTitle     *string     `json:"exam_title"`
	LinkedExamIDs []uuid.UUID `json:"linked_exam_ids"`
	TargetType    string      `json:"target_type"`
	SubdivisionID *string     `json:"subdivision_id"`
	UserID        *string     `json:"user_id"`
	Status        string      `json:"status"`
	AssignedAt    time.Time   `json:"assigned_at"`
	DueAt         *time.Time  `json:"due_at"`
	StartedAt     *time.Time  `json:"started_at"`
	CompletedAt   *time.Time  `json:"completed_at"`
}
type createRequest struct {
	ContentType   string     `json:"content_type"`
	CourseID      string     `json:"course_id"`
	ExamID        string     `json:"exam_id"`
	TargetType    string     `json:"target_type"`
	SubdivisionID *string    `json:"subdivision_id"`
	UserID        *string    `json:"user_id"`
	DueAt         *time.Time `json:"due_at"`
}

func (r createRequest) validate() (uuid.UUID, *uuid.UUID, *uuid.UUID, bool) {
	raw := r.CourseID
	switch r.ContentType {
	case "", "course":
		if r.ExamID != "" {
			return uuid.Nil, nil, nil, false
		}
	case "exam":
		if r.CourseID != "" {
			return uuid.Nil, nil, nil, false
		}
		raw = r.ExamID
	default:
		return uuid.Nil, nil, nil, false
	}
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, nil, nil, false
	}
	switch r.TargetType {
	case "organization":
		return id, nil, nil, r.SubdivisionID == nil && r.UserID == nil
	case "subdivision":
		if r.SubdivisionID == nil || r.UserID != nil {
			return uuid.Nil, nil, nil, false
		}
		sid, e := uuid.Parse(*r.SubdivisionID)
		return id, &sid, nil, e == nil && sid != uuid.Nil
	case "user":
		if r.UserID == nil || r.SubdivisionID != nil {
			return uuid.Nil, nil, nil, false
		}
		uid, e := uuid.Parse(*r.UserID)
		return id, nil, &uid, e == nil && uid != uuid.Nil
	}
	return uuid.Nil, nil, nil, false
}
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	p, ok := adminPrincipal(w, r)
	if !ok {
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, 415, "Content-Type must be application/json")
		return
	}
	var req createRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		writeError(w, 400, "invalid JSON body")
		return
	}
	if decoder.Decode(new(any)) != io.EOF {
		writeError(w, 400, "expected one JSON object")
		return
	}
	contentID, subdivisionID, userID, valid := req.validate()
	if !valid || req.DueAt != nil && !req.DueAt.After(time.Now()) {
		writeError(w, 400, "invalid assignment target, content or due_at")
		return
	}
	if req.ContentType == "" {
		req.ContentType = "course"
	}
	if p.Role == "admin" && (req.TargetType == "organization" || subdivisionID != nil && !p.CanAccessSubdivision(*subdivisionID)) {
		writeError(w, 403, "assignment target outside permitted subdivisions")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		writeError(w, 503, "service unavailable")
		return
	}
	defer tx.Rollback(ctx)
	// All learning mutations lock the parent course before its linked exam. A
	// subsequent statement then observes the committed scope after waiting.
	if req.ContentType == "course" {
		var locked uuid.UUID
		err = tx.QueryRow(ctx, `SELECT id FROM lmsapp.courses WHERE organization_id=$1 AND id=$2 FOR UPDATE`, p.OrganizationID, contentID).Scan(&locked)
	} else {
		var parent *uuid.UUID
		err = tx.QueryRow(ctx, `SELECT course_id FROM lmsapp.exams WHERE organization_id=$1 AND id=$2`, p.OrganizationID, contentID).Scan(&parent)
		if err == nil && parent != nil {
			var locked uuid.UUID
			err = tx.QueryRow(ctx, `SELECT id FROM lmsapp.courses WHERE organization_id=$1 AND id=$2 FOR UPDATE`, p.OrganizationID, parent).Scan(&locked)
		}
		if err == nil {
			var locked uuid.UUID
			err = tx.QueryRow(ctx, `SELECT id FROM lmsapp.exams WHERE organization_id=$1 AND id=$2 FOR UPDATE`, p.OrganizationID, contentID).Scan(&locked)
		}
	}
	if err != nil {
		if errors.Is(err, core_postgres_pool.ErrNoRows) {
			writeError(w, 404, "learning content not found")
		} else {
			slog.Error("lock assignment content", "error", err)
			writeError(w, 503, "service unavailable")
		}
		return
	}
	if userID != nil {
		var locked uuid.UUID
		err = tx.QueryRow(ctx, `SELECT id FROM lmsapp.users WHERE organization_id=$1 AND id=$2 FOR SHARE`, p.OrganizationID, userID).Scan(&locked)
	}
	if err == nil && subdivisionID != nil {
		var locked uuid.UUID
		err = tx.QueryRow(ctx, `SELECT id FROM lmsapp.subdivisions WHERE organization_id=$1 AND id=$2 FOR SHARE`, p.OrganizationID, subdivisionID).Scan(&locked)
	}
	if err != nil {
		if errors.Is(err, core_postgres_pool.ErrNoRows) {
			writeError(w, 404, "assignment target not found")
		} else {
			writeError(w, 503, "service unavailable")
		}
		return
	}
	const query = `
 INSERT INTO lmsapp.course_assignments(organization_id,course_id,exam_id,subdivision_id,user_id,due_at)
 SELECT $1::uuid,CASE WHEN $6='course' THEN $2::uuid END,CASE WHEN $6='exam' THEN $2::uuid END,$3::uuid,$4::uuid,$5::timestamptz
 WHERE EXISTS(
  SELECT 1 FROM (
   SELECT c.id FROM lmsapp.courses c WHERE c.organization_id=$1 AND c.id=$2 AND c.status='published' AND $6='course'
   UNION ALL SELECT e.id FROM lmsapp.exams e WHERE e.organization_id=$1 AND e.id=$2 AND e.is_active AND $6='exam' AND (e.course_id IS NULL OR EXISTS(SELECT 1 FROM lmsapp.courses parent WHERE parent.organization_id=e.organization_id AND parent.id=e.course_id AND parent.status='published'))
  ) content
 )
 AND ($3::uuid IS NULL OR EXISTS(SELECT 1 FROM lmsapp.subdivisions s WHERE s.id=$3 AND s.organization_id=$1 AND s.is_active AND s.archived_at IS NULL))
 AND ($4::uuid IS NULL OR EXISTS(SELECT 1 FROM lmsapp.users u WHERE u.id=$4 AND u.organization_id=$1 AND u.role='employee' AND u.status<>'archived' AND (NOT $7::boolean OR u.subdivision_id=ANY($8::uuid[]))))
 AND (NOT $7::boolean OR $3::uuid=ANY($8::uuid[]) OR $4::uuid IS NOT NULL)
 AND (
  NOT EXISTS(SELECT 1 FROM lmsapp.course_subdivisions cs WHERE cs.organization_id=$1 AND cs.course_id=$2 AND $6='course') AND NOT EXISTS(SELECT 1 FROM lmsapp.exam_subdivisions es WHERE es.organization_id=$1 AND es.exam_id=$2 AND $6='exam')
  OR EXISTS(SELECT 1 FROM (
   SELECT cs.subdivision_id FROM lmsapp.course_subdivisions cs WHERE cs.organization_id=$1 AND cs.course_id=$2 AND $6='course'
   UNION ALL SELECT es.subdivision_id FROM lmsapp.exam_subdivisions es WHERE es.organization_id=$1 AND es.exam_id=$2 AND $6='exam'
  ) scope WHERE scope.subdivision_id=COALESCE($3::uuid,(SELECT subdivision_id FROM lmsapp.users WHERE organization_id=$1 AND id=$4::uuid)))
 ) RETURNING id::text`
	var id string
	err = tx.QueryRow(ctx, query, p.OrganizationID, contentID, uuidArg(subdivisionID), uuidArg(userID), req.DueAt, req.ContentType, p.Role == "admin", p.ScopeIDs()).Scan(&id)
	if err != nil {
		if errors.Is(err, core_postgres_pool.ErrNoRows) {
			writeError(w, 404, "available course, active exam or permitted target not found")
			return
		}
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			writeError(w, 409, "active assignment already exists")
			return
		}
		slog.Error("create assignment", "error", err)
		writeError(w, 500, "internal server error")
		return
	}
	if err = tx.Commit(ctx); err != nil {
		slog.Error("commit assignment", "error", err)
		writeError(w, 503, "service unavailable")
		return
	}
	item, err := h.get(ctx, p, id)
	if err != nil {
		slog.Error("load created assignment", "error", err)
		writeError(w, 500, "internal server error")
		return
	}
	writeJSON(w, 201, item)
}
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	p, ok := adminPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, ok := pagination(r)
	if !ok {
		writeError(w, 400, "invalid limit or offset")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	var total int
	if err := h.pool.QueryRow(ctx, `SELECT count(*) FROM lmsapp.course_assignments a WHERE a.organization_id=$1`+assignmentScope, p.OrganizationID, p.Role == "admin", p.ScopeIDs()).Scan(&total); err != nil {
		slog.Error("count assignments", "error", err)
		writeError(w, 500, "internal server error")
		return
	}
	rows, err := h.pool.Query(ctx, assignmentSelect+assignmentScope+` ORDER BY a.assigned_at DESC,a.id DESC LIMIT $4 OFFSET $5`, p.OrganizationID, p.Role == "admin", p.ScopeIDs(), limit, offset)
	if err != nil {
		slog.Error("list assignments", "error", err)
		writeError(w, 500, "internal server error")
		return
	}
	defer rows.Close()
	items := []Assignment{}
	for rows.Next() {
		item, e := scanAssignment(rows)
		if e != nil {
			slog.Error("scan assignment", "error", e)
			writeError(w, 500, "internal server error")
			return
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		slog.Error("iterate assignments", "error", err)
		writeError(w, 500, "internal server error")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "total": total, "limit": limit, "offset": offset})
}
func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request) {
	p, ok := adminPrincipal(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil {
		writeError(w, 400, "invalid assignment id")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	tag, err := h.pool.Exec(ctx, `UPDATE lmsapp.course_assignments a SET status='cancelled' WHERE a.organization_id=$1 AND a.id=$4 AND a.status IN ('assigned','in_progress','overdue')`+assignmentScope, p.OrganizationID, p.Role == "admin", p.ScopeIDs(), id)
	if err != nil {
		slog.Error("cancel assignment", "error", err)
		writeError(w, 500, "internal server error")
		return
	}
	if tag.RowsAffected() == 0 {
		var status string
		err = h.pool.QueryRow(ctx, `SELECT a.status::text FROM lmsapp.course_assignments a WHERE a.organization_id=$1 AND a.id=$4`+assignmentScope, p.OrganizationID, p.Role == "admin", p.ScopeIDs(), id).Scan(&status)
		if errors.Is(err, core_postgres_pool.ErrNoRows) {
			writeError(w, 404, "assignment not found")
		} else if err != nil {
			slog.Error("load assignment status", "error", err)
			writeError(w, 500, "internal server error")
		} else {
			writeError(w, 409, "assignment cannot be cancelled")
		}
		return
	}
	item, err := h.get(ctx, p, id.String())
	if err != nil {
		slog.Error("load cancelled assignment", "error", err)
		writeError(w, 500, "internal server error")
		return
	}
	writeJSON(w, 200, item)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	p, ok := adminPrincipal(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil {
		writeError(w, 400, "invalid assignment id")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	// Retain the assignment ID for enrollment steps that refer to it.
	tag, err := h.pool.Exec(ctx, `UPDATE lmsapp.course_assignments a SET deleted_at=now() WHERE a.organization_id=$1 AND a.id=$4 AND a.status='cancelled'`+assignmentScope, p.OrganizationID, p.Role == "admin", p.ScopeIDs(), id)
	if err != nil {
		slog.Error("delete assignment", "error", err)
		writeError(w, 500, "internal server error")
		return
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		err := h.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.course_assignments a WHERE a.organization_id=$1 AND a.id=$4`+assignmentScope+`)`, p.OrganizationID, p.Role == "admin", p.ScopeIDs(), id).Scan(&exists)
		if err != nil {
			slog.Error("load assignment for deletion", "error", err)
			writeError(w, 500, "internal server error")
		} else if exists {
			writeError(w, 409, "cancel assignment before deleting it")
		} else {
			writeError(w, 404, "assignment not found")
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

const assignmentScope = ` AND a.deleted_at IS NULL AND (NOT $2::boolean OR a.subdivision_id=ANY($3::uuid[]) OR EXISTS(SELECT 1 FROM lmsapp.users target WHERE target.organization_id=a.organization_id AND target.id=a.user_id AND target.subdivision_id=ANY($3::uuid[])))`
const assignmentSelect = `
 SELECT a.id::text,a.course_id::text,COALESCE(c.title,''),
 CASE WHEN a.user_id IS NOT NULL THEN 'user' WHEN a.subdivision_id IS NOT NULL THEN 'subdivision' ELSE 'organization' END,
 a.subdivision_id::text,a.user_id::text,a.status::text,a.assigned_at,a.due_at,a.started_at,a.completed_at,
 CASE WHEN a.exam_id IS NULL THEN 'course' ELSE 'exam' END,a.exam_id::text,e.title,
 ARRAY(SELECT linked.id FROM lmsapp.exams linked WHERE linked.organization_id=a.organization_id AND linked.course_id=a.course_id AND linked.is_active ORDER BY linked.id)
 FROM lmsapp.course_assignments a
 LEFT JOIN lmsapp.courses c ON c.id=a.course_id AND c.organization_id=a.organization_id
 LEFT JOIN lmsapp.exams e ON e.id=a.exam_id AND e.organization_id=a.organization_id
 WHERE a.organization_id=$1::uuid`

func (h *Handler) get(ctx context.Context, p core_auth.Principal, id string) (Assignment, error) {
	return scanAssignment(h.pool.QueryRow(ctx, assignmentSelect+assignmentScope+` AND a.id=$4::uuid`, p.OrganizationID, p.Role == "admin", p.ScopeIDs(), id))
}

type scanner interface{ Scan(...any) error }

func scanAssignment(row scanner) (Assignment, error) {
	var item Assignment
	var subdivision, user sql.NullString
	var due, started, completed sql.NullTime
	err := row.Scan(&item.ID, &item.CourseID, &item.CourseTitle, &item.TargetType, &subdivision, &user, &item.Status, &item.AssignedAt, &due, &started, &completed, &item.ContentType, &item.ExamID, &item.ExamTitle, &item.LinkedExamIDs)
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
	if p.Role != "owner" && p.Role != "admin" {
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
