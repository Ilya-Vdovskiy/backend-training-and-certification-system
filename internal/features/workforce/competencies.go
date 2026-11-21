package workforce

import (
	"github.com/google/uuid"
	"net/http"
	"strings"
)

type CompetencyInput struct {
	Title              string     `json:"title"`
	SubdivisionID      *uuid.UUID `json:"subdivision_id"`
	PositionID         uuid.UUID  `json:"position_id"`
	CourseID           *uuid.UUID `json:"course_id"`
	ExamID             *uuid.UUID `json:"exam_id"`
	PracticeTemplateID *uuid.UUID `json:"practice_template_id"`
	ValidityDays       *int       `json:"validity_days"`
	IsActive           bool       `json:"is_active"`
}

func (v CompetencyInput) validate() error {
	if !titleOK(v.Title, 200) || v.PositionID == uuid.Nil || !validID(v.SubdivisionID) || !validID(v.CourseID) || !validID(v.ExamID) || !validID(v.PracticeTemplateID) || v.CourseID == nil && v.ExamID == nil && v.PracticeTemplateID == nil || v.ValidityDays != nil && (*v.ValidityDays < 1 || *v.ValidityDays > 3650) {
		return errInvalid
	}
	return nil
}
func (h *Handler) competencies(w http.ResponseWriter, r *http.Request) {
	p, ok := identity(w, r)
	if !ok {
		return
	}
	h.list(w, r, p, `SELECT to_jsonb(c)||jsonb_build_object('position_name',j.name) row FROM lmsapp.competencies c JOIN lmsapp.job_positions j ON j.id=c.position_id WHERE c.organization_id=$1 AND ($2::uuid[] IS NULL OR c.subdivision_id=ANY($2)) AND $3::uuid IS NOT NULL ORDER BY c.title,c.id`)
}
func (h *Handler) saveCompetency(w http.ResponseWriter, r *http.Request) {
	p, ok := identity(w, r)
	if !ok {
		return
	}
	var v CompetencyInput
	if !decode(w, r, &v) {
		return
	}
	if e := v.validate(); e != nil {
		fail(w, e)
		return
	}
	if !scopeAllowed(p, v.SubdivisionID) {
		fail(w, errDenied)
		return
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	tx, e := h.db.Begin(ctx)
	if e != nil {
		fail(w, e)
		return
	}
	defer tx.Rollback(ctx)
	if v.CourseID != nil {
		e = checkResource(ctx, tx, p, v.SubdivisionID, v.CourseID, nil)
	}
	if e == nil && v.ExamID != nil {
		e = checkResource(ctx, tx, p, v.SubdivisionID, nil, v.ExamID)
	}
	if e != nil {
		fail(w, e)
		return
	}
	var compatible bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.job_positions WHERE organization_id=$1 AND id=$2 AND is_active) AND ($3::uuid IS NULL OR EXISTS(SELECT 1 FROM lmsapp.practice_templates t WHERE t.organization_id=$1 AND t.id=$3 AND t.is_active AND (t.subdivision_id IS NULL OR t.subdivision_id=$4)))`, p.OrganizationID, v.PositionID, v.PracticeTemplateID, v.SubdivisionID).Scan(&compatible)
	if e != nil {
		fail(w, e)
		return
	}
	if !compatible {
		fail(w, errInvalid)
		return
	}
	id := uuid.New()
	if r.Method == "PUT" {
		id, e = pathID(r)
		if e == nil {
			tag, err := tx.Exec(ctx, `UPDATE lmsapp.competencies SET title=$3,subdivision_id=$4,position_id=$5,course_id=$6,exam_id=$7,practice_template_id=$8,validity_days=$9,is_active=$10 WHERE organization_id=$1 AND id=$2 AND ($11::uuid[] IS NULL OR subdivision_id=ANY($11))`, p.OrganizationID, id, strings.TrimSpace(v.Title), v.SubdivisionID, v.PositionID, v.CourseID, v.ExamID, v.PracticeTemplateID, v.ValidityDays, v.IsActive, p.ScopeIDs())
			e = err
			if e == nil && tag.RowsAffected() == 0 {
				e = errDenied
			}
		}
	} else {
		_, e = tx.Exec(ctx, `INSERT INTO lmsapp.competencies(id,organization_id,title,subdivision_id,position_id,course_id,exam_id,practice_template_id,validity_days,is_active) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, id, p.OrganizationID, strings.TrimSpace(v.Title), v.SubdivisionID, v.PositionID, v.CourseID, v.ExamID, v.PracticeTemplateID, v.ValidityDays, v.IsActive)
	}
	if e == nil {
		e = tx.Commit(ctx)
	}
	if e != nil {
		fail(w, e)
		return
	}
	h.json(w, ctx, `SELECT to_jsonb(c) FROM lmsapp.competencies c WHERE id=$1`, id)
}

// Every component retains its own evidence date. The oldest required component
// limits validity; a new practical pass cannot renew an expired theory test.
const matrixCTE = `WITH evidence AS(SELECT c.*,u.id user_id,u.last_name||' '||u.first_name employee_name,u.subdivision_id employee_subdivision_id,j.name position_name,
 (SELECT max(at) FROM (SELECT p.completed_at at FROM lmsapp.user_course_progress p WHERE p.user_id=u.id AND p.course_id=c.course_id AND p.module_id IS NULL AND p.lesson_block_id IS NULL AND p.status='completed' UNION ALL SELECT s.completed_at FROM lmsapp.workforce_enrollment_steps s JOIN lmsapp.workforce_enrollments en ON en.id=s.enrollment_id WHERE en.user_id=u.id AND s.course_id=c.course_id AND s.status='completed')q) course_at,
 (SELECT max(COALESCE(a.reviewed_at,a.finished_at)) FROM lmsapp.exam_attempts a WHERE a.user_id=u.id AND a.exam_id=c.exam_id AND a.status='passed') exam_at,
 (SELECT CASE WHEN a.outcome='passed' THEN a.submitted_at END FROM lmsapp.practice_assignments a WHERE a.user_id=u.id AND a.template_id=c.practice_template_id AND a.competency_id=c.id AND a.submitted_at IS NOT NULL ORDER BY a.submitted_at DESC,a.id DESC LIMIT 1) practice_at,
 (SELECT a.outcome FROM lmsapp.practice_assignments a WHERE a.user_id=u.id AND a.template_id=c.practice_template_id AND a.competency_id=c.id AND a.submitted_at IS NOT NULL ORDER BY a.submitted_at DESC,a.id DESC LIMIT 1) practice_outcome,
 (SELECT to_jsonb(a)||jsonb_build_object('reviewer_name',rv.last_name||' '||rv.first_name,'mentor_name',mv.last_name||' '||mv.first_name) FROM lmsapp.practice_assignments a LEFT JOIN lmsapp.users rv ON rv.id=a.reviewer_id LEFT JOIN lmsapp.users mv ON mv.id=a.mentor_id WHERE a.user_id=u.id AND a.template_id=c.practice_template_id AND a.competency_id=c.id ORDER BY a.assigned_at DESC,a.id LIMIT 1) practice_evidence,
 EXISTS(SELECT 1 FROM lmsapp.user_course_progress p WHERE p.user_id=u.id AND p.course_id=c.course_id AND p.status='in_progress') OR EXISTS(SELECT 1 FROM lmsapp.exam_attempts a WHERE a.user_id=u.id AND a.exam_id=c.exam_id) in_progress
 FROM lmsapp.users u JOIN lmsapp.position_memberships m ON m.user_id=u.id AND m.organization_id=u.organization_id JOIN lmsapp.job_positions j ON j.id=m.position_id JOIN lmsapp.competencies c ON c.position_id=m.position_id AND c.organization_id=u.organization_id WHERE u.organization_id=$1 AND u.role='employee' AND u.archived_at IS NULL AND c.is_active AND (c.subdivision_id IS NULL OR c.subdivision_id=u.subdivision_id) AND ($6::boolean AND u.id=$3 OR NOT $6::boolean AND ($2::uuid[] IS NULL OR u.subdivision_id=ANY($2)))), dated AS(SELECT *,least(CASE WHEN course_id IS NOT NULL THEN course_at END,CASE WHEN exam_id IS NOT NULL THEN exam_at END,CASE WHEN practice_template_id IS NOT NULL THEN practice_at END)+make_interval(days=>validity_days) expires_at,(course_id IS NULL OR course_at IS NOT NULL) AND (exam_id IS NULL OR exam_at IS NOT NULL) theory_complete FROM evidence), states AS(SELECT *,CASE WHEN NOT theory_complete THEN CASE WHEN in_progress THEN 'in_progress' ELSE 'missing' END WHEN practice_template_id IS NOT NULL AND practice_at IS NULL THEN 'pending_practice' WHEN expires_at<=now() THEN 'expired' ELSE 'ready' END state FROM dated) `

func (h *Handler) matrix(w http.ResponseWriter, r *http.Request) {
	p, ok := identity(w, r)
	if !ok {
		return
	}
	limit, offset, e := paging(r)
	if e != nil {
		fail(w, e)
		return
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	h.json(w, ctx, matrixCTE+`, found AS(SELECT to_jsonb(s)||jsonb_build_object('next_action',CASE state WHEN 'pending_practice' THEN 'assign_mentor' WHEN 'ready' THEN 'view_evidence' WHEN 'expired' THEN 'renew_training' ELSE 'assign_training' END) row FROM states s ORDER BY employee_name,title,id) SELECT jsonb_build_object('items',COALESCE((SELECT jsonb_agg(x.row) FROM(SELECT row FROM found LIMIT $4 OFFSET $5)x),'[]'::jsonb),'total',(SELECT count(*) FROM found),'page',($5::int/$4::int)+1,'page_size',$4::int)`, p.OrganizationID, p.ScopeIDs(), p.UserID, limit, offset, p.Role == "employee")
}
