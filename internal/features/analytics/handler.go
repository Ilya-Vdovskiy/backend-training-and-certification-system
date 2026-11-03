package analytics

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	core_auth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	core_http_server "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/server"
	core_postgres_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

type Handler struct{ pool core_postgres_pool.Pool }

func NewHandler(pool core_postgres_pool.Pool) *Handler { return &Handler{pool: pool} }

func (h *Handler) Routes() []core_http_server.Route {
	return []core_http_server.Route{
		{Method: http.MethodGet, Path: "/admin/dashboard/summary", Handler: h.Dashboard},
		{Method: http.MethodGet, Path: "/admin/analytics/summary", Handler: h.Dashboard},
		{Method: http.MethodGet, Path: "/admin/analytics", Handler: h.Analytics},
		{Method: http.MethodGet, Path: "/admin/analytics/results", Handler: h.Results},
		{Method: http.MethodGet, Path: "/admin/reports", Handler: h.Reports},
		{Method: http.MethodGet, Path: "/admin/reports/export.csv", Handler: h.ExportCSV},
	}
}

type Summary struct {
	Employees          int `json:"employees"`
	PublishedCourses   int `json:"published_courses"`
	ActiveExams        int `json:"active_exams"`
	ActiveAssignments  int `json:"active_assignments"`
	AssignedEmployees  int `json:"assigned_employees"`
	AssignedTrainings  int `json:"assigned_trainings"`
	CompletedTrainings int `json:"completed_trainings"`
	OverdueTrainings   int `json:"overdue_trainings"`
	AverageProgress    int `json:"average_progress_percent"`
	ExamPassRate       int `json:"exam_pass_rate_percent"`
}

type DailyActivity struct {
	Date             string `json:"date"`
	CoursesCompleted int    `json:"courses_completed"`
	ExamsPassed      int    `json:"exams_passed"`
	ExamsFailed      int    `json:"exams_failed"`
}

type ReportRow struct {
	UserID           string     `json:"user_id"`
	EmployeeName     string     `json:"employee_name"`
	SubdivisionID    string     `json:"subdivision_id"`
	CourseID         string     `json:"course_id"`
	CourseTitle      string     `json:"course_title"`
	AssignedAt       time.Time  `json:"assigned_at"`
	DueAt            *time.Time `json:"due_at"`
	ProgressStatus   string     `json:"progress_status"`
	ProgressPercent  int        `json:"progress_percent"`
	CompletedAt      *time.Time `json:"completed_at"`
	ExamStatus       *string    `json:"exam_status"`
	ExamScorePercent *int       `json:"exam_score_percent"`
	ExamFinishedAt   *time.Time `json:"exam_finished_at"`
}

const effectiveAssignments = `
	WITH targeted AS (
		SELECT a.course_id, u.id AS user_id, a.assigned_at, a.due_at
		FROM lmsapp.course_assignments a
		JOIN lmsapp.users u ON u.id = a.user_id AND u.organization_id = a.organization_id
		WHERE a.organization_id = $1::uuid AND a.status <> 'cancelled'
			AND u.role = 'employee' AND u.status <> 'archived'
		UNION ALL
		SELECT a.course_id, u.id, a.assigned_at, a.due_at
		FROM lmsapp.course_assignments a
		JOIN lmsapp.users u ON u.subdivision_id = a.subdivision_id AND u.organization_id = a.organization_id
		WHERE a.organization_id = $1::uuid AND a.status <> 'cancelled'
			AND a.subdivision_id IS NOT NULL AND u.role = 'employee' AND u.status <> 'archived'
		UNION ALL
		SELECT a.course_id, u.id, a.assigned_at, a.due_at
		FROM lmsapp.course_assignments a
		JOIN lmsapp.users u ON u.organization_id = a.organization_id
		WHERE a.organization_id = $1::uuid AND a.status <> 'cancelled'
			AND a.user_id IS NULL AND a.subdivision_id IS NULL
			AND u.role = 'employee' AND u.status <> 'archived'
	), effective AS (
		SELECT course_id, user_id, min(assigned_at) AS assigned_at, min(due_at) AS due_at
		FROM targeted GROUP BY course_id, user_id
	)`

const summaryQuery = effectiveAssignments + `
	SELECT
		(SELECT count(*) FROM lmsapp.users WHERE organization_id = $1::uuid AND role = 'employee' AND status <> 'archived')::int,
		(SELECT count(*) FROM lmsapp.courses WHERE organization_id = $1::uuid AND status = 'published')::int,
		(SELECT count(*) FROM lmsapp.exams WHERE organization_id = $1::uuid AND is_active)::int,
		(SELECT count(*) FROM lmsapp.course_assignments WHERE organization_id = $1::uuid AND status <> 'cancelled')::int,
		(SELECT count(DISTINCT user_id) FROM effective)::int,
		(SELECT count(*) FROM effective)::int,
		(SELECT count(*) FROM effective e JOIN lmsapp.user_course_progress p
			ON p.user_id = e.user_id AND p.course_id = e.course_id
			AND p.module_id IS NULL AND p.lesson_block_id IS NULL AND p.status = 'completed')::int,
		(SELECT count(*) FROM effective e LEFT JOIN lmsapp.user_course_progress p
			ON p.user_id = e.user_id AND p.course_id = e.course_id
			AND p.module_id IS NULL AND p.lesson_block_id IS NULL
			WHERE e.due_at < now() AND coalesce(p.status::text, '') <> 'completed')::int,
		(SELECT coalesce(round(avg(coalesce(p.progress_percent, 0))), 0) FROM effective e
			LEFT JOIN lmsapp.user_course_progress p ON p.user_id = e.user_id AND p.course_id = e.course_id
			AND p.module_id IS NULL AND p.lesson_block_id IS NULL)::int,
		(SELECT coalesce(round(100.0 * count(*) FILTER (WHERE status = 'passed') /
			nullif(count(*) FILTER (WHERE status IN ('passed', 'failed')), 0)), 0)
			FROM lmsapp.exam_attempts WHERE organization_id = $1::uuid)::int`

func (h *Handler) summary(ctx context.Context, organizationID string) (Summary, error) {
	var s Summary
	err := h.pool.QueryRow(ctx, summaryQuery, organizationID).Scan(
		&s.Employees, &s.PublishedCourses, &s.ActiveExams, &s.ActiveAssignments,
		&s.AssignedEmployees, &s.AssignedTrainings, &s.CompletedTrainings,
		&s.OverdueTrainings, &s.AverageProgress, &s.ExamPassRate,
	)
	return s, err
}

func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	s, err := h.summary(ctx, p.OrganizationID.String())
	if err != nil {
		internalError(w, "dashboard summary", err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

const activityQuery = `
	SELECT day::date::text,
		count(*) FILTER (WHERE kind = 'course')::int,
		count(*) FILTER (WHERE kind = 'passed')::int,
		count(*) FILTER (WHERE kind = 'failed')::int
	FROM (
		SELECT completed_at::date AS day, 'course' AS kind
		FROM lmsapp.user_course_progress
		WHERE organization_id = $1::uuid AND module_id IS NULL AND lesson_block_id IS NULL
			AND status = 'completed' AND completed_at >= now() - interval '30 days'
		UNION ALL
		SELECT finished_at::date, status::text
		FROM lmsapp.exam_attempts
		WHERE organization_id = $1::uuid AND status IN ('passed', 'failed')
			AND finished_at >= now() - interval '30 days'
	) activity
	GROUP BY day ORDER BY day`

func (h *Handler) Analytics(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	s, err := h.summary(ctx, p.OrganizationID.String())
	if err != nil {
		internalError(w, "analytics summary", err)
		return
	}
	rows, err := h.pool.Query(ctx, activityQuery, p.OrganizationID.String())
	if err != nil {
		internalError(w, "analytics activity", err)
		return
	}
	defer rows.Close()
	activity := make([]DailyActivity, 0)
	for rows.Next() {
		var day DailyActivity
		if err := rows.Scan(&day.Date, &day.CoursesCompleted, &day.ExamsPassed, &day.ExamsFailed); err != nil {
			internalError(w, "analytics activity scan", err)
			return
		}
		activity = append(activity, day)
	}
	if err := rows.Err(); err != nil {
		internalError(w, "analytics activity rows", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"summary": s, "daily_activity": activity})
}

const reportSelect = effectiveAssignments + `
	SELECT u.id::text, concat_ws(' ', u.last_name, u.first_name, u.middle_name),
		u.subdivision_id::text, c.id::text, c.title, e.assigned_at, e.due_at,
		coalesce(p.status::text, 'not_started'), coalesce(p.progress_percent, 0), p.completed_at,
		attempt.status::text, attempt.score_percent, attempt.finished_at
	FROM effective e
	JOIN lmsapp.users u ON u.id = e.user_id AND u.organization_id = $1::uuid
	JOIN lmsapp.courses c ON c.id = e.course_id AND c.organization_id = $1::uuid
	LEFT JOIN lmsapp.user_course_progress p ON p.user_id = e.user_id AND p.course_id = e.course_id
		AND p.organization_id = $1::uuid AND p.module_id IS NULL AND p.lesson_block_id IS NULL
	LEFT JOIN LATERAL (
		SELECT a.status, a.score_percent, a.finished_at
		FROM lmsapp.exam_attempts a
		WHERE a.organization_id = $1::uuid AND a.user_id = e.user_id AND a.course_id = e.course_id
		ORDER BY a.started_at DESC, a.attempt_number DESC LIMIT 1
	) attempt ON true` + reportFilter

const reportFilter = `
	WHERE ($2::uuid IS NULL OR e.user_id = $2::uuid)
		AND ($3::uuid IS NULL OR u.subdivision_id = $3::uuid)
		AND ($4::uuid IS NULL OR e.course_id = $4::uuid)
		AND ($5::timestamptz IS NULL OR e.assigned_at >= $5::timestamptz)
		AND ($6::timestamptz IS NULL OR e.assigned_at < $6::timestamptz)`

const reportCount = effectiveAssignments + `
	SELECT count(*)::int FROM effective e
	JOIN lmsapp.users u ON u.id = e.user_id AND u.organization_id = $1::uuid` + reportFilter

func scanReport(row interface{ Scan(...any) error }) (ReportRow, error) {
	var item ReportRow
	var due, completed, examFinished sql.NullTime
	var examStatus sql.NullString
	var examScore sql.NullInt32
	err := row.Scan(&item.UserID, &item.EmployeeName, &item.SubdivisionID, &item.CourseID,
		&item.CourseTitle, &item.AssignedAt, &due, &item.ProgressStatus, &item.ProgressPercent,
		&completed, &examStatus, &examScore, &examFinished)
	if err != nil {
		return ReportRow{}, err
	}
	if due.Valid {
		item.DueAt = &due.Time
	}
	if completed.Valid {
		item.CompletedAt = &completed.Time
	}
	if examStatus.Valid {
		item.ExamStatus = &examStatus.String
	}
	if examScore.Valid {
		n := int(examScore.Int32)
		item.ExamScorePercent = &n
	}
	if examFinished.Valid {
		item.ExamFinishedAt = &examFinished.Time
	}
	return item, nil
}

func (h *Handler) Reports(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	limit, offset, ok := pagination(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid limit or offset")
		return
	}
	filter, ok := parseFilters(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid report filters")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	args := filter.args(p.OrganizationID.String())
	var total int
	if err := h.pool.QueryRow(ctx, reportCount, args...).Scan(&total); err != nil {
		internalError(w, "count reports", err)
		return
	}
	rows, err := h.pool.Query(ctx, reportSelect+` ORDER BY u.last_name, u.first_name, u.id, c.title, c.id LIMIT $7 OFFSET $8`, append(args, limit, offset)...)
	if err != nil {
		internalError(w, "list reports", err)
		return
	}
	defer rows.Close()
	items := make([]ReportRow, 0)
	for rows.Next() {
		item, err := scanReport(rows)
		if err != nil {
			internalError(w, "scan report", err)
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		internalError(w, "iterate reports", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "limit": limit, "offset": offset})
}

func (h *Handler) ExportCSV(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	filter, ok := parseFilters(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid report filters")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	// Cap synchronous exports to keep memory and response time bounded.
	rows, err := h.pool.Query(ctx, reportSelect+` ORDER BY u.last_name, u.first_name, u.id, c.title, c.id LIMIT 10001`, filter.args(p.OrganizationID.String())...)
	if err != nil {
		internalError(w, "export reports", err)
		return
	}
	defer rows.Close()
	items := make([]ReportRow, 0)
	for rows.Next() {
		if len(items) == 10000 {
			writeError(w, http.StatusUnprocessableEntity, "report exceeds 10000 rows")
			return
		}
		item, err := scanReport(rows)
		if err != nil {
			internalError(w, "export report scan", err)
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		internalError(w, "export report rows", err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="training-report.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	csvw := csv.NewWriter(w)
	_ = csvw.Write([]string{"user_id", "employee_name", "subdivision_id", "course_id", "course_title", "assigned_at", "due_at", "progress_status", "progress_percent", "completed_at", "exam_status", "exam_score_percent", "exam_finished_at"})
	for _, item := range items {
		_ = csvw.Write([]string{
			item.UserID, safeCSVText(item.EmployeeName), item.SubdivisionID, item.CourseID,
			safeCSVText(item.CourseTitle), item.AssignedAt.Format(time.RFC3339), timeString(item.DueAt),
			item.ProgressStatus, strconv.Itoa(item.ProgressPercent), timeString(item.CompletedAt),
			stringValue(item.ExamStatus), intValue(item.ExamScorePercent), timeString(item.ExamFinishedAt),
		})
	}
	csvw.Flush()
	if err := csvw.Error(); err != nil {
		slog.Error("write report CSV", "error", err)
	}
}

func timeString(value *time.Time) string {
	if value == nil {
		return ""
	}
	return value.Format(time.RFC3339)
}
func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
func intValue(value *int) string {
	if value == nil {
		return ""
	}
	return strconv.Itoa(*value)
}

func safeCSVText(value string) string {
	for _, r := range value {
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			continue
		}
		if r == '=' || r == '+' || r == '-' || r == '@' {
			return "'" + value
		}
		break
	}
	return value
}

func principal(w http.ResponseWriter, r *http.Request) (core_auth.Principal, bool) {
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
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 200 {
			return 0, 0, false
		}
		limit = n
	}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		n, err := strconv.Atoi(raw)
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
func internalError(w http.ResponseWriter, operation string, err error) {
	if errors.Is(err, context.DeadlineExceeded) {
		slog.Warn(operation, "error", err)
	} else {
		slog.Error(operation, "error", err)
	}
	writeError(w, http.StatusInternalServerError, "internal server error")
}
