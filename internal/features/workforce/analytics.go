package workforce

import (
	"net/http"
)

func (h *Handler) analytics(w http.ResponseWriter, r *http.Request) {
	p, ok := identity(w, r)
	if !ok {
		return
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	h.json(w, ctx, matrixCTE+`SELECT jsonb_build_object('expiring_competencies',COALESCE((SELECT jsonb_agg(to_jsonb(s)||jsonb_build_object('next_action','renew_training')) FROM(SELECT * FROM states WHERE state='expired' OR state='ready' AND expires_at<=now()+interval '30 days' ORDER BY expires_at LIMIT $4)s),'[]'::jsonb),'bottlenecks',COALESCE((SELECT jsonb_agg(to_jsonb(q)) FROM(SELECT s.id step_id,en.id enrollment_id,en.user_id,u.last_name||' '||u.first_name employee_name,en.title program_title,s.title step_title,s.status,s.due_at,s.last_error,CASE WHEN s.status='blocked' THEN 'review_scope_or_content' ELSE 'remind_employee' END next_action FROM lmsapp.workforce_enrollment_steps s JOIN lmsapp.workforce_enrollments en ON en.id=s.enrollment_id JOIN lmsapp.users u ON u.id=en.user_id WHERE en.organization_id=$1 AND en.status='active' AND s.status<>'completed' AND (s.due_at<now() OR s.status='blocked') AND ($2::uuid[] IS NULL OR u.subdivision_id=ANY($2)) ORDER BY s.due_at LIMIT $4 OFFSET $5)q),'[]'::jsonb),'weak_questions',COALESCE((SELECT jsonb_agg(to_jsonb(q)) FROM(SELECT a.exam_id,ans.question_id,COALESCE(max(q.question_text),'Вопрос из сохранённой версии') question_text,max(e.title) exam_title,count(*) answers,count(*) FILTER(WHERE ans.is_correct=false) incorrect_answers,round(100.0*count(*) FILTER(WHERE ans.is_correct=false)/count(*),1) error_percent,'review_question_and_training' next_action FROM lmsapp.exam_attempt_answers ans JOIN lmsapp.exam_attempts a ON a.id=ans.attempt_id JOIN lmsapp.users u ON u.id=a.user_id JOIN lmsapp.exams e ON e.id=a.exam_id LEFT JOIN lmsapp.questions q ON q.id=ans.question_id WHERE a.organization_id=$1 AND a.status IN('passed','failed') AND ans.is_correct IS NOT NULL AND ($2::uuid[] IS NULL OR u.subdivision_id=ANY($2)) GROUP BY a.exam_id,ans.question_id HAVING count(*) FILTER(WHERE ans.is_correct=false)>0 ORDER BY count(*) FILTER(WHERE ans.is_correct=false) DESC LIMIT $4)q),'[]'::jsonb))`, p.OrganizationID, p.ScopeIDs(), p.UserID, 50, 0, false)
}
