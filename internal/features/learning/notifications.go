package learning

import (
	"net/http"
	"time"

	"github.com/google/uuid"
)

// Notifications are projections of real assignments and attempt results. Only
// the per-user read marker is stored; no static or fabricated events are sent.
const notificationCTE = accessCTE + `, training_notifications AS (
 SELECT c.id,'course'::text AS content_type,c.title,min(a.assigned_at) AS assigned_at,min(a.due_at) AS due_at,COALESCE(p.status::text,'not_started')='completed' AS completed
 FROM visible_courses c JOIN assigned a ON a.course_id=c.id OR a.exam_id IN(SELECT id FROM visible_exams WHERE course_id=c.id)
 LEFT JOIN lmsapp.user_course_progress p ON p.organization_id=$1 AND p.user_id=$2 AND p.course_id=c.id AND p.module_id IS NULL AND p.lesson_block_id IS NULL GROUP BY c.id,c.title,p.status
 UNION ALL
 SELECT e.id,'exam'::text,e.title,min(a.assigned_at),min(a.due_at),EXISTS(SELECT 1 FROM lmsapp.exam_attempts done WHERE done.organization_id=$1 AND done.user_id=$2 AND done.exam_id=e.id AND done.status='passed')
 FROM visible_exams e JOIN assigned a ON a.exam_id=e.id OR a.course_id=e.course_id GROUP BY e.id,e.title
), unfiltered_notifications AS (
 SELECT 'assignment:'||content_type||':'||id::text AS id,'assignment'::text AS type,'Назначено обучение'::text AS title,title AS body,id AS resource_id,content_type,assigned_at AS created_at FROM training_notifications
 UNION ALL
 SELECT 'due:'||content_type||':'||id::text,'due','Приближается срок обучения',title,id,content_type,due_at-interval '3 days' FROM training_notifications WHERE NOT completed AND due_at IS NOT NULL AND due_at<=NOW()+interval '3 days'
 UNION ALL
 SELECT 'result:'||a.id::text||':'||a.status::text,'result',CASE WHEN a.status='pending_review' THEN 'Ответ отправлен на проверку' WHEN a.status='passed' THEN 'Тест пройден' ELSE 'Результат теста' END,COALESCE(a.snapshot->>'title',e.title),a.id,'attempt',COALESCE(a.reviewed_at,a.finished_at)
 FROM lmsapp.exam_attempts a JOIN lmsapp.exams e ON e.id=a.exam_id AND e.organization_id=a.organization_id JOIN me ON me.id=a.user_id WHERE a.organization_id=$1 AND a.status<>'in_progress'
 UNION ALL
 SELECT 'program:'||n.id::text,n.kind,n.title,n.body,n.enrollment_id,'program',n.created_at
 FROM lmsapp.workforce_notifications n JOIN me ON me.id=n.user_id
 WHERE n.organization_id=$1
), notification_rows AS(SELECT * FROM unfiltered_notifications WHERE COALESCE((SELECT in_app_notifications FROM lmsapp.organization_settings WHERE organization_id=$1),true))`

type Notification struct {
	ID          string     `json:"id"`
	Type        string     `json:"type"`
	Title       string     `json:"title"`
	Body        string     `json:"body"`
	ResourceID  uuid.UUID  `json:"resource_id"`
	ContentType string     `json:"content_type"`
	CreatedAt   time.Time  `json:"created_at"`
	ReadAt      *time.Time `json:"read_at"`
}

func (h *Handler) notifications(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	page, err := pagination(r)
	if err != nil {
		respond(w, err)
		return
	}
	unread := r.URL.Query().Get("unread")
	if unread != "" && unread != "true" && unread != "false" {
		respond(w, invalid("invalid unread filter"))
		return
	}
	ctx, cancel := h.requestContext(r)
	defer cancel()
	const from = ` FROM notification_rows n LEFT JOIN lmsapp.employee_notification_reads r ON r.organization_id=$1 AND r.user_id=$2 AND r.notification_id=n.id WHERE ($3<>'true' OR r.read_at IS NULL)`
	var total int
	if err = h.db.QueryRow(ctx, notificationCTE+` SELECT count(*)`+from, p.OrganizationID, p.UserID, unread).Scan(&total); err != nil {
		respond(w, err)
		return
	}
	rows, err := h.db.Query(ctx, notificationCTE+` SELECT n.id,n.type,n.title,n.body,n.resource_id,n.content_type,n.created_at,r.read_at`+from+` ORDER BY n.created_at DESC,n.id LIMIT $4 OFFSET $5`, p.OrganizationID, p.UserID, unread, page.Size, page.Offset)
	if err != nil {
		respond(w, err)
		return
	}
	defer rows.Close()
	items := []Notification{}
	for rows.Next() {
		var n Notification
		if err = rows.Scan(&n.ID, &n.Type, &n.Title, &n.Body, &n.ResourceID, &n.ContentType, &n.CreatedAt, &n.ReadAt); err != nil {
			respond(w, err)
			return
		}
		items = append(items, n)
	}
	if err = rows.Err(); err != nil {
		respond(w, err)
		return
	}
	listJSON(w, items, total, page)
}
func (h *Handler) readNotification(w http.ResponseWriter, r *http.Request) {
	h.markNotifications(w, r, false)
}
func (h *Handler) readNotifications(w http.ResponseWriter, r *http.Request) {
	h.markNotifications(w, r, true)
}
func (h *Handler) markNotifications(w http.ResponseWriter, r *http.Request, all bool) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !all && (len(id) < 1 || len(id) > 100) {
		respond(w, invalid("invalid notification id"))
		return
	}
	ctx, cancel := h.requestContext(r)
	defer cancel()
	tag, err := h.db.Exec(ctx, notificationCTE+` INSERT INTO lmsapp.employee_notification_reads(organization_id,user_id,notification_id) SELECT $1,$2,n.id FROM notification_rows n WHERE $3::boolean OR n.id=$4 ON CONFLICT(user_id,notification_id) DO UPDATE SET read_at=lmsapp.employee_notification_reads.read_at`, p.OrganizationID, p.UserID, all, id)
	if err != nil {
		respond(w, err)
		return
	}
	if !all && tag.RowsAffected() == 0 {
		respond(w, errForbidden)
		return
	}
	w.WriteHeader(204)
}
