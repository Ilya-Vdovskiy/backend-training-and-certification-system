package exam

import (
	"context"
	"fmt"
	"slices"
	"strings"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/learning"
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
	rows, err := h.db.Query(ctx, `SELECT id,type::text,question_text,explanation,position,points FROM lmsapp.active_questions WHERE organization_id=$1 AND exam_id=$2 ORDER BY position`, org, id)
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
		os, ex := h.db.Query(ctx, `SELECT id,option_text,position,is_correct FROM lmsapp.active_question_options WHERE organization_id=$1 AND question_id=$2 ORDER BY position`, org, e.Questions[i].ID)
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

		_, err = tx.Exec(ctx, `UPDATE lmsapp.exams SET title=$3,description=$4,passing_score_percent=$5,max_attempts=$6,time_limit_minutes=$7,shuffle_questions=$8,shuffle_options=$9 WHERE organization_id=$1 AND id=$2`, org, id, input.Title, input.Description, input.PassingScorePercent, input.MaxAttempts, input.TimeLimitMinutes, input.ShuffleQuestions, input.ShuffleOptions)
	}
	if err != nil {
		return Exam{}, err
	}
	if err = resourcescope.Replace(ctx, tx, org, id, input.SubdivisionIDs, "exam_subdivisions", "exam_id"); err != nil {
		return Exam{}, err
	}
	questions := []uuid.UUID{}
	if err = tx.QueryRow(ctx, `WITH previous AS(
		UPDATE lmsapp.questions SET position=NULL WHERE organization_id=$1 AND exam_id=$2 AND position IS NOT NULL RETURNING id
	) SELECT ARRAY(SELECT id FROM previous)`, org, id).Scan(&questions); err != nil {
		return Exam{}, err
	}
	for _, q := range input.Questions {
		qid := q.ID
		if qid == uuid.Nil {
			err = tx.QueryRow(ctx, `INSERT INTO lmsapp.questions(organization_id,exam_id,type,question_text,explanation,position,points) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING id`, org, id, q.Type, strings.TrimSpace(q.Text), q.Explanation, q.Position, q.Points).Scan(&qid)
		} else if !slices.Contains(questions, qid) {
			return Exam{}, fmt.Errorf("question does not belong to this exam: %w", errInvalid)
		} else {
			_, err = tx.Exec(ctx, `UPDATE lmsapp.questions SET type=$3,question_text=$4,explanation=$5,position=$6,points=$7 WHERE organization_id=$1 AND id=$2`, org, qid, q.Type, strings.TrimSpace(q.Text), q.Explanation, q.Position, q.Points)
		}
		if err != nil {
			return Exam{}, err
		}
		options := []uuid.UUID{}
		if err = tx.QueryRow(ctx, `WITH previous AS(
			UPDATE lmsapp.question_options SET position=NULL WHERE organization_id=$1 AND question_id=$2 AND position IS NOT NULL RETURNING id
		) SELECT ARRAY(SELECT id FROM previous)`, org, qid).Scan(&options); err != nil {
			return Exam{}, err
		}
		for _, o := range q.Options {
			if o.ID == uuid.Nil {
				_, err = tx.Exec(ctx, `INSERT INTO lmsapp.question_options(organization_id,question_id,option_text,position,is_correct) VALUES($1,$2,$3,$4,$5)`, org, qid, strings.TrimSpace(o.Text), o.Position, o.IsCorrect)
			} else if !slices.Contains(options, o.ID) {
				return Exam{}, fmt.Errorf("option does not belong to this question: %w", errInvalid)
			} else {
				_, err = tx.Exec(ctx, `UPDATE lmsapp.question_options SET option_text=$3,position=$4,is_correct=$5 WHERE organization_id=$1 AND id=$2`, org, o.ID, strings.TrimSpace(o.Text), o.Position, o.IsCorrect)
			}
			if err != nil {
				return Exam{}, err
			}
		}
	}
	if !create {
		// In-progress attempt snapshots keep IDs needed by later answer writes.
		// An exam that has never been attempted has no such references.
		if _, err = tx.Exec(ctx, `
			DELETE FROM lmsapp.question_options o USING lmsapp.questions q
			WHERE o.organization_id=$1 AND q.organization_id=o.organization_id AND q.id=o.question_id
				AND q.exam_id=$2 AND o.position IS NULL
				AND NOT EXISTS(SELECT 1 FROM lmsapp.exam_attempts a WHERE a.organization_id=$1 AND a.exam_id=$2)`, org, id); err != nil {
			return Exam{}, err
		}
		if _, err = tx.Exec(ctx, `
			DELETE FROM lmsapp.questions q WHERE q.organization_id=$1 AND q.exam_id=$2 AND q.position IS NULL
				AND NOT EXISTS(SELECT 1 FROM lmsapp.exam_attempts a WHERE a.organization_id=$1 AND a.exam_id=$2)`, org, id); err != nil {
			return Exam{}, err
		}
	}
	if create && input.CourseID != nil && courseStatus == "published" {
		if err = learning.RefreshEditedCourse(ctx, tx, org, *input.CourseID); err != nil {
			return Exam{}, err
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
		if status == "archived" {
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
	if courseID != nil {
		if err = learning.RefreshEditedCourse(ctx, tx, org, *courseID); err != nil {
			return Exam{}, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return Exam{}, err
	}
	return h.load(ctx, p, id)
}
