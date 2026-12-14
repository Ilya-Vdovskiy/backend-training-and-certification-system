package workforce

import (
	"context"
	"net/http"
	"strings"

	auth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

type ProgramStep struct {
	Title      string     `json:"title"`
	CourseID   *uuid.UUID `json:"course_id"`
	ExamID     *uuid.UUID `json:"exam_id"`
	OffsetDays int        `json:"offset_days"`
	DueDays    int        `json:"due_days"`
}
type ProgramInput struct {
	Title          string        `json:"title"`
	Description    string        `json:"description"`
	SubdivisionID  *uuid.UUID    `json:"subdivision_id"`
	Kind           string        `json:"kind"`
	BaseDate       string        `json:"base_date"`
	RecurrenceDays *int          `json:"recurrence_days"`
	IsActive       bool          `json:"is_active"`
	PositionNames  []string      `json:"position_names"`
	Steps          []ProgramStep `json:"steps"`
}

func (v ProgramInput) validate() error {
	if !titleOK(v.Title, 200) || len(v.Description) > 10000 || !validID(v.SubdivisionID) || v.Kind != "onboarding" && v.Kind != "recertification" || v.BaseDate != "hire" && v.BaseDate != "enrollment" || len(v.PositionNames) > 100 || len(v.Steps) < 1 || len(v.Steps) > 100 || v.RecurrenceDays != nil && (*v.RecurrenceDays < 1 || *v.RecurrenceDays > 3650) {
		return errInvalid
	}
	seen := make(map[string]bool, len(v.PositionNames))
	for _, name := range v.PositionNames {
		key := strings.ToLower(strings.TrimSpace(name))
		if !titleOK(name, 50) || seen[key] {
			return invalidf("position names must be distinct and contain 1 to 50 characters")
		}
		seen[key] = true
	}
	for _, s := range v.Steps {
		if !titleOK(s.Title, 200) || !validID(s.CourseID) || !validID(s.ExamID) || (s.CourseID == nil) == (s.ExamID == nil) || s.OffsetDays < 0 || s.OffsetDays > 3650 || s.DueDays < 1 || s.DueDays > 3650 {
			return errInvalid
		}
	}
	return nil
}

// Existing programs keep their original eligibility until their audience is
// changed. New rules use the position already stored on the employee profile.
const programPositionNames = `COALESCE(p.position_names, ARRAY(
	SELECT DISTINCT ON (lower(btrim(j.name))) btrim(j.name)
	FROM lmsapp.program_positions pp
	JOIN lmsapp.job_positions j ON j.id=pp.position_id AND j.organization_id=pp.organization_id
	WHERE pp.program_id=p.id AND pp.organization_id=p.organization_id
	ORDER BY lower(btrim(j.name)),btrim(j.name)
))`

const matchesProgramPosition = `(CASE WHEN p.position_names IS NULL THEN
	NOT EXISTS (SELECT 1 FROM lmsapp.program_positions pp WHERE pp.program_id=p.id)
	OR EXISTS (
		SELECT 1 FROM lmsapp.program_positions pp
		JOIN lmsapp.position_memberships m ON m.organization_id=pp.organization_id AND m.position_id=pp.position_id
		WHERE pp.program_id=p.id AND m.user_id=u.id
	)
	ELSE cardinality(p.position_names)=0 OR EXISTS (
		SELECT 1 FROM unnest(p.position_names) AS selected(name)
		WHERE lower(btrim(u.position))=lower(selected.name)
	)
END)`

const programJSON = `to_jsonb(p)||jsonb_build_object(
	'position_names',` + programPositionNames + `,
	'steps',COALESCE((SELECT jsonb_agg(to_jsonb(s) ORDER BY ordinal) FROM lmsapp.program_steps s WHERE s.program_id=p.id),'[]'::jsonb),
	'enrollment_count',(SELECT count(*) FROM lmsapp.workforce_enrollments e JOIN lmsapp.users u ON u.id=e.user_id WHERE e.program_id=p.id AND ($2::uuid[] IS NULL OR u.subdivision_id=ANY($2)))
)`

func sameProgramPositions(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	names := make(map[string]bool, len(a))
	for _, name := range a {
		names[strings.ToLower(strings.TrimSpace(name))] = true
	}
	for _, name := range b {
		if !names[strings.ToLower(strings.TrimSpace(name))] {
			return false
		}
	}
	return true
}

func (h *Handler) programs(w http.ResponseWriter, r *http.Request) {
	p, ok := identity(w, r)
	if !ok {
		return
	}
	h.list(w, r, p, `SELECT `+programJSON+` row FROM lmsapp.learning_programs p WHERE p.organization_id=$1 AND ($2::uuid[] IS NULL OR p.subdivision_id=ANY($2)) AND $3::uuid IS NOT NULL ORDER BY p.created_at DESC,p.id`)
}
func (h *Handler) program(w http.ResponseWriter, r *http.Request) {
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
	h.json(w, ctx, `SELECT `+programJSON+` FROM lmsapp.learning_programs p WHERE p.organization_id=$1 AND ($2::uuid[] IS NULL OR p.subdivision_id=ANY($2)) AND p.id=$3`, p.OrganizationID, p.ScopeIDs(), id)
}
func checkResource(ctx context.Context, tx pool.Tx, p auth.Principal, sub *uuid.UUID, course, exam *uuid.UUID) error {
	if course == nil && exam == nil {
		return nil
	}
	var found bool
	e := tx.QueryRow(ctx, `SELECT CASE WHEN $3::uuid IS NOT NULL THEN EXISTS(SELECT 1 FROM lmsapp.courses c WHERE c.organization_id=$1 AND c.id=$3 AND c.status='published' AND (NOT EXISTS(SELECT 1 FROM lmsapp.course_subdivisions s WHERE s.course_id=c.id) OR $2::uuid IS NOT NULL AND EXISTS(SELECT 1 FROM lmsapp.course_subdivisions s WHERE s.course_id=c.id AND s.subdivision_id=$2))) ELSE EXISTS(SELECT 1 FROM lmsapp.exams e WHERE e.organization_id=$1 AND e.id=$4 AND e.is_active AND (NOT EXISTS(SELECT 1 FROM lmsapp.exam_subdivisions s WHERE s.exam_id=e.id) OR $2::uuid IS NOT NULL AND EXISTS(SELECT 1 FROM lmsapp.exam_subdivisions s WHERE s.exam_id=e.id AND s.subdivision_id=$2)) AND (e.course_id IS NULL OR EXISTS(SELECT 1 FROM lmsapp.courses c WHERE c.id=e.course_id AND c.organization_id=$1 AND c.status='published' AND (NOT EXISTS(SELECT 1 FROM lmsapp.course_subdivisions s WHERE s.course_id=c.id) OR $2::uuid IS NOT NULL AND EXISTS(SELECT 1 FROM lmsapp.course_subdivisions s WHERE s.course_id=c.id AND s.subdivision_id=$2))))) END`, p.OrganizationID, sub, course, exam).Scan(&found)
	if e != nil {
		return e
	}
	if !found {
		return invalidf("content is inactive or incompatible with department")
	}
	return nil
}
func (h *Handler) saveProgram(w http.ResponseWriter, r *http.Request) {
	p, ok := identity(w, r)
	if !ok {
		return
	}
	var v ProgramInput
	if !decode(w, r, &v) {
		return
	}
	if e := v.validate(); e != nil {
		fail(w, e)
		return
	}
	for i := range v.PositionNames {
		v.PositionNames[i] = strings.TrimSpace(v.PositionNames[i])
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
	for _, s := range v.Steps {
		if e = checkResource(ctx, tx, p, v.SubdivisionID, s.CourseID, s.ExamID); e != nil {
			fail(w, e)
			return
		}
	}
	id := uuid.New()
	if r.Method == "PUT" {
		id, e = pathID(r)
		var currentNames []string
		if e == nil {
			e = tx.QueryRow(ctx, `SELECT `+programPositionNames+` FROM lmsapp.learning_programs p WHERE p.organization_id=$1 AND p.id=$2 AND ($3::uuid[] IS NULL OR p.subdivision_id=ANY($3)) FOR UPDATE OF p`, p.OrganizationID, id, p.ScopeIDs()).Scan(&currentNames)
		}
		if e != nil {
			fail(w, e)
			return
		}
		if sameProgramPositions(currentNames, v.PositionNames) {
			v.PositionNames = nil
		}
		_, e = tx.Exec(ctx, `UPDATE lmsapp.learning_programs SET title=$3,description=$4,subdivision_id=$5,kind=$6,base_date=$7,recurrence_days=$8,is_active=$9,position_names=COALESCE($10::text[],position_names),revision=revision+1 WHERE organization_id=$1 AND id=$2`, p.OrganizationID, id, strings.TrimSpace(v.Title), v.Description, v.SubdivisionID, v.Kind, v.BaseDate, v.RecurrenceDays, v.IsActive, v.PositionNames)
		if e == nil {
			_, e = tx.Exec(ctx, `DELETE FROM lmsapp.program_steps WHERE program_id=$1`, id)
		}
	} else {
		if v.PositionNames == nil {
			v.PositionNames = []string{}
		}
		_, e = tx.Exec(ctx, `INSERT INTO lmsapp.learning_programs(id,organization_id,title,description,subdivision_id,kind,base_date,recurrence_days,is_active,position_names) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, id, p.OrganizationID, strings.TrimSpace(v.Title), v.Description, v.SubdivisionID, v.Kind, v.BaseDate, v.RecurrenceDays, v.IsActive, v.PositionNames)
	}
	if e == nil {
		for i, s := range v.Steps {
			_, e = tx.Exec(ctx, `INSERT INTO lmsapp.program_steps(organization_id,program_id,ordinal,title,course_id,exam_id,offset_days,due_days) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, p.OrganizationID, id, i+1, strings.TrimSpace(s.Title), s.CourseID, s.ExamID, s.OffsetDays, s.DueDays)
			if e != nil {
				break
			}
		}
	}
	if e == nil {
		e = tx.Commit(ctx)
	}
	if e != nil {
		fail(w, e)
		return
	}
	adminapi.JSON(w, 200, map[string]any{"id": id})
}

// enrollTx pins steps and dates; repeating calls never duplicate an existing cycle.
func enrollTx(ctx context.Context, tx pool.Tx, org, program, user uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM lmsapp.learning_programs WHERE organization_id=$1 AND id=$2 FOR UPDATE`, org, program).Scan(&id); err != nil {
		return uuid.Nil, err
	}
	e := tx.QueryRow(ctx, `WITH eligible AS(SELECT p.*,u.id uid,CASE WHEN p.base_date='hire' THEN COALESCE(u.hired_at::timestamptz,now()) ELSE now() END initial_anchor FROM lmsapp.learning_programs p JOIN lmsapp.users u ON u.organization_id=p.organization_id AND u.id=$3 JOIN lmsapp.organizations o ON o.id=u.organization_id JOIN lmsapp.subdivisions d ON d.id=u.subdivision_id WHERE p.organization_id=$1 AND p.id=$2 AND p.is_active AND o.is_active AND o.archived_at IS NULL AND d.is_active AND d.archived_at IS NULL AND u.role='employee' AND u.status IN('active','training') AND u.archived_at IS NULL AND (p.subdivision_id IS NULL OR p.subdivision_id=u.subdivision_id) AND `+matchesProgramPosition+`), candidate AS(SELECT e.*,last.cycle last_cycle,last.anchor_at last_anchor FROM eligible e LEFT JOIN LATERAL(SELECT cycle,anchor_at FROM lmsapp.workforce_enrollments WHERE program_id=e.id AND user_id=e.uid ORDER BY cycle DESC LIMIT 1)last ON true), inserted AS(INSERT INTO lmsapp.workforce_enrollments(organization_id,program_id,user_id,cycle,program_revision,title,anchor_at) SELECT $1,$2,$3,COALESCE(last_cycle+1,1),revision,title,CASE WHEN last_cycle IS NULL THEN initial_anchor ELSE greatest(last_anchor+make_interval(days=>recurrence_days),now()) END FROM candidate WHERE last_cycle IS NULL OR recurrence_days IS NOT NULL AND last_anchor+make_interval(days=>recurrence_days)<=now() ON CONFLICT(program_id,user_id,cycle) DO NOTHING RETURNING id) SELECT id FROM (SELECT id,0 priority,2147483647 cycle FROM inserted UNION ALL SELECT id,1 priority,cycle FROM lmsapp.workforce_enrollments WHERE organization_id=$1 AND program_id=$2 AND user_id=$3 AND EXISTS(SELECT 1 FROM eligible) ORDER BY priority,cycle DESC LIMIT 1) picked`, org, program, user).Scan(&id)
	if e != nil {
		return id, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO lmsapp.workforce_enrollment_steps(organization_id,enrollment_id,ordinal,title,course_id,exam_id,available_at,due_at) SELECT e.organization_id,e.id,s.ordinal,s.title,s.course_id,s.exam_id,greatest(e.anchor_at+make_interval(days=>s.offset_days),e.enrolled_at),e.anchor_at+make_interval(days=>s.offset_days+s.due_days) FROM lmsapp.workforce_enrollments e JOIN lmsapp.program_steps s ON s.program_id=e.program_id WHERE e.id=$1 AND NOT EXISTS(SELECT 1 FROM lmsapp.workforce_enrollment_steps old WHERE old.enrollment_id=e.id) ON CONFLICT(enrollment_id,ordinal) DO NOTHING`, id)
	if e == nil {
		_, e = tx.Exec(ctx, `INSERT INTO lmsapp.workforce_notifications(organization_id,user_id,enrollment_id,kind,title,body) SELECT organization_id,user_id,id,'program','Назначена программа обучения',title FROM lmsapp.workforce_enrollments WHERE id=$1 ON CONFLICT DO NOTHING`, id)
	}
	return id, e
}
func (h *Handler) enroll(w http.ResponseWriter, r *http.Request) {
	p, ok := identity(w, r)
	if !ok {
		return
	}
	id, e := pathID(r)
	var v struct {
		UserID uuid.UUID `json:"user_id"`
	}
	if e != nil {
		fail(w, e)
		return
	}
	if !decode(w, r, &v) {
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
	var found uuid.UUID
	e = tx.QueryRow(ctx, `SELECT p.id FROM lmsapp.learning_programs p JOIN lmsapp.users u ON u.organization_id=p.organization_id AND u.id=$3 WHERE p.organization_id=$1 AND p.id=$2 AND ($4::uuid[] IS NULL OR p.subdivision_id=ANY($4) AND u.subdivision_id=ANY($4)) FOR UPDATE OF p`, p.OrganizationID, id, v.UserID, p.ScopeIDs()).Scan(&found)
	var enrollment uuid.UUID
	if e == nil {
		enrollment, e = enrollTx(ctx, tx, p.OrganizationID, id, v.UserID)
	}
	if e == nil {
		e = tx.Commit(ctx)
	}
	if e != nil {
		fail(w, e)
		return
	}
	adminapi.JSON(w, 200, map[string]any{"id": enrollment})
}
func (h *Handler) runProgram(w http.ResponseWriter, r *http.Request) {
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
	var found uuid.UUID
	e = h.db.QueryRow(ctx, `SELECT id FROM lmsapp.learning_programs WHERE organization_id=$1 AND id=$2 AND ($3::uuid[] IS NULL OR subdivision_id=ANY($3))`, p.OrganizationID, id, p.ScopeIDs()).Scan(&found)
	if e == nil {
		e = h.process(ctx, &id)
	}
	if e != nil {
		fail(w, e)
		return
	}
	adminapi.JSON(w, 200, map[string]bool{"processed": true})
}
