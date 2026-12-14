package analytics

import (
	"context"
	"database/sql"
	"net/http"
	"time"
)

type ResultRow struct {
	AttemptID     string     `json:"attempt_id"`
	UserID        string     `json:"user_id"`
	EmployeeName  string     `json:"employee_name"`
	SubdivisionID string     `json:"subdivision_id"`
	CourseID      *string    `json:"course_id"`
	CourseTitle   string     `json:"course_title"`
	ExamID        string     `json:"exam_id"`
	ExamTitle     string     `json:"exam_title"`
	Status        string     `json:"status"`
	AttemptNumber int        `json:"attempt_number"`
	ScorePoints   *int       `json:"score_points"`
	ScorePercent  *int       `json:"score_percent"`
	IsFinal       bool       `json:"is_final"`
	StartedAt     time.Time  `json:"started_at"`
	FinishedAt    *time.Time `json:"finished_at"`
}

const resultsFrom = `
	FROM lmsapp.exam_attempts a
	JOIN lmsapp.users u ON u.id = a.user_id AND u.organization_id = a.organization_id
	JOIN lmsapp.exams x ON x.id = a.exam_id AND x.organization_id = a.organization_id
	LEFT JOIN lmsapp.courses c ON c.id = a.course_id AND c.organization_id = a.organization_id`

var resultsFilter = `
	WHERE a.organization_id = $1::uuid
		AND ($2::uuid IS NULL OR a.user_id = $2::uuid)
		AND ($3::uuid IS NULL OR u.subdivision_id = $3::uuid)
		AND ($4::uuid IS NULL OR a.course_id = $4::uuid)
		AND ($5::timestamptz IS NULL OR coalesce(a.finished_at, a.started_at) >= $5::timestamptz)
		AND ($6::timestamptz IS NULL OR coalesce(a.finished_at, a.started_at) < $6::timestamptz)
		AND ($7::uuid[] IS NULL OR (u.subdivision_id=ANY($7::uuid[]) AND ` + attemptInEmployeeSubdivision + `))`

var resultsCount = `SELECT count(*)::int ` + resultsFrom + resultsFilter

var resultsSelect = `
	SELECT a.id::text, u.id::text,
		concat_ws(' ', u.last_name, u.first_name, u.middle_name), u.subdivision_id::text,
		c.id::text, coalesce(c.title,'Самостоятельный тест'), x.id::text, x.title, a.status::text, a.attempt_number,
		a.score_points, a.score_percent, a.is_final, a.started_at, a.finished_at ` +
	resultsFrom + resultsFilter

func (h *Handler) Results(w http.ResponseWriter, r *http.Request) {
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
		writeError(w, http.StatusBadRequest, "invalid result filters")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	args := filter.args(p)
	var total int
	if err := h.pool.QueryRow(ctx, resultsCount, args...).Scan(&total); err != nil {
		internalError(w, "count exam results", err)
		return
	}
	rows, err := h.pool.Query(ctx, resultsSelect+` ORDER BY coalesce(a.finished_at, a.started_at) DESC, a.id DESC LIMIT $8 OFFSET $9`, append(args, limit, offset)...)
	if err != nil {
		internalError(w, "list exam results", err)
		return
	}
	defer rows.Close()
	items := make([]ResultRow, 0)
	for rows.Next() {
		item, err := scanResult(rows)
		if err != nil {
			internalError(w, "scan exam result", err)
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		internalError(w, "iterate exam results", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "limit": limit, "offset": offset})
}

func scanResult(row interface{ Scan(...any) error }) (ResultRow, error) {
	var item ResultRow
	var points, percent sql.NullInt32
	var finished sql.NullTime
	err := row.Scan(&item.AttemptID, &item.UserID, &item.EmployeeName, &item.SubdivisionID,
		&item.CourseID, &item.CourseTitle, &item.ExamID, &item.ExamTitle, &item.Status,
		&item.AttemptNumber, &points, &percent, &item.IsFinal, &item.StartedAt, &finished)
	if err != nil {
		return ResultRow{}, err
	}
	if points.Valid {
		n := int(points.Int32)
		item.ScorePoints = &n
	}
	if percent.Valid {
		n := int(percent.Int32)
		item.ScorePercent = &n
	}
	if finished.Valid {
		item.FinishedAt = &finished.Time
	}
	return item, nil
}
