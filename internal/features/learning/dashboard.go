package learning

import (
	"errors"
	"net/http"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
)

func (h *Handler) dashboard(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	ctx, cancel := h.requestContext(r)
	defer cancel()
	if err := h.reconcileEmployee(ctx, p); err != nil {
		respond(w, err)
		return
	}

	var assigned, completed, inProgress, exams, passed, overdue, average, unread int
	err := h.db.QueryRow(ctx, accessCTE+` SELECT
 (SELECT count(*)::int FROM visible_courses),
 (SELECT count(*)::int FROM visible_courses c JOIN lmsapp.user_course_progress p ON p.organization_id=$1 AND p.user_id=$2 AND p.course_id=c.id AND p.module_id IS NULL AND p.lesson_block_id IS NULL WHERE p.status='completed'),
 (SELECT count(*)::int FROM visible_courses c JOIN lmsapp.user_course_progress p ON p.organization_id=$1 AND p.user_id=$2 AND p.course_id=c.id AND p.module_id IS NULL AND p.lesson_block_id IS NULL WHERE p.status='in_progress'),
 (SELECT count(*)::int FROM visible_exams),
 (SELECT count(*)::int FROM visible_exams e WHERE EXISTS(SELECT 1 FROM lmsapp.exam_attempts a WHERE a.organization_id=$1 AND a.user_id=$2 AND a.exam_id=e.id AND a.status='passed')),
 (SELECT count(*)::int FROM(SELECT DISTINCT a.course_id,a.exam_id FROM assigned a WHERE a.due_at<NOW() AND (a.course_id IN(SELECT c.id FROM visible_courses c WHERE NOT EXISTS(SELECT 1 FROM lmsapp.user_course_progress p WHERE p.organization_id=$1 AND p.user_id=$2 AND p.course_id=c.id AND p.module_id IS NULL AND p.lesson_block_id IS NULL AND p.status='completed')) OR a.exam_id IN(SELECT e.id FROM visible_exams e WHERE NOT EXISTS(SELECT 1 FROM lmsapp.exam_attempts x WHERE x.organization_id=$1 AND x.user_id=$2 AND x.exam_id=e.id AND x.status='passed'))))due),
 (SELECT COALESCE(round(avg(score_percent)),0)::int FROM lmsapp.exam_attempts WHERE organization_id=$1 AND user_id=$2 AND status IN('passed','failed'))`, p.OrganizationID, p.UserID).Scan(&assigned, &completed, &inProgress, &exams, &passed, &overdue, &average)
	if err != nil {
		respond(w, err)
		return
	}
	if err = h.db.QueryRow(ctx, notificationCTE+` SELECT count(*)::int FROM notification_rows n WHERE NOT EXISTS(SELECT 1 FROM lmsapp.employee_notification_reads r WHERE r.organization_id=$1 AND r.user_id=$2 AND r.notification_id=n.id)`, p.OrganizationID, p.UserID).Scan(&unread); err != nil {
		respond(w, err)
		return
	}
	var continuation *CourseSummary
	c, err := scanCourse(h.db.QueryRow(ctx, accessCTE+courseSummarySelect+` WHERE p.status='in_progress' ORDER BY p.started_at DESC,c.id LIMIT 1`, p.OrganizationID, p.UserID))
	if err == nil {
		continuation = &c
	} else if !errors.Is(err, pool.ErrNoRows) {
		respond(w, err)
		return
	}
	adminapi.JSON(w, 200, map[string]any{"assigned_courses": assigned, "completed_courses": completed, "in_progress_courses": inProgress, "assigned_exams": exams, "passed_exams": passed, "overdue_trainings": overdue, "average_score": average, "unread_notifications": unread, "continue_course": continuation})
}
