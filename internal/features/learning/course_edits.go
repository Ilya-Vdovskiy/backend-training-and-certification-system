package learning

import (
	"context"

	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

// RefreshEditedCourse updates unfinished progress against current content.
// The caller holds the course row lock, shared with employee progress writes.
func RefreshEditedCourse(ctx context.Context, tx pool.Tx, organizationID, courseID uuid.UUID) error {
	_, err := tx.Exec(ctx, `
		WITH totals AS (
			SELECT m.id,count(b.id) AS total
			FROM lmsapp.active_course_modules m LEFT JOIN lmsapp.active_lesson_blocks b
				ON b.organization_id=m.organization_id AND b.course_module_id=m.id
			WHERE m.organization_id=$1 AND m.course_id=$2 GROUP BY m.id
		), counts AS (
			SELECT p.id,t.total,count(b.id) AS done
			FROM lmsapp.user_course_progress p JOIN totals t ON t.id=p.module_id
			LEFT JOIN lmsapp.user_course_progress r ON r.organization_id=$1 AND r.user_id=p.user_id AND r.module_id=p.module_id AND r.status='completed'
			LEFT JOIN lmsapp.active_lesson_blocks b ON b.organization_id=$1 AND b.id=r.lesson_block_id
			WHERE p.organization_id=$1 AND p.course_id=$2 AND p.lesson_block_id IS NULL
				AND NOT EXISTS (
					SELECT 1 FROM lmsapp.user_course_progress c
					WHERE c.organization_id=$1 AND c.course_id=$2 AND c.user_id=p.user_id
					AND c.module_id IS NULL AND c.status='completed'
				)
			GROUP BY p.id,t.total
		)
		UPDATE lmsapp.user_course_progress p SET
			status=CASE WHEN c.total>0 AND c.done=c.total THEN 'completed'::lmsapp.progress_status
				WHEN c.done=0 THEN 'not_started'::lmsapp.progress_status ELSE 'in_progress'::lmsapp.progress_status END,
			progress_percent=CASE WHEN c.total>0 AND c.done=c.total THEN 100
				WHEN c.done=0 THEN 0 ELSE greatest(1,least(99,c.done*100/greatest(c.total,1)))::integer END,
			completed_at=CASE WHEN c.total>0 AND c.done=c.total THEN COALESCE(p.completed_at,now()) END
		FROM counts c WHERE p.id=c.id`, organizationID, courseID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		WITH blocks AS (
			SELECT b.id FROM lmsapp.active_lesson_blocks b JOIN lmsapp.active_course_modules m
				ON m.organization_id=b.organization_id AND m.id=b.course_module_id
			WHERE b.organization_id=$1 AND m.course_id=$2
		), exams AS (
			SELECT id FROM lmsapp.exams WHERE organization_id=$1 AND course_id=$2 AND is_active
		), counts AS (
			SELECT p.id,p.status AS old_status,
				(SELECT count(*) FROM blocks)+(SELECT count(*) FROM exams) AS total,
				(SELECT count(*) FROM lmsapp.user_course_progress r JOIN blocks b ON b.id=r.lesson_block_id
					WHERE r.organization_id=$1 AND r.course_id=$2 AND r.user_id=p.user_id AND r.status='completed')
				+(SELECT count(*) FROM exams e WHERE EXISTS(
					SELECT 1 FROM lmsapp.exam_attempts a WHERE a.organization_id=$1 AND a.user_id=p.user_id AND a.exam_id=e.id AND a.status='passed'
				)) AS done
			FROM lmsapp.user_course_progress p
			WHERE p.organization_id=$1 AND p.course_id=$2 AND p.module_id IS NULL AND p.status<>'completed'
		), changed AS (
			UPDATE lmsapp.user_course_progress p SET
				status=CASE WHEN c.total>0 AND c.done=c.total THEN 'completed'::lmsapp.progress_status
					WHEN c.old_status='not_started' AND c.done=0 THEN 'not_started'::lmsapp.progress_status ELSE 'in_progress'::lmsapp.progress_status END,
				progress_percent=CASE WHEN c.total>0 AND c.done=c.total THEN 100
					WHEN c.old_status='not_started' AND c.done=0 THEN 0 ELSE greatest(1,least(99,c.done*100/greatest(c.total,1)))::integer END,
				completed_at=CASE WHEN c.total>0 AND c.done=c.total THEN COALESCE(p.completed_at,now()) END
			FROM counts c WHERE p.id=c.id RETURNING p.user_id,p.status,p.completed_at
		)
		UPDATE lmsapp.course_assignments a SET status='completed',completed_at=c.completed_at
		FROM changed c WHERE a.organization_id=$1 AND a.course_id=$2 AND a.user_id=c.user_id
			AND c.status='completed' AND a.status NOT IN('cancelled','completed')`, organizationID, courseID)
	return err
}
