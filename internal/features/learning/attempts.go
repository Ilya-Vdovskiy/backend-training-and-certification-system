package learning

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"time"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/maintenance"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

type optionSnapshot struct {
	ID       uuid.UUID `json:"id"`
	Text     string    `json:"option_text"`
	Position int       `json:"position"`
	Correct  bool      `json:"is_correct"`
}
type questionSnapshot struct {
	ID          uuid.UUID        `json:"id"`
	Type        string           `json:"type"`
	Text        string           `json:"question_text"`
	Position    int              `json:"position"`
	Points      int              `json:"points"`
	Explanation *string          `json:"explanation"`
	Options     []optionSnapshot `json:"options"`
}
type examSnapshot struct {
	Title               string             `json:"title"`
	CourseTitle         *string            `json:"course_title,omitempty"`
	PassingScorePercent int                `json:"passing_score_percent"`
	MaxPoints           int                `json:"max_points"`
	Questions           []questionSnapshot `json:"questions"`
}
type Answer struct {
	QuestionID        uuid.UUID   `json:"question_id"`
	SelectedOptionIDs []uuid.UUID `json:"selected_option_ids"`
	TextAnswer        string      `json:"text_answer"`
	IsCorrect         *bool       `json:"is_correct,omitempty"`
	PointsAwarded     *int        `json:"points_awarded,omitempty"`
}
type publicOption struct {
	ID       uuid.UUID `json:"id"`
	Text     string    `json:"option_text"`
	Position int       `json:"position"`
	Correct  *bool     `json:"is_correct,omitempty"`
}
type publicQuestion struct {
	ID          uuid.UUID      `json:"id"`
	Type        string         `json:"type"`
	Text        string         `json:"question_text"`
	Position    int            `json:"position"`
	Points      int            `json:"points"`
	Explanation *string        `json:"explanation,omitempty"`
	Options     []publicOption `json:"options"`
}
type Attempt struct {
	WorkforceStepID     *uuid.UUID       `json:"workforce_step_id"`
	ProgramEnrollmentID *uuid.UUID       `json:"program_enrollment_id"`
	CycleAttemptNumber  *int             `json:"cycle_attempt_number"`
	CourseTitle         *string          `json:"course_title"`
	ID                  uuid.UUID        `json:"id"`
	ExamID              uuid.UUID        `json:"exam_id"`
	CourseID            *uuid.UUID       `json:"course_id"`
	Title               string           `json:"title"`
	Status              string           `json:"status"`
	AttemptNumber       int              `json:"attempt_number"`
	StartedAt           time.Time        `json:"started_at"`
	DeadlineAt          *time.Time       `json:"deadline_at"`
	ServerTime          time.Time        `json:"server_time"`
	FinishedAt          *time.Time       `json:"finished_at"`
	ScorePoints         *int             `json:"score_points"`
	ScorePercent        *int             `json:"score_percent"`
	PassingScorePercent int              `json:"passing_score_percent"`
	MaxPoints           int              `json:"max_points"`
	Answers             []Answer         `json:"answers"`
	Questions           []publicQuestion `json:"questions"`
	ReviewedAt          *time.Time       `json:"reviewed_at"`
	ReviewerID          *uuid.UUID       `json:"reviewer_id"`
	TimedOut            bool             `json:"timed_out"`
	UserID              uuid.UUID        `json:"user_id"`
	EmployeeName        string           `json:"employee_name,omitempty"`
	ExamTitle           string           `json:"exam_title"`
	SubmittedAt         *time.Time       `json:"submitted_at"`
	snapshot            examSnapshot
}

const attemptColumns = `a.id,a.exam_id,a.course_id,a.status::text,a.attempt_number,a.started_at,a.deadline_at,a.finished_at,a.score_points,a.score_percent,a.snapshot,a.saved_answers,a.reviewed_at,a.reviewer_id,a.user_id,COALESCE(a.snapshot->>'course_title',(SELECT c.title FROM lmsapp.courses c WHERE c.organization_id=a.organization_id AND c.id=a.course_id)),a.workforce_step_id,a.cycle_attempt_number,(SELECT enrollment_id FROM lmsapp.workforce_enrollment_steps s WHERE s.id=a.workforce_step_id AND s.organization_id=a.organization_id)`

func scanAttempt(row pool.Row) (Attempt, error) {
	var a Attempt
	var snapshot, answers []byte
	err := row.Scan(&a.ID, &a.ExamID, &a.CourseID, &a.Status, &a.AttemptNumber, &a.StartedAt, &a.DeadlineAt, &a.FinishedAt, &a.ScorePoints, &a.ScorePercent, &snapshot, &answers, &a.ReviewedAt, &a.ReviewerID, &a.UserID, &a.CourseTitle, &a.WorkforceStepID, &a.CycleAttemptNumber, &a.ProgramEnrollmentID)
	if err != nil {
		return a, err
	}
	if err = json.Unmarshal(snapshot, &a.snapshot); err != nil {
		return a, err
	}
	if err = json.Unmarshal(answers, &a.Answers); err != nil {
		return a, err
	}
	if a.Answers == nil {
		a.Answers = []Answer{}
	}
	a.Title = a.snapshot.Title
	a.ExamTitle = a.Title
	a.PassingScorePercent = a.snapshot.PassingScorePercent
	a.MaxPoints = a.snapshot.MaxPoints
	a.SubmittedAt = a.FinishedAt
	a.ServerTime = time.Now().UTC()
	a.TimedOut = a.DeadlineAt != nil && a.FinishedAt != nil && !a.FinishedAt.Before(*a.DeadlineAt)
	return a, nil
}
func publicAttempt(a Attempt, reviewer bool) Attempt {
	show := reviewer || a.Status == "passed" || a.Status == "failed"
	if a.Status == "cancelled" && !reviewer {
		a.Questions = []publicQuestion{}
		a.Answers = []Answer{}
		a.ScorePoints = nil
		a.ScorePercent = nil
		return a
	}
	a.Questions = []publicQuestion{}
	for _, q := range a.snapshot.Questions {
		out := publicQuestion{ID: q.ID, Type: q.Type, Text: q.Text, Position: q.Position, Points: q.Points, Options: []publicOption{}}
		if show {
			out.Explanation = q.Explanation
		}
		for _, o := range q.Options {
			opt := publicOption{ID: o.ID, Text: o.Text, Position: o.Position}
			if show {
				v := o.Correct
				opt.Correct = &v
			}
			out.Options = append(out.Options, opt)
		}
		a.Questions = append(a.Questions, out)
	}
	if !show {
		a.ScorePoints = nil
		a.ScorePercent = nil
		for i := range a.Answers {
			a.Answers[i].IsCorrect = nil
			a.Answers[i].PointsAwarded = nil
		}
	}
	return a
}
func loadAttempt(ctx context.Context, q queryer, p coreauth.Principal, id uuid.UUID, lock bool) (Attempt, error) {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	return scanAttempt(q.QueryRow(ctx, `SELECT `+attemptColumns+` FROM lmsapp.exam_attempts a WHERE a.organization_id=$1 AND a.user_id=$2 AND a.id=$3`+suffix, p.OrganizationID, p.UserID, id))
}
func buildSnapshot(ctx context.Context, q queryer, org, exam uuid.UUID, title string, passing int, shuffle bool) (examSnapshot, error) {
	s := examSnapshot{Title: title, PassingScorePercent: passing, Questions: []questionSnapshot{}}
	rows, err := q.Query(ctx, `SELECT id,type::text,question_text,position,points,explanation FROM lmsapp.active_questions WHERE organization_id=$1 AND exam_id=$2 ORDER BY position,id`, org, exam)
	if err != nil {
		return s, err
	}
	index := map[uuid.UUID]int{}
	for rows.Next() {
		var item questionSnapshot
		if err = rows.Scan(&item.ID, &item.Type, &item.Text, &item.Position, &item.Points, &item.Explanation); err != nil {
			break
		}
		item.Options = []optionSnapshot{}
		index[item.ID] = len(s.Questions)
		s.Questions = append(s.Questions, item)
		s.MaxPoints += item.Points
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return s, err
	}
	if len(s.Questions) == 0 || s.MaxPoints <= 0 {
		return s, conflict("test has no questions")
	}
	opts, err := q.Query(ctx, `SELECT o.question_id,o.id,o.option_text,o.position,o.is_correct FROM lmsapp.active_question_options o JOIN lmsapp.active_questions q ON q.id=o.question_id AND q.organization_id=o.organization_id WHERE o.organization_id=$1 AND q.exam_id=$2 ORDER BY o.position,o.id`, org, exam)
	if err != nil {
		return s, err
	}
	for opts.Next() {
		var qid uuid.UUID
		var opt optionSnapshot
		if err = opts.Scan(&qid, &opt.ID, &opt.Text, &opt.Position, &opt.Correct); err != nil {
			break
		}
		i, ok := index[qid]
		if ok {
			s.Questions[i].Options = append(s.Questions[i].Options, opt)
		}
	}
	if err == nil {
		err = opts.Err()
	}
	opts.Close()
	if err != nil {
		return s, err
	}
	if shuffle {
		for i := len(s.Questions) - 1; i > 0; i-- {
			n, e := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
			if e != nil {
				return s, e
			}
			j := int(n.Int64())
			s.Questions[i], s.Questions[j] = s.Questions[j], s.Questions[i]
		}
	}
	for i := range s.Questions {
		s.Questions[i].Position = i + 1
	}
	return s, nil
}
func (h *Handler) startAttempt(w http.ResponseWriter, r *http.Request) {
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
	tx, err := h.db.Begin(ctx)
	if err != nil {
		respond(w, err)
		return
	}
	defer tx.Rollback(ctx)
	// Keep the same lock order as admin exam edits and course progress.
	var course *uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT course_id FROM lmsapp.exams WHERE organization_id=$1 AND id=$2`, p.OrganizationID, id).Scan(&course); err != nil {
		respond(w, err)
		return
	}
	var courseTitle *string
	if course != nil {
		if err = tx.QueryRow(ctx, `SELECT title FROM lmsapp.courses WHERE organization_id=$1 AND id=$2 FOR UPDATE`, p.OrganizationID, course).Scan(&courseTitle); err != nil {
			respond(w, err)
			return
		}
	}
	var title string
	var passing int
	var shuffle bool
	var minutes *int
	if err = tx.QueryRow(ctx, `SELECT title,passing_score_percent,shuffle_questions,time_limit_minutes FROM lmsapp.exams WHERE organization_id=$1 AND id=$2 FOR UPDATE`, p.OrganizationID, id).Scan(&title, &passing, &shuffle, &minutes); err != nil {
		respond(w, err)
		return
	}
	if err = checkExam(ctx, tx, p, id); err != nil {
		respond(w, err)
		return
	}
	var activeID uuid.UUID
	err = tx.QueryRow(ctx, `SELECT id FROM lmsapp.exam_attempts WHERE organization_id=$1 AND user_id=$2 AND exam_id=$3 AND status='in_progress' ORDER BY attempt_number DESC LIMIT 1`, p.OrganizationID, p.UserID, id).Scan(&activeID)
	if err == nil {
		a, e := loadAttempt(ctx, tx, p, activeID, true)
		if e != nil {
			respond(w, e)
			return
		}
		var superseded bool
		a, superseded, e = h.cancelSupersededAttempt(ctx, tx, p, a)
		if e != nil {
			respond(w, e)
			return
		}
		if !superseded {
			if isExpired(a, time.Now()) {
				a, e = finalizeAttempt(ctx, tx, p, a, true)
				if e != nil {
					respond(w, e)
					return
				}
			}
			if e = tx.Commit(ctx); e != nil {
				respond(w, e)
				return
			}
			adminapi.JSON(w, 200, publicAttempt(a, false))
			return
		}
		err = pool.ErrNoRows
	}
	if !errors.Is(err, pool.ErrNoRows) {
		respond(w, err)
		return
	}
	summary, err := h.loadExam(ctx, tx, p, id)
	if err != nil {
		respond(w, err)
		return
	}
	if !summary.CanStart {
		reason := "test cannot be started"
		if summary.LockedReason != nil {
			reason = *summary.LockedReason
		}
		respond(w, conflict(reason))
		return
	}
	snapshot, err := buildSnapshot(ctx, tx, p.OrganizationID, id, title, passing, shuffle)
	if err != nil {
		respond(w, err)
		return
	}
	snapshot.CourseTitle = courseTitle
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		respond(w, err)
		return
	}
	var deadline *time.Time
	if minutes != nil {
		value := time.Now().UTC().Add(time.Duration(*minutes) * time.Minute)
		deadline = &value
	}
	a, err := scanAttempt(tx.QueryRow(ctx, `INSERT INTO lmsapp.exam_attempts AS a(organization_id,user_id,exam_id,course_id,attempt_number,snapshot,deadline_at,workforce_step_id,cycle_attempt_number) SELECT $1,$2,$3,$4,COALESCE(max(attempt_number),0)+1,$5,$6,$7,$8 FROM lmsapp.exam_attempts WHERE organization_id=$1 AND user_id=$2 AND exam_id=$3 RETURNING `+attemptColumns, p.OrganizationID, p.UserID, id, course, encoded, deadline, summary.ProgramStepID, summary.AttemptsUsed+1))
	if err != nil {
		respond(w, err)
		return
	}
	if _, err = tx.Exec(ctx, `INSERT INTO lmsapp.activity_events(organization_id,user_id,course_id,exam_id,type) VALUES($1,$2,$3,$4,'exam_started')`, p.OrganizationID, p.UserID, course, id); err != nil {
		respond(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		respond(w, err)
		return
	}
	adminapi.JSON(w, 201, publicAttempt(a, false))
}
func isExpired(a Attempt, now time.Time) bool {
	return a.Status == "in_progress" && a.DeadlineAt != nil && !now.Before(*a.DeadlineAt)
}
func (h *Handler) attempt(w http.ResponseWriter, r *http.Request) {
	release, ok := maintenance.Default.Enter()
	if !ok {
		w.Header().Set("Retry-After", "30")
		adminapi.Error(w, http.StatusServiceUnavailable, "maintenance in progress; retry shortly")
		return
	}
	defer release()
	h.attemptAction(w, r, "get")
}
func (h *Handler) saveAnswers(w http.ResponseWriter, r *http.Request) { h.attemptAction(w, r, "save") }
func (h *Handler) submitAttempt(w http.ResponseWriter, r *http.Request) {
	h.attemptAction(w, r, "submit")
}
func (h *Handler) attemptAction(w http.ResponseWriter, r *http.Request, action string) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := idParam(w, r, "id")
	if !ok {
		return
	}
	var input struct {
		Answers []Answer `json:"answers"`
	}
	if action == "save" && !decode(w, r, &input) {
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
	// Lock parents first, then the attempt, to serialize submit, timer expiry and review.
	a, err := loadAttempt(ctx, tx, p, id, false)
	if err != nil {
		respond(w, err)
		return
	}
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
	a, err = loadAttempt(ctx, tx, p, id, true)
	if err != nil {
		respond(w, err)
		return
	}
	revoked := false
	if a.Status == "in_progress" {
		if err = checkExam(ctx, tx, p, a.ExamID); errors.Is(err, pool.ErrNoRows) {
			a, err = cancelAttempt(ctx, tx, p, a)
			revoked = true
		} else if err != nil {
			respond(w, err)
			return
		}
		if err != nil {
			respond(w, err)
			return
		}
		if !revoked {
			a, revoked, err = h.cancelSupersededAttempt(ctx, tx, p, a)
			if err != nil {
				respond(w, err)
				return
			}
		}
		if !revoked && isExpired(a, time.Now()) {
			a, err = finalizeAttempt(ctx, tx, p, a, true)
			if err != nil {
				respond(w, err)
				return
			}
		} else if !revoked && action == "save" {
			if err = validateAnswers(a.snapshot, input.Answers); err != nil {
				respond(w, err)
				return
			}
			a.Answers = cleanAnswers(input.Answers)
			encoded, _ := json.Marshal(a.Answers)
			if _, err = tx.Exec(ctx, `UPDATE lmsapp.exam_attempts SET saved_answers=$4 WHERE organization_id=$1 AND user_id=$2 AND id=$3`, p.OrganizationID, p.UserID, a.ID, encoded); err != nil {
				respond(w, err)
				return
			}
		} else if !revoked && action == "submit" {
			a, err = finalizeAttempt(ctx, tx, p, a, false)
			if err != nil {
				respond(w, err)
				return
			}
		}
	} else if action != "get" {
		respond(w, conflict("attempt already submitted"))
		return
	}
	if err = tx.Commit(ctx); err != nil {
		respond(w, err)
		return
	}
	if revoked && action != "get" {
		respond(w, conflict("assignment no longer grants access; attempt cancelled"))
		return
	}
	a.ServerTime = time.Now().UTC()
	adminapi.JSON(w, 200, publicAttempt(a, false))
}
func cleanAnswers(input []Answer) []Answer {
	out := make([]Answer, 0, len(input))
	for _, a := range input {
		a.IsCorrect = nil
		a.PointsAwarded = nil
		if a.SelectedOptionIDs == nil {
			a.SelectedOptionIDs = []uuid.UUID{}
		}
		out = append(out, a)
	}
	return out
}
func validateAnswers(s examSnapshot, answers []Answer) error {
	questions := map[uuid.UUID]questionSnapshot{}
	for _, q := range s.Questions {
		questions[q.ID] = q
	}
	seen := map[uuid.UUID]bool{}
	for _, a := range answers {
		q, ok := questions[a.QuestionID]
		if !ok || seen[a.QuestionID] || a.IsCorrect != nil || a.PointsAwarded != nil {
			return invalid("unknown or duplicated question or grading fields")
		}
		seen[a.QuestionID] = true
		if len([]rune(a.TextAnswer)) > 10000 {
			return invalid("answer exceeds 10000 characters")
		}
		if q.Type == "free_text" {
			if len(a.SelectedOptionIDs) > 0 {
				return invalid("free text cannot select options")
			}
			continue
		}
		if a.TextAnswer != "" || q.Type == "single_choice" && len(a.SelectedOptionIDs) > 1 {
			return invalid("invalid choice answer")
		}
		allowed := map[uuid.UUID]bool{}
		for _, o := range q.Options {
			allowed[o.ID] = true
		}
		selected := map[uuid.UUID]bool{}
		for _, id := range a.SelectedOptionIDs {
			if !allowed[id] || selected[id] {
				return invalid("option does not belong to this question")
			}
			selected[id] = true
		}
	}
	return nil
}
func gradeChoices(s examSnapshot, answers []Answer) ([]Answer, int, bool) {
	byID := map[uuid.UUID]Answer{}
	for _, a := range answers {
		byID[a.QuestionID] = a
	}
	out := make([]Answer, 0, len(s.Questions))
	score := 0
	manual := false
	for _, q := range s.Questions {
		a := byID[q.ID]
		a.QuestionID = q.ID
		if a.SelectedOptionIDs == nil {
			a.SelectedOptionIDs = []uuid.UUID{}
		}
		if q.Type == "free_text" {
			manual = true
			a.IsCorrect = nil
			a.PointsAwarded = nil
		} else {
			selected := map[uuid.UUID]bool{}
			for _, id := range a.SelectedOptionIDs {
				selected[id] = true
			}
			correct := len(selected) > 0
			for _, o := range q.Options {
				if selected[o.ID] != o.Correct {
					correct = false
				}
			}
			points := 0
			if correct {
				points = q.Points
			}
			a.IsCorrect = &correct
			a.PointsAwarded = &points
			score += points
		}
		out = append(out, a)
	}
	return out, score, manual
}
func finalizeAttempt(ctx context.Context, tx pool.Tx, p coreauth.Principal, a Attempt, expired bool) (Attempt, error) {
	if a.Status != "in_progress" {
		return a, conflict("attempt already submitted")
	}
	if len(a.snapshot.Questions) == 0 || a.snapshot.MaxPoints <= 0 {
		return a, conflict("legacy attempt has no immutable question snapshot")
	}
	if err := validateAnswers(a.snapshot, a.Answers); err != nil {
		return a, err
	}
	now := time.Now().UTC()
	if a.DeadlineAt != nil && !now.Before(*a.DeadlineAt) {
		expired = true
	}
	answers, score, manual := gradeChoices(a.snapshot, a.Answers)
	percent := score * 100 / a.snapshot.MaxPoints
	status := "failed"
	if percent >= a.snapshot.PassingScorePercent {
		status = "passed"
	}
	if manual {
		status = "pending_review"
	}
	finished := now
	if expired && a.DeadlineAt != nil {
		finished = *a.DeadlineAt
	}
	for _, answer := range answers {
		var answerID uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO lmsapp.exam_attempt_answers(organization_id,attempt_id,exam_id,question_id,answer_text,is_correct,points_awarded) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING id`, p.OrganizationID, a.ID, a.ExamID, answer.QuestionID, answer.TextAnswer, answer.IsCorrect, answer.PointsAwarded).Scan(&answerID); err != nil {
			return a, err
		}
		for _, opt := range answer.SelectedOptionIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO lmsapp.exam_attempt_answer_options(organization_id,answer_id,question_id,option_id) VALUES($1,$2,$3,$4)`, p.OrganizationID, answerID, answer.QuestionID, opt); err != nil {
				return a, err
			}
		}
	}
	encoded, _ := json.Marshal(answers)
	var pointsArg, percentArg any = score, percent
	var reviewed any = now
	if manual {
		pointsArg = nil
		percentArg = nil
		reviewed = nil
	}
	if _, err := tx.Exec(ctx, `UPDATE lmsapp.exam_attempts SET status=$4::text::lmsapp.exam_attempt_status,finished_at=$5,score_points=$6,score_percent=$7,is_final=true,saved_answers=$8,reviewed_at=$9 WHERE organization_id=$1 AND user_id=$2 AND id=$3`, p.OrganizationID, p.UserID, a.ID, status, finished, pointsArg, percentArg, encoded, reviewed); err != nil {
		return a, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO lmsapp.activity_events(organization_id,user_id,course_id,exam_id,type,payload) VALUES($1,$2,$3,$4,'exam_completed',jsonb_build_object('attempt_id',$5::text,'status',$6::text))`, p.OrganizationID, p.UserID, a.CourseID, a.ExamID, a.ID.String(), status); err != nil {
		return a, err
	}
	if !manual {
		if err := afterExamGrade(ctx, tx, p, a.ExamID, a.CourseID, status); err != nil {
			return a, err
		}
	}
	return loadAttempt(ctx, tx, p, a.ID, false)
}
func afterExamGrade(ctx context.Context, tx pool.Tx, p coreauth.Principal, exam uuid.UUID, course *uuid.UUID, status string) error {
	if status == "passed" {
		if _, err := tx.Exec(ctx, `UPDATE lmsapp.course_assignments SET status='completed',started_at=COALESCE(started_at,NOW()),completed_at=COALESCE(completed_at,NOW()) WHERE organization_id=$1 AND user_id=$2 AND exam_id=$3 AND status<>'cancelled'`, p.OrganizationID, p.UserID, exam); err != nil {
			return err
		}
	}
	if course != nil {
		return refreshCourseProgress(ctx, tx, p, *course)
	}
	return nil
}
