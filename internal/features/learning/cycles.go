package learning

import (
	"context"
	"errors"
	"time"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

// Latest due program evidence is a separate cycle; an earlier pass never
// consumes or fulfils a newly scheduled reattestation. Completed cycles remain
// selected so their attempt budget does not fall back to all-time history.
const examCycleJoin = ` LEFT JOIN LATERAL(
 SELECT s.id,s.enrollment_id,s.available_at,s.due_at,s.course_id
 FROM lmsapp.workforce_enrollment_steps s
 JOIN lmsapp.workforce_enrollments en ON en.id=s.enrollment_id AND en.organization_id=s.organization_id
 JOIN lmsapp.course_assignments ca ON ca.id=s.assignment_id AND ca.organization_id=s.organization_id
 WHERE s.organization_id=$1 AND en.user_id=$2 AND en.status<>'paused'
 AND s.status IN('assigned','completed') AND s.available_at<=NOW() AND ca.status<>'cancelled'
 AND (s.exam_id=e.id OR s.course_id=e.course_id)
 ORDER BY s.available_at DESC,s.id DESC LIMIT 1
 ) cycle ON true `

func (h *Handler) cancelSupersededAttempt(ctx context.Context, tx pool.Tx, p coreauth.Principal, a Attempt) (Attempt, bool, error) {
	var boundary *time.Time
	err := tx.QueryRow(ctx, `SELECT cycle.available_at FROM lmsapp.exams e `+examCycleJoin+` WHERE e.organization_id=$1 AND e.id=$3`, p.OrganizationID, p.UserID, a.ExamID).Scan(&boundary)
	if err != nil {
		return a, false, err
	}
	if boundary != nil && a.StartedAt.Before(*boundary) && a.Status == "in_progress" {
		out, err := cancelAttempt(ctx, tx, p, a)
		return out, true, err
	}
	return a, false, nil
}

func cycleEvidenceCurrent(started time.Time, boundary *time.Time) bool {
	return boundary == nil || !started.Before(*boundary)
}

func (h *Handler) courseCycle(ctx context.Context, q queryer, p coreauth.Principal, course uuid.UUID) (*uuid.UUID, error) {
	var enrollment uuid.UUID
	err := q.QueryRow(ctx, `SELECT en.id FROM lmsapp.workforce_enrollment_steps s JOIN lmsapp.workforce_enrollments en ON en.id=s.enrollment_id AND en.organization_id=s.organization_id JOIN lmsapp.course_assignments a ON a.id=s.assignment_id AND a.organization_id=s.organization_id WHERE s.organization_id=$1 AND en.user_id=$2 AND s.course_id=$3 AND en.status='active' AND s.status='assigned' AND s.available_at<=NOW() AND a.status<>'cancelled' ORDER BY s.available_at DESC,s.id DESC LIMIT 1`, p.OrganizationID, p.UserID, course).Scan(&enrollment)
	if errors.Is(err, pool.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &enrollment, nil
}
