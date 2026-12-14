package analytics

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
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
	CourseID         *string    `json:"course_id"`
	ExamID           *string    `json:"exam_id"`
	ContentType      string     `json:"content_type"`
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

func (h *Handler) summary(ctx context.Context, p core_auth.Principal) (Summary, error) {
	var s Summary
	err := h.pool.QueryRow(ctx, summaryQuery, p.OrganizationID, p.ScopeIDs()).Scan(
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
	s, err := h.summary(ctx, p)
	if err != nil {
		internalError(w, "dashboard summary", err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (h *Handler) Analytics(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	s, err := h.summary(ctx, p)
	if err != nil {
		internalError(w, "analytics summary", err)
		return
	}
	rows, err := h.pool.Query(ctx, activityQuery, p.OrganizationID, p.ScopeIDs())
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
	var bottlenecks, weakQuestions json.RawMessage
	if err := h.pool.QueryRow(ctx, trainingDetailsQuery, p.OrganizationID, p.ScopeIDs()).Scan(&bottlenecks, &weakQuestions); err != nil {
		internalError(w, "analytics training details", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"summary": s, "daily_activity": activity, "bottlenecks": bottlenecks, "weak_questions": weakQuestions,
	})
}

func scanReport(row interface{ Scan(...any) error }) (ReportRow, error) {
	var item ReportRow
	var due, completed, examFinished sql.NullTime
	var examStatus sql.NullString
	var examScore sql.NullInt32
	err := row.Scan(&item.UserID, &item.EmployeeName, &item.SubdivisionID, &item.CourseID,
		&item.CourseTitle, &item.AssignedAt, &due, &item.ProgressStatus, &item.ProgressPercent,
		&completed, &examStatus, &examScore, &examFinished, &item.ExamID, &item.ContentType)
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
	args := filter.args(p)
	var total int
	if err := h.pool.QueryRow(ctx, reportCount, args...).Scan(&total); err != nil {
		internalError(w, "count reports", err)
		return
	}
	rows, err := h.pool.Query(ctx, reportSelect+` ORDER BY u.last_name, u.first_name, u.id, coalesce(c.title,x.title),coalesce(c.id,x.id) LIMIT $8 OFFSET $9`, append(args, limit, offset)...)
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
	rows, err := h.pool.Query(ctx, reportSelect+` ORDER BY u.last_name, u.first_name, u.id, coalesce(c.title,x.title),coalesce(c.id,x.id) LIMIT 10001`, filter.args(p)...)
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
	// Excel uses the BOM to identify UTF-8 when opening a local CSV file.
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		slog.Error("write report CSV BOM", "error", err)
		return
	}
	csvw := csv.NewWriter(w)
	csvw.UseCRLF = true
	_ = csvw.Write([]string{"user_id", "employee_name", "subdivision_id", "course_id", "course_title", "assigned_at", "due_at", "progress_status", "progress_percent", "completed_at", "exam_status", "exam_score_percent", "exam_finished_at", "exam_id", "content_type"})
	for _, item := range items {
		_ = csvw.Write([]string{
			item.UserID, safeCSVText(item.EmployeeName), item.SubdivisionID, stringValue(item.CourseID),
			safeCSVText(item.CourseTitle), item.AssignedAt.Format(time.RFC3339), timeString(item.DueAt),
			item.ProgressStatus, strconv.Itoa(item.ProgressPercent), timeString(item.CompletedAt),
			stringValue(item.ExamStatus), intValue(item.ExamScorePercent), timeString(item.ExamFinishedAt), stringValue(item.ExamID), item.ContentType,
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
	if p.Role != "owner" && p.Role != "admin" {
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
