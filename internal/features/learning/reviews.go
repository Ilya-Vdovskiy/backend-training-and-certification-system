package learning

import (
	"context"
	"encoding/json"
	"net/http"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/resourcescope"
	"github.com/google/uuid"
)

var reviewScope = ` AND EXISTS(SELECT 1 FROM lmsapp.users u WHERE u.organization_id=a.organization_id AND u.id=a.user_id
	AND (($2::uuid[] IS NULL AND u.role<>'super_admin') OR (
		u.role='employee' AND u.subdivision_id=ANY($2::uuid[])
		AND ` + resourcescope.InSubdivision("exam_subdivisions", "exam_id", "a.organization_id", "a.exam_id", "u.subdivision_id") + `
		AND ` + resourcescope.InSubdivision("course_subdivisions", "course_id", "a.organization_id", "a.course_id", "u.subdivision_id") + `
	)))`

func reviewer(w http.ResponseWriter, r *http.Request) (coreauth.Principal, bool) {
	p, ok := adminapi.Principal(r)
	if !ok {
		adminapi.Error(w, 403, "reviewer access required")
	}
	return p, ok
}
func loadReview(ctx context.Context, q queryer, p coreauth.Principal, id uuid.UUID) (Attempt, error) {
	a, err := scanAttempt(q.QueryRow(ctx, `SELECT `+attemptColumns+` FROM lmsapp.exam_attempts a WHERE a.organization_id=$1`+reviewScope+` AND a.id=$3`, p.OrganizationID, p.ScopeIDs(), id))
	if err != nil {
		return a, err
	}
	err = q.QueryRow(ctx, `SELECT concat_ws(' ',last_name,first_name,middle_name) FROM lmsapp.users WHERE organization_id=$1 AND id=$2`, p.OrganizationID, a.UserID).Scan(&a.EmployeeName)
	return a, err
}
func (h *Handler) reviews(w http.ResponseWriter, r *http.Request) {
	p, ok := reviewer(w, r)
	if !ok {
		return
	}
	limit, offset, err := adminapi.Page(r)
	if err != nil {
		respond(w, invalid("invalid pagination"))
		return
	}
	ctx, cancel := h.requestContext(r)
	defer cancel()
	const where = ` FROM lmsapp.exam_attempts a WHERE a.organization_id=$1 AND a.status='pending_review'`
	var total int
	if err = h.db.QueryRow(ctx, `SELECT count(*)`+where+reviewScope, p.OrganizationID, p.ScopeIDs()).Scan(&total); err != nil {
		respond(w, err)
		return
	}
	rows, err := h.db.Query(ctx, `SELECT `+attemptColumns+where+reviewScope+` ORDER BY a.finished_at,a.id LIMIT $3 OFFSET $4`, p.OrganizationID, p.ScopeIDs(), limit, offset)
	if err != nil {
		respond(w, err)
		return
	}
	items := []Attempt{}
	for rows.Next() {
		a, e := scanAttempt(rows)
		if e != nil {
			err = e
			break
		}
		a = publicAttempt(a, true)
		a.Questions = []publicQuestion{}
		a.Answers = []Answer{}
		items = append(items, a)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		respond(w, err)
		return
	}
	for i := range items {
		if err = h.db.QueryRow(ctx, `SELECT concat_ws(' ',last_name,first_name,middle_name) FROM lmsapp.users WHERE organization_id=$1 AND id=$2`, p.OrganizationID, items[i].UserID).Scan(&items[i].EmployeeName); err != nil {
			respond(w, err)
			return
		}
	}
	adminapi.JSON(w, 200, map[string]any{"items": items, "total": total, "limit": limit, "offset": offset})
}
func (h *Handler) review(w http.ResponseWriter, r *http.Request) {
	p, ok := reviewer(w, r)
	if !ok {
		return
	}
	id, ok := idParam(w, r, "id")
	if !ok {
		return
	}
	ctx, cancel := h.requestContext(r)
	defer cancel()
	a, err := loadReview(ctx, h.db, p, id)
	if err != nil {
		respond(w, err)
		return
	}
	adminapi.JSON(w, 200, publicAttempt(a, true))
}

type gradeInput struct {
	Scores []struct {
		QuestionID    uuid.UUID `json:"question_id"`
		PointsAwarded int       `json:"points_awarded"`
	} `json:"scores"`
}

func applyManualGrades(s examSnapshot, answers []Answer, in gradeInput) ([]Answer, int, error) {
	byID := map[uuid.UUID]int{}
	for _, score := range in.Scores {
		if _, ok := byID[score.QuestionID]; ok {
			return nil, 0, invalid("duplicated grade")
		}
		byID[score.QuestionID] = score.PointsAwarded
	}
	out := append([]Answer(nil), answers...)
	total := 0
	freeCount := 0
	for i, q := range s.Questions {
		if i >= len(out) || out[i].QuestionID != q.ID {
			return nil, 0, conflict("submitted answer snapshot is inconsistent")
		}
		if q.Type == "free_text" {
			freeCount++
			points, ok := byID[q.ID]
			if !ok || points < 0 || points > q.Points {
				return nil, 0, invalid("each free text question requires points within its maximum")
			}
			correct := points == q.Points
			out[i].PointsAwarded = &points
			out[i].IsCorrect = &correct
		} else if out[i].PointsAwarded == nil {
			return nil, 0, conflict("choice answer was not graded")
		}
		total += *out[i].PointsAwarded
	}
	if freeCount != len(byID) {
		return nil, 0, invalid("grades may contain only free text questions")
	}
	return out, total, nil
}
func (h *Handler) grade(w http.ResponseWriter, r *http.Request) {
	p, ok := reviewer(w, r)
	if !ok {
		return
	}
	id, ok := idParam(w, r, "id")
	if !ok {
		return
	}
	var input gradeInput
	if !decode(w, r, &input) {
		return
	}
	ctx, cancel := h.requestContext(r)
	defer cancel()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		respond(w, err)
		return
	}
	defer tx.Rollback(ctx)
	a, err := loadReview(ctx, tx, p, id)
	if err != nil {
		respond(w, err)
		return
	}
	employee := coreauth.Principal{UserID: a.UserID, OrganizationID: p.OrganizationID, Role: "employee"}
	if a.CourseID != nil {
		var locked uuid.UUID
		if err = tx.QueryRow(ctx, `SELECT id FROM lmsapp.courses WHERE organization_id=$1 AND id=$2 FOR UPDATE`, p.OrganizationID, a.CourseID).Scan(&locked); err != nil {
			respond(w, err)
			return
		}
	}
	var locked uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT id FROM lmsapp.exams WHERE organization_id=$1 AND id=$2 FOR UPDATE`, p.OrganizationID, a.ExamID).Scan(&locked); err != nil {
		respond(w, err)
		return
	}
	a, err = loadAttempt(ctx, tx, employee, id, true)
	if err != nil {
		respond(w, err)
		return
	}
	if _, err = loadReview(ctx, tx, p, id); err != nil {
		respond(w, err)
		return
	}
	if a.Status != "pending_review" {
		respond(w, conflict("attempt is not awaiting review"))
		return
	}
	if a.MaxPoints <= 0 {
		respond(w, conflict("attempt snapshot is incomplete"))
		return
	}
	answers, points, err := applyManualGrades(a.snapshot, a.Answers, input)
	if err != nil {
		respond(w, err)
		return
	}
	percent := points * 100 / a.MaxPoints
	status := "failed"
	if percent >= a.PassingScorePercent {
		status = "passed"
	}
	encoded, _ := json.Marshal(answers)
	for _, answer := range answers {
		if _, err = tx.Exec(ctx, `UPDATE lmsapp.exam_attempt_answers SET is_correct=$4,points_awarded=$5 WHERE organization_id=$1 AND attempt_id=$2 AND question_id=$3`, p.OrganizationID, a.ID, answer.QuestionID, answer.IsCorrect, answer.PointsAwarded); err != nil {
			respond(w, err)
			return
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE lmsapp.exam_attempts SET status=$3::text::lmsapp.exam_attempt_status,score_points=$4,score_percent=$5,saved_answers=$6,reviewed_at=NOW(),reviewer_id=$7 WHERE organization_id=$1 AND id=$2`, p.OrganizationID, a.ID, status, points, percent, encoded, p.UserID); err != nil {
		respond(w, err)
		return
	}
	if err = afterExamGrade(ctx, tx, employee, a.ExamID, a.CourseID, status); err != nil {
		respond(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		respond(w, err)
		return
	}
	a, err = loadReview(ctx, h.db, p, id)
	if err != nil {
		respond(w, err)
		return
	}
	adminapi.JSON(w, 200, publicAttempt(a, true))
}
