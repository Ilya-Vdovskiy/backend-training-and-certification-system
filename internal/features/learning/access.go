package learning

import (
	"context"
	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/google/uuid"
)

// Assignment targets are expanded for this employee, then deduplicated before
// learning resources are selected. Department and organization targets never
// grant access to content private to a different department.
const accessCTE = `WITH me AS (
 SELECT u.id,u.subdivision_id FROM lmsapp.users u JOIN lmsapp.organizations o ON o.id=u.organization_id
 JOIN lmsapp.subdivisions s ON s.id=u.subdivision_id AND s.organization_id=u.organization_id
 WHERE u.organization_id=$1 AND u.id=$2 AND u.role='employee' AND u.status IN('active','training') AND u.archived_at IS NULL AND o.is_active AND o.archived_at IS NULL AND s.is_active AND s.archived_at IS NULL
), assigned AS (
 SELECT a.* FROM lmsapp.course_assignments a JOIN me ON a.user_id=me.id OR a.subdivision_id=me.subdivision_id OR a.user_id IS NULL AND a.subdivision_id IS NULL
 WHERE a.organization_id=$1 AND a.status<>'cancelled'
), visible_courses AS (
 SELECT c.* FROM lmsapp.courses c CROSS JOIN me WHERE c.organization_id=$1 AND c.status='published'
 AND EXISTS(SELECT 1 FROM assigned a LEFT JOIN lmsapp.exams linked ON linked.id=a.exam_id AND linked.organization_id=$1 WHERE a.course_id=c.id OR linked.course_id=c.id)
 AND (NOT EXISTS(SELECT 1 FROM lmsapp.course_subdivisions cs WHERE cs.organization_id=$1 AND cs.course_id=c.id) OR EXISTS(SELECT 1 FROM lmsapp.course_subdivisions cs WHERE cs.organization_id=$1 AND cs.course_id=c.id AND cs.subdivision_id=me.subdivision_id))
), visible_exams AS (
 SELECT e.* FROM lmsapp.exams e CROSS JOIN me WHERE e.organization_id=$1 AND e.is_active
 AND (e.course_id IN(SELECT id FROM visible_courses) OR e.course_id IS NULL AND EXISTS(SELECT 1 FROM assigned a WHERE a.exam_id=e.id))
 AND (NOT EXISTS(SELECT 1 FROM lmsapp.exam_subdivisions es WHERE es.organization_id=$1 AND es.exam_id=e.id) OR EXISTS(SELECT 1 FROM lmsapp.exam_subdivisions es WHERE es.organization_id=$1 AND es.exam_id=e.id AND es.subdivision_id=me.subdivision_id))
), visible_collections AS (
 SELECT l.* FROM lmsapp.layouts l CROSS JOIN me
 WHERE l.organization_id=$1 AND l.is_active AND l.archived_at IS NULL
 AND (NOT EXISTS(SELECT 1 FROM lmsapp.layout_subdivisions ls WHERE ls.organization_id=$1 AND ls.layout_id=l.id)
      OR EXISTS(SELECT 1 FROM lmsapp.layout_subdivisions ls WHERE ls.organization_id=$1 AND ls.layout_id=l.id AND ls.subdivision_id=me.subdivision_id))
)`

func checkCourse(ctx context.Context, q queryer, p coreauth.Principal, id uuid.UUID) error {
	var found uuid.UUID
	return q.QueryRow(ctx, accessCTE+` SELECT id FROM visible_courses WHERE id=$3`, p.OrganizationID, p.UserID, id).Scan(&found)
}
func checkExam(ctx context.Context, q queryer, p coreauth.Principal, id uuid.UUID) error {
	var found uuid.UUID
	return q.QueryRow(ctx, accessCTE+` SELECT id FROM visible_exams WHERE id=$3`, p.OrganizationID, p.UserID, id).Scan(&found)
}
func checkCollection(ctx context.Context, q queryer, p coreauth.Principal, id uuid.UUID) error {
	var found uuid.UUID
	return q.QueryRow(ctx, accessCTE+` SELECT id FROM visible_collections WHERE id=$3`, p.OrganizationID, p.UserID, id).Scan(&found)
}
