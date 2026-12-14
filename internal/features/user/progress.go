package user

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/resourcescope"
	core_postgres_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

type ExamResult struct {
	AttemptID    uuid.UUID  `json:"attempt_id"`
	ExamID       uuid.UUID  `json:"exam_id"`
	ExamTitle    string     `json:"exam_title"`
	CourseID     *uuid.UUID `json:"course_id"`
	CourseTitle  *string    `json:"course_title"`
	Status       string     `json:"status"`
	ScorePercent *int       `json:"score_percent"`
	FinishedAt   time.Time  `json:"finished_at"`
}

type CourseProgress struct {
	CourseID         uuid.UUID   `json:"course_id"`
	Title            string      `json:"title"`
	CourseStatus     string      `json:"course_status"`
	ProgressPercent  int         `json:"progress_percent"`
	ProgressStatus   string      `json:"progress_status"`
	LatestExamResult *ExamResult `json:"latest_exam_result"`
}

type ProgressResponse struct {
	UserID            uuid.UUID        `json:"user_id"`
	OrganizationID    uuid.UUID        `json:"organization_id"`
	Courses           []CourseProgress `json:"courses"`
	RecentExamResults []ExamResult     `json:"recent_exam_results"`
	Limit             int              `json:"limit"`
	Offset            int              `json:"offset"`
}

func (h *Handler) Progress(w http.ResponseWriter, r *http.Request) {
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
	limit, offset, err := adminapi.Page(r)
	if err != nil {
		adminapi.Error(w, http.StatusBadRequest, "invalid pagination")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	var existing uuid.UUID
	err = h.pool.QueryRow(ctx, `SELECT id FROM lmsapp.users WHERE id=$1 AND organization_id=$2 AND role<>'super_admin' AND ($3::uuid[] IS NULL OR subdivision_id=ANY($3::uuid[]) AND role IN ('employee','admin'))`, id, p.OrganizationID, p.ScopeIDs()).Scan(&existing)
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		adminapi.Error(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	response := ProgressResponse{UserID: id, OrganizationID: p.OrganizationID, Courses: make([]CourseProgress, 0), RecentExamResults: make([]ExamResult, 0), Limit: limit, Offset: offset}
	rows, err := h.pool.Query(ctx, `WITH target AS (
		SELECT id,subdivision_id FROM lmsapp.users WHERE id=$2 AND organization_id=$1 AND role<>'super_admin'
		AND ($5::uuid[] IS NULL OR subdivision_id=ANY($5::uuid[]) AND role IN ('employee','admin'))
	), course_ids AS (
		SELECT a.course_id FROM lmsapp.course_assignments a JOIN target t ON
			(a.user_id=t.id OR a.subdivision_id=t.subdivision_id OR (a.user_id IS NULL AND a.subdivision_id IS NULL))
			WHERE a.organization_id=$1 AND a.status<>'cancelled'
		UNION
		SELECT p.course_id FROM lmsapp.user_course_progress p JOIN target t ON p.user_id=t.id
			WHERE p.organization_id=$1 AND p.module_id IS NULL AND p.lesson_block_id IS NULL
	)
	SELECT c.id,c.title,c.status::text,COALESCE(pr.progress_percent,0),COALESCE(pr.status::text,'not_started'),
		latest.id,latest.exam_id,latest.exam_title,latest.status,latest.score_percent,latest.finished_at
	FROM course_ids ci JOIN lmsapp.courses c ON c.id=ci.course_id AND c.organization_id=$1
	CROSS JOIN target t
	LEFT JOIN lmsapp.user_course_progress pr ON pr.course_id=c.id AND pr.organization_id=$1 AND pr.user_id=$2 AND pr.module_id IS NULL AND pr.lesson_block_id IS NULL
	LEFT JOIN LATERAL (
		SELECT a.id,a.exam_id,e.title AS exam_title,a.status::text,a.score_percent,a.finished_at
		FROM lmsapp.exam_attempts a JOIN lmsapp.exams e ON e.id=a.exam_id AND e.organization_id=$1
		WHERE a.organization_id=$1 AND a.user_id=$2 AND a.course_id=c.id AND a.status IN ('passed','failed')
		AND ($5::uuid[] IS NULL OR `+resourcescope.InSubdivision("exam_subdivisions", "exam_id", "a.organization_id", "a.exam_id", "t.subdivision_id")+`)
		ORDER BY a.finished_at DESC,a.id DESC LIMIT 1
	) latest ON true
	WHERE ($5::uuid[] IS NULL OR `+resourcescope.InSubdivision("course_subdivisions", "course_id", "c.organization_id", "c.id", "t.subdivision_id")+`)
	ORDER BY c.title,c.id LIMIT $3 OFFSET $4`, p.OrganizationID, id, limit, offset, p.ScopeIDs())
	if err != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	for rows.Next() {
		var course CourseProgress
		var attemptID, examID *uuid.UUID
		var examTitle, examStatus *string
		var score *int
		var finishedAt *time.Time
		if e := rows.Scan(&course.CourseID, &course.Title, &course.CourseStatus, &course.ProgressPercent, &course.ProgressStatus, &attemptID, &examID, &examTitle, &examStatus, &score, &finishedAt); e != nil {
			rows.Close()
			adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
			return
		}
		if attemptID != nil && examID != nil && examTitle != nil && examStatus != nil && finishedAt != nil {
			course.LatestExamResult = &ExamResult{AttemptID: *attemptID, ExamID: *examID, ExamTitle: *examTitle, CourseID: &course.CourseID, CourseTitle: &course.Title, Status: *examStatus, ScorePercent: score, FinishedAt: *finishedAt}
		}
		response.Courses = append(response.Courses, course)
	}
	if rows.Err() != nil {
		rows.Close()
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	rows.Close()
	rows, err = h.pool.Query(ctx, `SELECT a.id,a.exam_id,e.title,a.course_id,c.title,a.status::text,a.score_percent,a.finished_at
		FROM lmsapp.exam_attempts a
		JOIN lmsapp.users u ON u.id=a.user_id AND u.organization_id=a.organization_id
		JOIN lmsapp.exams e ON e.id=a.exam_id AND e.organization_id=$1
		LEFT JOIN lmsapp.courses c ON c.id=a.course_id AND c.organization_id=$1
		WHERE a.organization_id=$1 AND a.user_id=$2 AND a.status IN ('passed','failed') AND u.role<>'super_admin'
		AND ($3::uuid[] IS NULL OR (u.subdivision_id=ANY($3::uuid[]) AND u.role IN ('employee','admin')
			AND `+resourcescope.InSubdivision("exam_subdivisions", "exam_id", "a.organization_id", "a.exam_id", "u.subdivision_id")+`
			AND `+resourcescope.InSubdivision("course_subdivisions", "course_id", "a.organization_id", "a.course_id", "u.subdivision_id")+`))
		ORDER BY a.finished_at DESC,a.id DESC LIMIT 10`, p.OrganizationID, id, p.ScopeIDs())
	if err != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var exam ExamResult
		if e := rows.Scan(&exam.AttemptID, &exam.ExamID, &exam.ExamTitle, &exam.CourseID, &exam.CourseTitle, &exam.Status, &exam.ScorePercent, &exam.FinishedAt); e != nil {
			adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
			return
		}
		response.RecentExamResults = append(response.RecentExamResults, exam)
	}
	if rows.Err() != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	adminapi.JSON(w, http.StatusOK, response)
}
