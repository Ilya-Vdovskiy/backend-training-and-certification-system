package workforce

import (
	"context"
	"errors"
	auth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/maintenance"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"log/slog"
	"time"
)

// Run is safe with multiple application replicas. Transaction advisory locks and
// unique cycle/ordinal keys protect enrollment and assignment creation.
func (h *Handler) Run(ctx context.Context) {
	h.sweep(ctx)
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			h.sweep(ctx)
		}
	}
}
func (h *Handler) sweep(parent context.Context) {
	release, ok := maintenance.Default.Enter()
	if !ok {
		return
	}
	defer release()
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	if e := h.process(ctx, nil); e != nil && parent.Err() == nil {
		slog.Error("workforce scheduler", "error", e)
	}
}
func (h *Handler) process(ctx context.Context, program *uuid.UUID) error {
	tx, e := h.db.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var locked bool
	if e = tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(814593271)`).Scan(&locked); e != nil || !locked {
		return e
	}
	rows, e := tx.Query(ctx, `SELECT p.organization_id,p.id,u.id FROM lmsapp.learning_programs p JOIN lmsapp.users u ON u.organization_id=p.organization_id AND u.role='employee' AND u.status IN('active','training') AND u.archived_at IS NULL JOIN lmsapp.organizations o ON o.id=u.organization_id AND o.is_active AND o.archived_at IS NULL JOIN lmsapp.subdivisions d ON d.id=u.subdivision_id AND d.is_active AND d.archived_at IS NULL LEFT JOIN lmsapp.position_memberships m ON m.user_id=u.id LEFT JOIN LATERAL(SELECT cycle,anchor_at FROM lmsapp.workforce_enrollments WHERE program_id=p.id AND user_id=u.id ORDER BY cycle DESC LIMIT 1)last ON true WHERE p.is_active AND ($1::uuid IS NULL OR p.id=$1) AND (p.subdivision_id IS NULL OR p.subdivision_id=u.subdivision_id) AND (NOT EXISTS(SELECT 1 FROM lmsapp.program_positions WHERE program_id=p.id) OR EXISTS(SELECT 1 FROM lmsapp.program_positions WHERE program_id=p.id AND position_id=m.position_id)) AND (last.cycle IS NULL OR p.recurrence_days IS NOT NULL AND last.anchor_at+make_interval(days=>p.recurrence_days)<=now()) ORDER BY p.id,u.id LIMIT 100`, program)
	if e != nil {
		return e
	}
	type candidate struct{ org, program, user uuid.UUID }
	items := []candidate{}
	for rows.Next() {
		var v candidate
		if e = rows.Scan(&v.org, &v.program, &v.user); e != nil {
			break
		}
		items = append(items, v)
	}
	if e == nil {
		e = rows.Err()
	}
	rows.Close()
	if e != nil {
		return e
	}
	for _, v := range items {
		if _, e = enrollTx(ctx, tx, v.org, v.program, v.user); e != nil && !errors.Is(e, pool.ErrNoRows) {
			return e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	rows, e = h.db.Query(ctx, `SELECT s.id FROM lmsapp.workforce_enrollment_steps s JOIN lmsapp.workforce_enrollments en ON en.id=s.enrollment_id WHERE ($1::uuid IS NULL OR en.program_id=$1) AND en.status='active' AND s.status<>'completed' AND s.available_at<=now() AND s.next_retry_at<=now() ORDER BY s.next_retry_at,s.available_at,s.id LIMIT 200`, program)
	if e != nil {
		return e
	}
	ids := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		if e = rows.Scan(&id); e != nil {
			break
		}
		ids = append(ids, id)
	}
	if e == nil {
		e = rows.Err()
	}
	rows.Close()
	if e != nil {
		return e
	}
	for _, id := range ids {
		if e = h.processStep(ctx, id); e != nil {
			_, _ = h.db.Exec(ctx, `UPDATE lmsapp.workforce_enrollment_steps SET retries=retries+1,last_error='temporary processing failure',next_retry_at=now()+interval '1 minute'*least(60,power(2,least(retries,6))::int) WHERE id=$1 AND status<>'completed'`, id)
			slog.Error("workforce step retry", "step_id", id, "error", e)
		}
	}
	return nil
}
func (h *Handler) processStep(ctx context.Context, id uuid.UUID) error {
	tx, e := h.db.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var org, user, sub, enrollment uuid.UUID
	var course, exam *uuid.UUID
	var available, due time.Time
	var status string
	var eligible bool
	e = tx.QueryRow(ctx, `SELECT s.organization_id,en.user_id,u.subdivision_id,en.id,s.course_id,s.exam_id,s.available_at,s.due_at,s.status,(u.role='employee' AND u.status IN('active','training') AND u.archived_at IS NULL AND o.is_active AND o.archived_at IS NULL AND d.is_active AND d.archived_at IS NULL AND p.is_active AND (p.subdivision_id IS NULL OR p.subdivision_id=u.subdivision_id) AND (NOT EXISTS(SELECT 1 FROM lmsapp.program_positions WHERE program_id=p.id) OR EXISTS(SELECT 1 FROM lmsapp.program_positions pp JOIN lmsapp.position_memberships pm ON pm.position_id=pp.position_id AND pm.user_id=u.id WHERE pp.program_id=p.id))) FROM lmsapp.workforce_enrollment_steps s JOIN lmsapp.workforce_enrollments en ON en.id=s.enrollment_id JOIN lmsapp.users u ON u.id=en.user_id JOIN lmsapp.organizations o ON o.id=u.organization_id JOIN lmsapp.subdivisions d ON d.id=u.subdivision_id JOIN lmsapp.learning_programs p ON p.id=en.program_id WHERE s.id=$1 AND en.status='active' FOR UPDATE OF s`, id).Scan(&org, &user, &sub, &enrollment, &course, &exam, &available, &due, &status, &eligible)
	if e != nil {
		return e
	}
	if status == "completed" {
		return nil
	}
	if eligible {
		e = checkResource(ctx, tx, auth.Principal{OrganizationID: org, Role: "owner"}, &sub, course, exam)
		if errors.Is(e, errInvalid) {
			eligible = false
			e = nil
		}
		if e != nil {
			return e
		}
	}
	if !eligible {
		_, e = tx.Exec(ctx, `UPDATE lmsapp.workforce_enrollment_steps SET status='blocked',last_error='employee, program or content scope is inactive',next_retry_at=now()+interval '5 minutes' WHERE id=$1`, id)
		if e == nil {
			e = tx.Commit(ctx)
		}
		return e
	}
	var assignment uuid.UUID
	e = tx.QueryRow(ctx, `SELECT id FROM lmsapp.course_assignments WHERE organization_id=$1 AND user_id=$2 AND status<>'cancelled' AND (course_id=$3 OR exam_id=$4) ORDER BY assigned_at LIMIT 1 FOR UPDATE`, org, user, course, exam).Scan(&assignment)
	if errors.Is(e, pool.ErrNoRows) {
		e = tx.QueryRow(ctx, `INSERT INTO lmsapp.course_assignments(organization_id,user_id,course_id,exam_id,due_at) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING RETURNING id`, org, user, course, exam, due).Scan(&assignment)
		if errors.Is(e, pool.ErrNoRows) {
			e = tx.QueryRow(ctx, `SELECT id FROM lmsapp.course_assignments WHERE organization_id=$1 AND user_id=$2 AND status<>'cancelled' AND (course_id=$3 OR exam_id=$4) LIMIT 1`, org, user, course, exam).Scan(&assignment)
		}
	}
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE lmsapp.workforce_enrollment_steps SET status='assigned',assignment_id=$2,last_error=NULL,next_retry_at=now()+interval '30 seconds' WHERE id=$1`, id, assignment)
	if e != nil {
		return e
	}
	var complete bool
	e = tx.QueryRow(ctx, `SELECT CASE WHEN $4::uuid IS NOT NULL THEN EXISTS(SELECT 1 FROM lmsapp.exam_attempts a WHERE a.organization_id=$1 AND a.user_id=$2 AND a.exam_id=$4 AND a.status='passed' AND a.started_at>=$5) ELSE EXISTS(SELECT 1 FROM lmsapp.lesson_blocks b JOIN lmsapp.course_modules m ON m.id=b.course_module_id WHERE m.course_id=$3) AND NOT EXISTS(SELECT 1 FROM lmsapp.lesson_blocks b JOIN lmsapp.course_modules m ON m.id=b.course_module_id WHERE m.course_id=$3 AND NOT EXISTS(SELECT 1 FROM lmsapp.workforce_step_material_reads r WHERE r.step_id=$6 AND r.lesson_block_id=b.id)) AND NOT EXISTS(SELECT 1 FROM lmsapp.exams e WHERE e.course_id=$3 AND e.is_active AND (NOT EXISTS(SELECT 1 FROM lmsapp.exam_subdivisions es WHERE es.exam_id=e.id) OR EXISTS(SELECT 1 FROM lmsapp.exam_subdivisions es WHERE es.exam_id=e.id AND es.subdivision_id=$7)) AND NOT EXISTS(SELECT 1 FROM lmsapp.exam_attempts a WHERE a.organization_id=$1 AND a.user_id=$2 AND a.exam_id=e.id AND a.status='passed' AND a.started_at>=$5)) END`, org, user, course, exam, available, id, sub).Scan(&complete)
	if e != nil {
		return e
	}
	if complete {
		_, e = tx.Exec(ctx, `UPDATE lmsapp.workforce_enrollment_steps SET status='completed',completed_at=now() WHERE id=$1`, id)
	} else {
		kind := "due"
		title := "Приближается срок этапа"
		if due.Before(time.Now()) {
			kind = "overdue"
			title = "Просрочен этап программы"
		}
		_, e = tx.Exec(ctx, `INSERT INTO lmsapp.workforce_notifications(organization_id,user_id,enrollment_id,step_id,kind,title,body) SELECT organization_id,$2,enrollment_id,id,$3,$4,title FROM lmsapp.workforce_enrollment_steps WHERE id=$1 AND due_at<=now()+interval '3 days' ON CONFLICT DO NOTHING`, id, user, kind, title)
	}
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE lmsapp.workforce_enrollments en SET status='completed',completed_at=now() WHERE en.id=$1 AND EXISTS(SELECT 1 FROM lmsapp.workforce_enrollment_steps WHERE enrollment_id=en.id) AND NOT EXISTS(SELECT 1 FROM lmsapp.workforce_enrollment_steps WHERE enrollment_id=en.id AND status<>'completed')`, enrollment)
	if e == nil {
		_, e = tx.Exec(ctx, `INSERT INTO lmsapp.workforce_notifications(organization_id,user_id,enrollment_id,kind,title,body) SELECT organization_id,user_id,id,'completed','Программа завершена',title FROM lmsapp.workforce_enrollments WHERE id=$1 AND status='completed' ON CONFLICT DO NOTHING`, enrollment)
	}
	if e == nil {
		e = tx.Commit(ctx)
	}
	return e
}
