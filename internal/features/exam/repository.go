package exam

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

func (h *Handler) load(ctx context.Context, org, id uuid.UUID) (Exam, error) {
	var e Exam
	err := h.db.QueryRow(ctx, `SELECT id,course_id,title,description,passing_score_percent,max_attempts,time_limit_minutes,is_active,shuffle_questions,shuffle_options,created_at,updated_at FROM lmsapp.exams WHERE organization_id=$1 AND id=$2`, org, id).Scan(&e.ID, &e.CourseID, &e.Title, &e.Description, &e.PassingScorePercent, &e.MaxAttempts, &e.TimeLimitMinutes, &e.IsActive, &e.ShuffleQuestions, &e.ShuffleOptions, &e.CreatedAt, &e.UpdatedAt)
	if err != nil {
		return e, err
	}
	e.Questions = []Question{}
	rows, err := h.db.Query(ctx, `SELECT id,type::text,question_text,explanation,position,points FROM lmsapp.questions WHERE organization_id=$1 AND exam_id=$2 ORDER BY position`, org, id)
	if err != nil {
		return e, err
	}
	for rows.Next() {
		var q Question
		if err = rows.Scan(&q.ID, &q.Type, &q.Text, &q.Explanation, &q.Position, &q.Points); err != nil {
			break
		}
		e.Questions = append(e.Questions, q)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return e, err
	}
	for i := range e.Questions {
		e.Questions[i].Options = []Option{}
		os, ex := h.db.Query(ctx, `SELECT id,option_text,position,is_correct FROM lmsapp.question_options WHERE organization_id=$1 AND question_id=$2 ORDER BY position`, org, e.Questions[i].ID)
		if ex != nil {
			return e, ex
		}
		for os.Next() {
			var o Option
			if ex = os.Scan(&o.ID, &o.Text, &o.Position, &o.IsCorrect); ex != nil {
				break
			}
			e.Questions[i].Options = append(e.Questions[i].Options, o)
		}
		if ex == nil {
			ex = os.Err()
		}
		os.Close()
		if ex != nil {
			return e, ex
		}
	}
	return e, nil
}

func (h *Handler) listRows(ctx context.Context, org uuid.UUID, courseID *uuid.UUID, limit, offset int) ([]Exam, error) {
	rows, err := h.db.Query(ctx, `SELECT id,course_id,title,description,passing_score_percent,max_attempts,time_limit_minutes,is_active,shuffle_questions,shuffle_options,created_at,updated_at FROM lmsapp.exams WHERE organization_id=$1 AND ($4::uuid IS NULL OR course_id=$4) ORDER BY created_at DESC,id DESC LIMIT $2 OFFSET $3`, org, limit, offset, courseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Exam{}
	for rows.Next() {
		var e Exam
		if err = rows.Scan(&e.ID, &e.CourseID, &e.Title, &e.Description, &e.PassingScorePercent, &e.MaxAttempts, &e.TimeLimitMinutes, &e.IsActive, &e.ShuffleQuestions, &e.ShuffleOptions, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, e)
	}
	return items, rows.Err()
}

func (h *Handler) save(ctx context.Context, org, id uuid.UUID, input Input, create bool) (Exam, error) {
	input.Title = strings.TrimSpace(input.Title)
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return Exam{}, err
	}
	defer tx.Rollback(ctx)
	var courseStatus string
	err = tx.QueryRow(ctx, `SELECT status::text FROM lmsapp.courses WHERE organization_id=$1 AND id=$2 FOR UPDATE`, org, input.CourseID).Scan(&courseStatus)
	if err != nil {
		return Exam{}, err
	}
	if courseStatus == "archived" {
		return Exam{}, fmt.Errorf("course is archived: %w", errConflict)
	}
	if create && courseStatus == "published" {
		var referenced bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.course_assignments WHERE organization_id=$1 AND course_id=$2) OR EXISTS(SELECT 1 FROM lmsapp.user_course_progress WHERE organization_id=$1 AND course_id=$2)`, org, input.CourseID).Scan(&referenced)
		if err != nil {
			return Exam{}, err
		}
		if referenced {
			return Exam{}, fmt.Errorf("published course is assigned: %w", errConflict)
		}
	}
	if create {
		err = tx.QueryRow(ctx, `INSERT INTO lmsapp.exams(organization_id,course_id,title,description,passing_score_percent,max_attempts,time_limit_minutes,shuffle_questions,shuffle_options) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, org, input.CourseID, input.Title, input.Description, input.PassingScorePercent, input.MaxAttempts, input.TimeLimitMinutes, input.ShuffleQuestions, input.ShuffleOptions).Scan(&id)
	} else {
		var currentCourse uuid.UUID
		err = tx.QueryRow(ctx, `SELECT course_id FROM lmsapp.exams WHERE organization_id=$1 AND id=$2 FOR UPDATE`, org, id).Scan(&currentCourse)
		if err != nil {
			return Exam{}, err
		}
		if currentCourse != input.CourseID {
			return Exam{}, fmt.Errorf("exam course cannot be changed: %w", errConflict)
		}
		var attempts bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.exam_attempts WHERE organization_id=$1 AND exam_id=$2)`, org, id).Scan(&attempts)
		if err != nil {
			return Exam{}, err
		}
		if attempts {
			return Exam{}, fmt.Errorf("exam has attempts and cannot be rewritten: %w", errConflict)
		}
		if courseStatus == "published" {
			var assignments bool
			err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.course_assignments WHERE organization_id=$1 AND course_id=$2) OR EXISTS(SELECT 1 FROM lmsapp.user_course_progress WHERE organization_id=$1 AND course_id=$2)`, org, input.CourseID).Scan(&assignments)
			if err != nil {
				return Exam{}, err
			}
			if assignments {
				return Exam{}, fmt.Errorf("published exam is assigned: %w", errConflict)
			}
		}
		_, err = tx.Exec(ctx, `UPDATE lmsapp.exams SET title=$3,description=$4,passing_score_percent=$5,max_attempts=$6,time_limit_minutes=$7,shuffle_questions=$8,shuffle_options=$9 WHERE organization_id=$1 AND id=$2`, org, id, input.Title, input.Description, input.PassingScorePercent, input.MaxAttempts, input.TimeLimitMinutes, input.ShuffleQuestions, input.ShuffleOptions)
		if err == nil {
			_, err = tx.Exec(ctx, `DELETE FROM lmsapp.questions WHERE organization_id=$1 AND exam_id=$2`, org, id)
		}
	}
	if err != nil {
		return Exam{}, err
	}
	for _, q := range input.Questions {
		var qid uuid.UUID
		err = tx.QueryRow(ctx, `INSERT INTO lmsapp.questions(organization_id,exam_id,type,question_text,explanation,position,points) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING id`, org, id, q.Type, strings.TrimSpace(q.Text), q.Explanation, q.Position, q.Points).Scan(&qid)
		if err != nil {
			return Exam{}, err
		}
		for _, o := range q.Options {
			_, err = tx.Exec(ctx, `INSERT INTO lmsapp.question_options(organization_id,question_id,option_text,position,is_correct) VALUES($1,$2,$3,$4,$5)`, org, qid, strings.TrimSpace(o.Text), o.Position, o.IsCorrect)
			if err != nil {
				return Exam{}, err
			}
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return Exam{}, err
	}
	return h.load(ctx, org, id)
}

func (h *Handler) changeActive(ctx context.Context, org, id uuid.UUID, active bool) (Exam, error) {
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return Exam{}, err
	}
	defer tx.Rollback(ctx)
	var current bool
	var courseID uuid.UUID
	var courseStatus string
	err = tx.QueryRow(ctx, `SELECT e.is_active,e.course_id,c.status::text FROM lmsapp.exams e JOIN lmsapp.courses c ON c.id=e.course_id AND c.organization_id=e.organization_id WHERE e.organization_id=$1 AND e.id=$2 FOR UPDATE OF e,c`, org, id).Scan(&current, &courseID, &courseStatus)
	if err != nil {
		return Exam{}, err
	}
	if active && courseStatus == "archived" {
		return Exam{}, fmt.Errorf("course is archived: %w", errConflict)
	}
	if current == active {
		return Exam{}, fmt.Errorf("exam already in requested state: %w", errConflict)
	}
	if courseStatus == "published" {
		var referenced bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.course_assignments WHERE organization_id=$1 AND course_id=$2) OR EXISTS(SELECT 1 FROM lmsapp.user_course_progress WHERE organization_id=$1 AND course_id=$2) OR EXISTS(SELECT 1 FROM lmsapp.exam_attempts WHERE organization_id=$1 AND exam_id=$3)`, org, courseID, id).Scan(&referenced)
		if err != nil {
			return Exam{}, err
		}
		if referenced {
			return Exam{}, fmt.Errorf("published exam is in use: %w", errConflict)
		}
	}
	_, err = tx.Exec(ctx, `UPDATE lmsapp.exams SET is_active=$3 WHERE organization_id=$1 AND id=$2`, org, id, active)
	if err != nil {
		return Exam{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Exam{}, err
	}
	return h.load(ctx, org, id)
}
