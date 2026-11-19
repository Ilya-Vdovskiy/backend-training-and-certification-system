package exam

import (
	"context"
	"fmt"
	"strings"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/resourcescope"
	"github.com/google/uuid"
)

func (h *Handler) load(ctx context.Context, p coreauth.Principal, id uuid.UUID) (Exam, error) {
	org := p.OrganizationID
	var e Exam
	err := h.db.QueryRow(ctx, `SELECT id,course_id,title,description,passing_score_percent,max_attempts,time_limit_minutes,is_active,shuffle_questions,shuffle_options,created_at,updated_at FROM lmsapp.exams WHERE organization_id=$1 AND id=$2`, org, id).Scan(&e.ID, &e.CourseID, &e.Title, &e.Description, &e.PassingScorePercent, &e.MaxAttempts, &e.TimeLimitMinutes, &e.IsActive, &e.ShuffleQuestions, &e.ShuffleOptions, &e.CreatedAt, &e.UpdatedAt)
	if err != nil {
		return e, err
	}
	e.SubdivisionIDs, err = resourcescope.IDs(ctx, h.db, org, id, "exam_subdivisions", "exam_id")
	if err != nil {
		return e, err
	}
	if !resourcescope.CanRead(p, e.SubdivisionIDs) {
		return e, resourcescope.ErrForbidden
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

func (h *Handler) listRows(ctx context.Context, p coreauth.Principal, courseID *uuid.UUID, limit, offset int, status string) ([]Exam, error) {
	org := p.OrganizationID
	rows, err := h.db.Query(ctx, `SELECT e.id,e.course_id,e.title,e.description,e.passing_score_percent,e.max_attempts,e.time_limit_minutes,e.is_active,e.shuffle_questions,e.shuffle_options,e.created_at,e.updated_at,ARRAY(SELECT s.subdivision_id FROM lmsapp.exam_subdivisions s WHERE s.organization_id=e.organization_id AND s.exam_id=e.id ORDER BY s.subdivision_id) FROM lmsapp.exams e WHERE e.organization_id=$1 AND ($4::uuid IS NULL OR e.course_id=$4) AND ($7='all' OR ($7='active')=e.is_active)`+resourcescope.ReadFilter("exam_subdivisions", "exam_id", "e", 5, 6)+` ORDER BY e.created_at DESC,e.id DESC LIMIT $2 OFFSET $3`, org, limit, offset, courseID, p.Role == "admin", p.ScopeIDs(), status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Exam{}
	for rows.Next() {
		var e Exam
		if err = rows.Scan(&e.ID, &e.CourseID, &e.Title, &e.Description, &e.PassingScorePercent, &e.MaxAttempts, &e.TimeLimitMinutes, &e.IsActive, &e.ShuffleQuestions, &e.ShuffleOptions, &e.CreatedAt, &e.UpdatedAt, &e.SubdivisionIDs); err != nil {
			return nil, err
		}
		items = append(items, e)
	}
	return items, rows.Err()
}

func (h *Handler) save(ctx context.Context, p coreauth.Principal, id uuid.UUID, input Input, create bool) (Exam, error) {
	org := p.OrganizationID
	scopeOmitted := input.SubdivisionIDs == nil
	input.ShuffleOptions = false
	input.Title = strings.TrimSpace(input.Title)
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return Exam{}, err
	}
	defer tx.Rollback(ctx)
	var courseStatus string
	if input.CourseID != nil {
		err = tx.QueryRow(ctx, `SELECT status::text FROM lmsapp.courses WHERE organization_id=$1 AND id=$2 FOR UPDATE`, org, input.CourseID).Scan(&courseStatus)
		if err != nil {
			return Exam{}, err
		}
		if courseStatus == "archived" {
			return Exam{}, fmt.Errorf("course is archived: %w", errConflict)
		}
		courseIDs, e := resourcescope.IDs(ctx, tx, org, *input.CourseID, "course_subdivisions", "course_id")
		if e != nil {
			return Exam{}, e
		}
		if !resourcescope.CanWrite(p, courseIDs) {
			return Exam{}, resourcescope.ErrForbidden
		}
		if len(input.SubdivisionIDs) > 0 && (!resourcescope.Subset(input.SubdivisionIDs, courseIDs) || !resourcescope.Subset(courseIDs, input.SubdivisionIDs)) {
			return Exam{}, fmt.Errorf("exam scope must match course scope: %w", errInvalid)
		}
		input.SubdivisionIDs = courseIDs
		if courseStatus == "published" {
			var used bool
			if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.course_assignments WHERE organization_id=$1 AND course_id=$2) OR EXISTS(SELECT 1 FROM lmsapp.user_course_progress WHERE organization_id=$1 AND course_id=$2)`, org, input.CourseID).Scan(&used); err != nil {
				return Exam{}, err
			}
			if used {
				return Exam{}, fmt.Errorf("published course is assigned: %w", errConflict)
			}
		}
	}
	if create && input.CourseID == nil && input.SubdivisionIDs == nil {
		if p.Role == "admin" {
			input.SubdivisionIDs = append([]uuid.UUID{}, p.ScopeIDs()...)
		} else {
			input.SubdivisionIDs = []uuid.UUID{}
		}
	}
	if !create && input.CourseID == nil && input.SubdivisionIDs == nil {
		input.SubdivisionIDs, err = resourcescope.IDs(ctx, tx, org, id, "exam_subdivisions", "exam_id")
		if err != nil {
			return Exam{}, err
		}
	}
	if err = resourcescope.Validate(ctx, tx, p, input.SubdivisionIDs); err != nil {
		return Exam{}, err
	}
	if create {
		err = tx.QueryRow(ctx, `INSERT INTO lmsapp.exams(organization_id,course_id,title,description,passing_score_percent,max_attempts,time_limit_minutes,shuffle_questions,shuffle_options) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, org, input.CourseID, input.Title, input.Description, input.PassingScorePercent, input.MaxAttempts, input.TimeLimitMinutes, input.ShuffleQuestions, input.ShuffleOptions).Scan(&id)
	} else {
		var currentCourse *uuid.UUID
		err = tx.QueryRow(ctx, `SELECT course_id FROM lmsapp.exams WHERE organization_id=$1 AND id=$2 FOR UPDATE`, org, id).Scan(&currentCourse)
		if err != nil {
			return Exam{}, err
		}
		if err = resourcescope.Check(ctx, tx, p, id, "exam_subdivisions", "exam_id", true); err != nil {
			return Exam{}, err
		}
		if scopeOmitted && input.CourseID == nil {
			input.SubdivisionIDs, err = resourcescope.IDs(ctx, tx, org, id, "exam_subdivisions", "exam_id")
			if err != nil {
				return Exam{}, err
			}
		}
		if err = resourcescope.Validate(ctx, tx, p, input.SubdivisionIDs); err != nil {
			return Exam{}, err
		}
		if !sameCourse(currentCourse, input.CourseID) {
			return Exam{}, fmt.Errorf("exam course cannot be changed: %w", errConflict)
		}
		var attempts bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.exam_attempts WHERE organization_id=$1 AND exam_id=$2) OR EXISTS(SELECT 1 FROM lmsapp.course_assignments WHERE organization_id=$1 AND exam_id=$2 AND status<>'cancelled')`, org, id).Scan(&attempts)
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
	if err = resourcescope.Replace(ctx, tx, org, id, input.SubdivisionIDs, "exam_subdivisions", "exam_id"); err != nil {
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
	return h.load(ctx, p, id)
}

func sameCourse(a, b *uuid.UUID) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}
func (h *Handler) changeActive(ctx context.Context, p coreauth.Principal, id uuid.UUID, active bool) (Exam, error) {
	org := p.OrganizationID
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return Exam{}, err
	}
	defer tx.Rollback(ctx)
	var current bool
	var courseID *uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT course_id FROM lmsapp.exams WHERE organization_id=$1 AND id=$2`, org, id).Scan(&courseID); err != nil {
		return Exam{}, err
	}
	if courseID != nil {
		var locked uuid.UUID
		if err = tx.QueryRow(ctx, `SELECT id FROM lmsapp.courses WHERE organization_id=$1 AND id=$2 FOR UPDATE`, org, courseID).Scan(&locked); err != nil {
			return Exam{}, err
		}
	}
	if err = tx.QueryRow(ctx, `SELECT is_active,course_id FROM lmsapp.exams WHERE organization_id=$1 AND id=$2 FOR UPDATE`, org, id).Scan(&current, &courseID); err != nil {
		return Exam{}, err
	}
	if err = resourcescope.Check(ctx, tx, p, id, "exam_subdivisions", "exam_id", true); err != nil {
		return Exam{}, err
	}
	if current == active {
		return Exam{}, fmt.Errorf("exam already in requested state: %w", errConflict)
	}
	if courseID != nil {
		var status string
		if err = tx.QueryRow(ctx, `SELECT status::text FROM lmsapp.courses WHERE organization_id=$1 AND id=$2 FOR UPDATE`, org, courseID).Scan(&status); err != nil {
			return Exam{}, err
		}
		if active && status == "archived" {
			return Exam{}, fmt.Errorf("course is archived: %w", errConflict)
		}
	}
	if !active {
		var used bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.course_assignments WHERE organization_id=$1 AND (exam_id=$2 OR course_id=$3) AND status IN('assigned','in_progress','overdue')) OR EXISTS(SELECT 1 FROM lmsapp.exam_attempts WHERE organization_id=$1 AND exam_id=$2 AND status IN('in_progress','pending_review'))`, org, id, courseID).Scan(&used); err != nil {
			return Exam{}, err
		}
		if used {
			return Exam{}, fmt.Errorf("exam has active learning assignments: %w", errConflict)
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE lmsapp.exams SET is_active=$3 WHERE organization_id=$1 AND id=$2`, org, id, active); err != nil {
		return Exam{}, err
	}
	// Restoring a previously inactive linked test adds a required course unit.
	// Recompute existing learners rather than leaving completed/100% stale.
	if courseID != nil {
		if _, err = tx.Exec(ctx, `WITH units AS(
   SELECT p.id,p.user_id,p.status::text AS old_status,
   (SELECT count(*) FROM lmsapp.lesson_blocks b JOIN lmsapp.course_modules m ON m.id=b.course_module_id AND m.organization_id=$1 WHERE b.organization_id=$1 AND m.course_id=$2)+(SELECT count(*) FROM lmsapp.exams e WHERE e.organization_id=$1 AND e.course_id=$2 AND e.is_active) AS total,
   (SELECT count(*) FROM lmsapp.user_course_progress done WHERE done.organization_id=$1 AND done.user_id=p.user_id AND done.course_id=$2 AND done.lesson_block_id IS NOT NULL AND done.status='completed')+(SELECT count(*) FROM lmsapp.exams e WHERE e.organization_id=$1 AND e.course_id=$2 AND e.is_active AND EXISTS(SELECT 1 FROM lmsapp.exam_attempts a WHERE a.organization_id=$1 AND a.user_id=p.user_id AND a.exam_id=e.id AND a.status='passed')) AS done
   FROM lmsapp.user_course_progress p WHERE p.organization_id=$1 AND p.course_id=$2 AND p.module_id IS NULL AND p.lesson_block_id IS NULL
  ) UPDATE lmsapp.user_course_progress p SET status=CASE WHEN u.total>0 AND u.done>=u.total THEN 'completed'::lmsapp.progress_status WHEN u.old_status='not_started' AND u.done=0 THEN 'not_started'::lmsapp.progress_status ELSE 'in_progress'::lmsapp.progress_status END,
   progress_percent=CASE WHEN u.total>0 AND u.done>=u.total THEN 100 WHEN u.old_status='not_started' AND u.done=0 THEN 0 ELSE greatest(1,least(99,u.done*100/greatest(u.total,1)))::integer END,
   completed_at=CASE WHEN u.total>0 AND u.done>=u.total THEN COALESCE(p.completed_at,NOW()) END FROM units u WHERE p.id=u.id`, org, courseID); err != nil {
			return Exam{}, err
		}
		if _, err = tx.Exec(ctx, `UPDATE lmsapp.course_assignments a SET status=CASE WHEN p.status='completed' THEN 'completed'::lmsapp.assignment_status ELSE 'in_progress'::lmsapp.assignment_status END,completed_at=p.completed_at FROM lmsapp.user_course_progress p WHERE a.organization_id=$1 AND a.course_id=$2 AND a.user_id=p.user_id AND p.organization_id=a.organization_id AND p.course_id=a.course_id AND p.module_id IS NULL AND p.lesson_block_id IS NULL AND a.status<>'cancelled' AND p.status<>'not_started'`, org, courseID); err != nil {
			return Exam{}, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return Exam{}, err
	}
	return h.load(ctx, p, id)
}
