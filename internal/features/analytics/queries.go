package analytics

import "strings"

// Effective assignments expand organization and department targets only across
// the caller's visible employees. Multiple overlapping assignments count once.
const assignmentCTE = `WITH visible_users AS (
 SELECT * FROM lmsapp.users WHERE organization_id=$1::uuid AND role='employee' AND status<>'archived'
 AND (__SCOPE__::uuid[] IS NULL OR subdivision_id=ANY(__SCOPE__::uuid[]))
), targeted AS (
 SELECT a.course_id,a.exam_id,u.id AS user_id,a.assigned_at,a.due_at
 FROM lmsapp.course_assignments a JOIN visible_users u ON
 (a.user_id=u.id OR a.subdivision_id=u.subdivision_id OR (a.user_id IS NULL AND a.subdivision_id IS NULL))
 WHERE a.organization_id=$1::uuid AND a.status<>'cancelled'
), effective AS (
 SELECT course_id,exam_id,user_id,min(assigned_at) AS assigned_at,min(due_at) AS due_at
 FROM targeted GROUP BY course_id,exam_id,user_id
)`

var summaryQuery = strings.ReplaceAll(assignmentCTE, "__SCOPE__", "$2") + `
SELECT
 (SELECT count(*) FROM visible_users)::int,
 (SELECT count(*) FROM lmsapp.courses c WHERE c.organization_id=$1 AND c.status='published' AND ($2::uuid[] IS NULL OR NOT EXISTS(SELECT 1 FROM lmsapp.course_subdivisions s WHERE s.organization_id=$1 AND s.course_id=c.id) OR EXISTS(SELECT 1 FROM lmsapp.course_subdivisions s WHERE s.organization_id=$1 AND s.course_id=c.id AND s.subdivision_id=ANY($2::uuid[]))))::int,
 (SELECT count(*) FROM lmsapp.exams x WHERE x.organization_id=$1 AND x.is_active AND ($2::uuid[] IS NULL OR NOT EXISTS(SELECT 1 FROM lmsapp.exam_subdivisions s WHERE s.organization_id=$1 AND s.exam_id=x.id) OR EXISTS(SELECT 1 FROM lmsapp.exam_subdivisions s WHERE s.organization_id=$1 AND s.exam_id=x.id AND s.subdivision_id=ANY($2::uuid[]))))::int,
 (SELECT count(*) FROM lmsapp.course_assignments a WHERE a.organization_id=$1 AND a.status IN ('assigned','in_progress','overdue') AND ($2::uuid[] IS NULL OR a.user_id IN(SELECT id FROM visible_users) OR a.subdivision_id=ANY($2::uuid[]) OR a.user_id IS NULL AND a.subdivision_id IS NULL AND EXISTS(SELECT 1 FROM visible_users)))::int,
 (SELECT count(DISTINCT user_id) FROM effective)::int,
 (SELECT count(*) FROM effective)::int,
 (SELECT count(*) FROM effective e LEFT JOIN lmsapp.user_course_progress p ON p.user_id=e.user_id AND p.course_id=e.course_id AND p.organization_id=$1 AND p.module_id IS NULL AND p.lesson_block_id IS NULL WHERE p.status='completed' OR e.exam_id IS NOT NULL AND EXISTS(SELECT 1 FROM lmsapp.exam_attempts a WHERE a.organization_id=$1 AND a.user_id=e.user_id AND a.exam_id=e.exam_id AND a.status='passed'))::int,
 (SELECT count(*) FROM effective e LEFT JOIN lmsapp.user_course_progress p ON p.user_id=e.user_id AND p.course_id=e.course_id AND p.organization_id=$1 AND p.module_id IS NULL AND p.lesson_block_id IS NULL WHERE e.due_at<now() AND coalesce(p.status::text,'')<>'completed' AND NOT EXISTS(SELECT 1 FROM lmsapp.exam_attempts a WHERE e.exam_id IS NOT NULL AND a.organization_id=$1 AND a.user_id=e.user_id AND a.exam_id=e.exam_id AND a.status='passed'))::int,
 (SELECT coalesce(round(avg(CASE WHEN e.exam_id IS NOT NULL THEN CASE WHEN EXISTS(SELECT 1 FROM lmsapp.exam_attempts a WHERE a.organization_id=$1 AND a.user_id=e.user_id AND a.exam_id=e.exam_id AND a.status='passed') THEN 100 ELSE 0 END ELSE coalesce(p.progress_percent,0) END)),0) FROM effective e LEFT JOIN lmsapp.user_course_progress p ON p.user_id=e.user_id AND p.course_id=e.course_id AND p.organization_id=$1 AND p.module_id IS NULL AND p.lesson_block_id IS NULL)::int,
 (SELECT coalesce(round(100.0*count(*) FILTER(WHERE a.status='passed')/nullif(count(*) FILTER(WHERE a.status IN('passed','failed')),0)),0) FROM lmsapp.exam_attempts a JOIN visible_users u ON u.id=a.user_id WHERE a.organization_id=$1)::int`

const activityQuery = `SELECT day::text,count(*) FILTER(WHERE kind='course')::int,count(*) FILTER(WHERE kind='passed')::int,count(*) FILTER(WHERE kind='failed')::int FROM (
 SELECT (p.completed_at AT TIME ZONE 'UTC')::date AS day,'course' AS kind FROM lmsapp.user_course_progress p JOIN lmsapp.users u ON u.id=p.user_id AND u.organization_id=p.organization_id WHERE p.organization_id=$1 AND p.module_id IS NULL AND p.lesson_block_id IS NULL AND p.status='completed' AND p.completed_at>=now()-interval '30 days' AND ($2::uuid[] IS NULL OR u.subdivision_id=ANY($2::uuid[]))
 UNION ALL SELECT (a.finished_at AT TIME ZONE 'UTC')::date,a.status::text FROM lmsapp.exam_attempts a JOIN lmsapp.users u ON u.id=a.user_id AND u.organization_id=a.organization_id WHERE a.organization_id=$1 AND a.status IN('passed','failed') AND a.finished_at>=now()-interval '30 days' AND ($2::uuid[] IS NULL OR u.subdivision_id=ANY($2::uuid[]))
 ) activity GROUP BY day ORDER BY day`

const reportFilter = ` WHERE ($2::uuid IS NULL OR e.user_id=$2) AND ($3::uuid IS NULL OR u.subdivision_id=$3) AND ($4::uuid IS NULL OR e.course_id=$4) AND ($5::timestamptz IS NULL OR e.assigned_at>=$5) AND ($6::timestamptz IS NULL OR e.assigned_at<$6)`

var reportCount = strings.ReplaceAll(assignmentCTE, "__SCOPE__", "$7") + ` SELECT count(*)::int FROM effective e JOIN lmsapp.users u ON u.id=e.user_id AND u.organization_id=$1` + reportFilter
var reportSelect = strings.ReplaceAll(assignmentCTE, "__SCOPE__", "$7") + `
 SELECT u.id::text,concat_ws(' ',u.last_name,u.first_name,u.middle_name),u.subdivision_id::text,c.id::text,coalesce(c.title,x.title),e.assigned_at,e.due_at,
 CASE WHEN e.exam_id IS NOT NULL THEN CASE WHEN attempt.status='passed' THEN 'completed' WHEN attempt.id IS NOT NULL THEN 'in_progress' ELSE 'not_started' END ELSE coalesce(p.status::text,'not_started') END,
 CASE WHEN e.exam_id IS NOT NULL THEN CASE WHEN attempt.status='passed' THEN 100 ELSE 0 END ELSE coalesce(p.progress_percent,0) END,
 CASE WHEN e.exam_id IS NOT NULL AND attempt.status='passed' THEN attempt.finished_at ELSE p.completed_at END,
 attempt.status::text,attempt.score_percent,attempt.finished_at,e.exam_id::text,CASE WHEN e.exam_id IS NULL THEN 'course' ELSE 'exam' END
 FROM effective e JOIN lmsapp.users u ON u.id=e.user_id AND u.organization_id=$1
 LEFT JOIN lmsapp.courses c ON c.id=e.course_id AND c.organization_id=$1
 LEFT JOIN lmsapp.exams x ON x.id=e.exam_id AND x.organization_id=$1
 LEFT JOIN lmsapp.user_course_progress p ON p.user_id=e.user_id AND p.course_id=e.course_id AND p.organization_id=$1 AND p.module_id IS NULL AND p.lesson_block_id IS NULL
 LEFT JOIN LATERAL(SELECT a.id,a.status,a.score_percent,a.finished_at FROM lmsapp.exam_attempts a WHERE a.organization_id=$1 AND a.user_id=e.user_id AND (e.exam_id IS NOT NULL AND a.exam_id=e.exam_id OR e.exam_id IS NULL AND a.course_id=e.course_id) ORDER BY (e.exam_id IS NOT NULL AND a.status='passed') DESC,a.started_at DESC,a.attempt_number DESC LIMIT 1) attempt ON true
 ` + reportFilter
