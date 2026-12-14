package learning

import (
	"context"
	"net/http"
	"time"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

type ExamSummary struct {
	ID                  uuid.UUID  `json:"id"`
	Title               string     `json:"title"`
	Description         *string    `json:"description"`
	CourseID            *uuid.UUID `json:"course_id"`
	CourseTitle         *string    `json:"course_title"`
	QuestionCount       int        `json:"question_count"`
	PassingScorePercent int        `json:"passing_score_percent"`
	MaxAttempts         *int       `json:"max_attempts"`
	TimeLimitMinutes    *int       `json:"time_limit_minutes"`
	AttemptsUsed        int        `json:"attempts_used"`
	RemainingAttempts   *int       `json:"remaining_attempts"`
	BestScore           *int       `json:"best_score"`
	LatestStatus        *string    `json:"latest_status"`
	LatestAttemptID     *uuid.UUID `json:"latest_attempt_id"`
	ActiveAttemptID     *uuid.UUID `json:"active_attempt_id"`
	CanStart            bool       `json:"can_start"`
	LockedReason        *string    `json:"locked_reason"`
	DueAt               *time.Time `json:"due_at"`
	CycleStartedAt      *time.Time `json:"cycle_started_at"`
	ProgramEnrollmentID *uuid.UUID `json:"program_enrollment_id"`
	ProgramStepID       *uuid.UUID `json:"program_step_id"`
}

// Before step IDs were introduced, completion was inferred from timestamps.
// Preserve that evidence only for steps already recorded as completed.
const examCycleEvidence = ` (cycle.id IS NULL OR a.started_at>=cycle.available_at AND (
 a.workforce_step_id=cycle.id OR cycle.status='completed' AND a.workforce_step_id IS NULL
 AND a.status='passed' AND COALESCE(a.reviewed_at,a.finished_at)<=cycle.completed_at
 )) `

const examSummarySelect = `SELECT e.id,e.title,e.description,e.course_id,c.title,(SELECT count(*)::int FROM lmsapp.active_questions q WHERE q.organization_id=$1 AND q.exam_id=e.id),e.passing_score_percent,e.max_attempts,e.time_limit_minutes,
 (SELECT count(*)::int FROM lmsapp.exam_attempts a WHERE a.organization_id=$1 AND a.user_id=$2 AND a.exam_id=e.id AND a.status<>'cancelled' AND ` + examCycleEvidence + `),
 (SELECT max(a.score_percent) FROM lmsapp.exam_attempts a WHERE a.organization_id=$1 AND a.user_id=$2 AND a.exam_id=e.id AND a.status IN('passed','failed') AND ` + examCycleEvidence + `),
 latest.status::text,latest.id,(SELECT a.id FROM lmsapp.exam_attempts a WHERE a.organization_id=$1 AND a.user_id=$2 AND a.exam_id=e.id AND a.status='in_progress' AND ` + examCycleEvidence + ` ORDER BY a.attempt_number DESC LIMIT 1),
 COALESCE(cycle.due_at,(SELECT min(a.due_at) FROM assigned a WHERE a.exam_id=e.id OR a.course_id=e.course_id)),
 CASE WHEN e.course_id IS NULL THEN true
 WHEN cycle.course_id IS NOT NULL THEN EXISTS(SELECT 1 FROM lmsapp.active_lesson_blocks b JOIN lmsapp.active_course_modules m ON m.id=b.course_module_id AND m.organization_id=$1 WHERE b.organization_id=$1 AND m.course_id=e.course_id) AND NOT EXISTS(SELECT 1 FROM lmsapp.active_lesson_blocks b JOIN lmsapp.active_course_modules m ON m.id=b.course_module_id AND m.organization_id=$1 WHERE b.organization_id=$1 AND m.course_id=e.course_id AND NOT EXISTS(SELECT 1 FROM lmsapp.workforce_step_material_reads done WHERE done.organization_id=$1 AND done.step_id=cycle.id AND done.lesson_block_id=b.id AND done.completed_at>=cycle.available_at))
 ELSE EXISTS(SELECT 1 FROM lmsapp.active_lesson_blocks b JOIN lmsapp.active_course_modules m ON m.id=b.course_module_id AND m.organization_id=$1 WHERE b.organization_id=$1 AND m.course_id=e.course_id) AND NOT EXISTS(SELECT 1 FROM lmsapp.active_lesson_blocks b JOIN lmsapp.active_course_modules m ON m.id=b.course_module_id AND m.organization_id=$1 WHERE b.organization_id=$1 AND m.course_id=e.course_id AND NOT EXISTS(SELECT 1 FROM lmsapp.user_course_progress p WHERE p.organization_id=$1 AND p.user_id=$2 AND p.lesson_block_id=b.id AND p.status='completed')) END,
 EXISTS(SELECT 1 FROM lmsapp.exam_attempts a WHERE a.organization_id=$1 AND a.user_id=$2 AND a.exam_id=e.id AND a.status='passed' AND ` + examCycleEvidence + `),cycle.available_at,cycle.enrollment_id,cycle.id
 FROM visible_exams e LEFT JOIN lmsapp.courses c ON c.id=e.course_id AND c.organization_id=$1 ` + examCycleJoin + ` LEFT JOIN LATERAL(SELECT a.id,a.status FROM lmsapp.exam_attempts a WHERE a.organization_id=$1 AND a.user_id=$2 AND a.exam_id=e.id AND ` + examCycleEvidence + ` ORDER BY a.attempt_number DESC LIMIT 1)latest ON true`

func scanExam(row pool.Row) (ExamSummary, error) {
	var e ExamSummary
	var materials, passed bool
	err := row.Scan(&e.ID, &e.Title, &e.Description, &e.CourseID, &e.CourseTitle, &e.QuestionCount, &e.PassingScorePercent, &e.MaxAttempts, &e.TimeLimitMinutes, &e.AttemptsUsed, &e.BestScore, &e.LatestStatus, &e.LatestAttemptID, &e.ActiveAttemptID, &e.DueAt, &materials, &passed, &e.CycleStartedAt, &e.ProgramEnrollmentID, &e.ProgramStepID)
	if err != nil {
		return e, err
	}
	if e.MaxAttempts != nil {
		n := *e.MaxAttempts - e.AttemptsUsed
		if n < 0 {
			n = 0
		}
		e.RemainingAttempts = &n
	}
	reason := ""
	switch {
	case e.QuestionCount == 0:
		reason = "В тесте пока нет вопросов"
	case !materials:
		reason = "Сначала изучите все материалы курса"
	case e.LatestStatus != nil && *e.LatestStatus == "pending_review":
		reason = "Ответ ожидает проверки руководителем"
	case passed:
		reason = "Тест уже успешно пройден"
	case e.RemainingAttempts != nil && *e.RemainingAttempts == 0 && e.ActiveAttemptID == nil:
		reason = "Попытки закончились"
	}
	e.CanStart = reason == ""
	if reason != "" {
		e.LockedReason = &reason
	}
	return e, nil
}
func (h *Handler) loadExam(ctx context.Context, q queryer, p coreauth.Principal, id uuid.UUID) (ExamSummary, error) {
	return scanExam(q.QueryRow(ctx, accessCTE+examSummarySelect+` WHERE e.id=$3`, p.OrganizationID, p.UserID, id))
}
func (h *Handler) exam(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := idParam(w, r, "id")
	if !ok {
		return
	}
	ctx, cancel := h.requestContext(r)
	defer cancel()
	e, err := h.loadExam(ctx, h.db, p, id)
	if err != nil {
		respond(w, err)
		return
	}
	adminapi.JSON(w, 200, e)
}
func (h *Handler) exams(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	page, err := pagination(r)
	if err != nil {
		respond(w, err)
		return
	}
	query, err := search(r)
	if err != nil {
		respond(w, err)
		return
	}
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "all"
	}
	if status != "all" && status != "available" && status != "in_progress" && status != "passed" && status != "failed" && status != "pending_review" {
		respond(w, invalid("invalid exam status"))
		return
	}
	var courseID *uuid.UUID
	if raw := r.URL.Query().Get("course_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			respond(w, invalid("invalid course_id"))
			return
		}
		courseID = &id
	}
	ctx, cancel := h.requestContext(r)
	defer cancel()
	if err := h.reconcileEmployee(ctx, p); err != nil {
		respond(w, err)
		return
	}

	const filter = ` WHERE ($3='' OR strpos(lower(title||' '||COALESCE(description,'')),lower($3))>0) AND ($4::uuid IS NULL OR course_id=$4)
 AND ($5='all' OR $5=latest_status OR $5='available' AND question_count>0 AND materials AND NOT passed AND latest_status IS DISTINCT FROM 'pending_review' AND (max_attempts IS NULL OR attempts_used<max_attempts OR active_attempt_id IS NOT NULL))`
	stats := accessCTE + `, exam_stats(id,title,description,course_id,course_title,question_count,passing_score,max_attempts,time_limit_minutes,attempts_used,best_score,latest_status,latest_attempt_id,active_attempt_id,due_at,materials,passed,cycle_started_at,program_enrollment_id,program_step_id) AS (` + examSummarySelect + `)`
	var total int
	if err = h.db.QueryRow(ctx, stats+` SELECT count(*) FROM exam_stats`+filter, p.OrganizationID, p.UserID, query, courseID, status).Scan(&total); err != nil {
		respond(w, err)
		return
	}
	rows, err := h.db.Query(ctx, stats+` SELECT * FROM exam_stats`+filter+` ORDER BY title,id LIMIT $6 OFFSET $7`, p.OrganizationID, p.UserID, query, courseID, status, page.Size, page.Offset)
	if err != nil {
		respond(w, err)
		return
	}
	defer rows.Close()
	items := []ExamSummary{}
	for rows.Next() {
		e, err := scanExam(rows)
		if err != nil {
			respond(w, err)
			return
		}
		items = append(items, e)
	}
	if err = rows.Err(); err != nil {
		respond(w, err)
		return
	}
	listJSON(w, items, total, page)
}
