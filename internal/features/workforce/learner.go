package workforce

import (
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	"github.com/google/uuid"
	"net/http"
)

const enrollmentJSON = `to_jsonb(en)||jsonb_build_object('steps',COALESCE((SELECT jsonb_agg(to_jsonb(s)||jsonb_build_object('overdue',s.status<>'completed' AND s.due_at<now(),'materials',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',b.id,'type',b.block_type,'content',b.content,'media_asset_id',b.media_asset_id,'module_title',m.title,'completed',EXISTS(SELECT 1 FROM lmsapp.workforce_step_material_reads mr WHERE mr.step_id=s.id AND mr.lesson_block_id=b.id)) ORDER BY m.position,b.position) FROM lmsapp.active_lesson_blocks b JOIN lmsapp.active_course_modules m ON m.id=b.course_module_id WHERE m.course_id=s.course_id AND s.status IN('assigned','completed') AND EXISTS(SELECT 1 FROM lmsapp.courses vc JOIN lmsapp.users vu ON vu.id=en.user_id AND vu.organization_id=vc.organization_id WHERE vc.id=s.course_id AND vc.status='published' AND vu.status IN('active','training') AND vu.archived_at IS NULL AND (NOT EXISTS(SELECT 1 FROM lmsapp.course_subdivisions vs WHERE vs.course_id=vc.id) OR EXISTS(SELECT 1 FROM lmsapp.course_subdivisions vs WHERE vs.course_id=vc.id AND vs.subdivision_id=vu.subdivision_id)))),'[]'::jsonb),'exams',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',e.id,'title',e.title,'passed',EXISTS(SELECT 1 FROM lmsapp.exam_attempts a WHERE a.exam_id=e.id AND a.user_id=en.user_id AND a.status='passed' AND a.started_at>=s.available_at AND (a.workforce_step_id=s.id OR s.status='completed' AND a.workforce_step_id IS NULL AND COALESCE(a.reviewed_at,a.finished_at)<=s.completed_at)))) FROM lmsapp.exams e WHERE (e.id=s.exam_id OR e.course_id=s.course_id) AND e.is_active AND (NOT EXISTS(SELECT 1 FROM lmsapp.exam_subdivisions es WHERE es.exam_id=e.id) OR EXISTS(SELECT 1 FROM lmsapp.exam_subdivisions es JOIN lmsapp.users u ON u.id=en.user_id AND u.subdivision_id=es.subdivision_id WHERE es.exam_id=e.id))),'[]'::jsonb)) ORDER BY s.ordinal) FROM lmsapp.workforce_enrollment_steps s WHERE s.enrollment_id=en.id),'[]'::jsonb))`

func (h *Handler) employeePrograms(w http.ResponseWriter, r *http.Request) {
	p, ok := identity(w, r)
	if !ok {
		return
	}
	h.list(w, r, p, `SELECT to_jsonb(en)||jsonb_build_object('total_steps',(SELECT count(*) FROM lmsapp.workforce_enrollment_steps WHERE enrollment_id=en.id),'completed_steps',(SELECT count(*) FROM lmsapp.workforce_enrollment_steps WHERE enrollment_id=en.id AND status='completed'),'next_due_at',(SELECT min(due_at) FROM lmsapp.workforce_enrollment_steps WHERE enrollment_id=en.id AND status<>'completed')) row FROM lmsapp.workforce_enrollments en WHERE en.organization_id=$1 AND en.user_id=$3 AND ($2::uuid[] IS NOT NULL OR true) ORDER BY en.enrolled_at DESC,en.cycle DESC,en.id`)
}
func (h *Handler) employeeProgram(w http.ResponseWriter, r *http.Request) {
	p, ok := identity(w, r)
	if !ok {
		return
	}
	id, e := pathID(r)
	if e != nil {
		fail(w, e)
		return
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	h.json(w, ctx, `SELECT `+enrollmentJSON+` FROM lmsapp.workforce_enrollments en WHERE en.organization_id=$1 AND en.user_id=$2 AND en.id=$3`, p.OrganizationID, p.UserID, id)
}
func (h *Handler) completeMaterial(w http.ResponseWriter, r *http.Request) {
	p, ok := identity(w, r)
	if !ok {
		return
	}
	en, e := pathID(r)
	step, e2 := uuid.Parse(r.PathValue("step_id"))
	block, e3 := uuid.Parse(r.PathValue("block_id"))
	if e != nil || e2 != nil || e3 != nil || step == uuid.Nil || block == uuid.Nil {
		fail(w, errInvalid)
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
	var course, sub uuid.UUID
	e = tx.QueryRow(ctx, `SELECT s.course_id,u.subdivision_id FROM lmsapp.workforce_enrollment_steps s JOIN lmsapp.workforce_enrollments en ON en.id=s.enrollment_id JOIN lmsapp.users u ON u.id=en.user_id JOIN lmsapp.active_lesson_blocks b ON b.id=$5 JOIN lmsapp.active_course_modules m ON m.id=b.course_module_id AND m.course_id=s.course_id JOIN lmsapp.course_assignments a ON a.id=s.assignment_id AND a.status<>'cancelled' WHERE s.organization_id=$1 AND en.user_id=$2 AND en.id=$3 AND s.id=$4 AND en.status='active' AND s.status='assigned' AND s.available_at<=now() AND u.status IN('active','training') AND u.archived_at IS NULL FOR NO KEY UPDATE OF s`, p.OrganizationID, p.UserID, en, step, block).Scan(&course, &sub)
	if e == nil {
		e = checkResource(ctx, tx, p, &sub, &course, nil)
	}
	if e == nil {
		_, e = tx.Exec(ctx, `INSERT INTO lmsapp.workforce_step_material_reads(organization_id,step_id,lesson_block_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, p.OrganizationID, step, block)
	}
	if e == nil && h.materialRecorder != nil {
		e = h.materialRecorder(ctx, tx, p, course, block)
	}
	if e == nil {
		e = tx.Commit(ctx)
	}
	if e != nil {
		fail(w, e)
		return
	}
	if e = h.processStep(ctx, step); e != nil {
		fail(w, e)
		return
	}
	adminapi.JSON(w, 200, map[string]bool{"completed": true})
}
