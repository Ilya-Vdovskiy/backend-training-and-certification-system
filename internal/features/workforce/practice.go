package workforce

import (
	"encoding/json"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	"github.com/google/uuid"
	"net/http"
	"strings"
	"time"
)

type RubricStep struct {
	ID       string `json:"id"`
	Text     string `json:"text"`
	Required bool   `json:"required"`
}
type TemplateInput struct {
	Title         string       `json:"title"`
	SubdivisionID *uuid.UUID   `json:"subdivision_id"`
	Steps         []RubricStep `json:"steps"`
	IsActive      bool         `json:"is_active"`
}

func (v TemplateInput) validate() error {
	if !titleOK(v.Title, 200) || !validID(v.SubdivisionID) || len(v.Steps) < 1 || len(v.Steps) > 100 {
		return errInvalid
	}
	seen := map[string]bool{}
	required := false
	for _, s := range v.Steps {
		if !titleOK(s.ID, 80) || !titleOK(s.Text, 500) || seen[s.ID] {
			return errInvalid
		}
		seen[s.ID] = true
		required = required || s.Required
	}
	if !required {
		return invalidf("rubric requires at least one required step")
	}
	return nil
}
func (h *Handler) templates(w http.ResponseWriter, r *http.Request) {
	p, ok := identity(w, r)
	if !ok {
		return
	}
	h.list(w, r, p, `SELECT to_jsonb(t) row FROM lmsapp.practice_templates t WHERE organization_id=$1 AND ($2::uuid[] IS NULL OR subdivision_id=ANY($2)) AND $3::uuid IS NOT NULL ORDER BY title,id`)
}
func (h *Handler) saveTemplate(w http.ResponseWriter, r *http.Request) {
	p, ok := identity(w, r)
	if !ok {
		return
	}
	var v TemplateInput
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
	data, _ := json.Marshal(v.Steps)
	ctx, cancel := h.ctx(r)
	defer cancel()
	if r.Method == "POST" {
		h.json(w, ctx, `INSERT INTO lmsapp.practice_templates(organization_id,subdivision_id,title,steps,is_active) VALUES($1,$2,$3,$4,$5) RETURNING to_jsonb(practice_templates)`, p.OrganizationID, v.SubdivisionID, strings.TrimSpace(v.Title), data, v.IsActive)
	} else {
		id, e := pathID(r)
		if e != nil {
			fail(w, e)
			return
		}
		h.json(w, ctx, `UPDATE lmsapp.practice_templates SET title=$3,subdivision_id=$4,steps=$5,is_active=$6,version=version+1 WHERE organization_id=$1 AND id=$2 AND ($7::uuid[] IS NULL OR subdivision_id=ANY($7)) RETURNING to_jsonb(practice_templates)`, p.OrganizationID, id, strings.TrimSpace(v.Title), v.SubdivisionID, data, v.IsActive, p.ScopeIDs())
	}
}
func (h *Handler) practices(w http.ResponseWriter, r *http.Request) {
	p, ok := identity(w, r)
	if !ok {
		return
	}
	employee := p.Role == "employee"
	h.list(w, r, p, `SELECT to_jsonb(a)||jsonb_build_object('employee_name',u.last_name||' '||u.first_name,'mentor_name',m.last_name||' '||m.first_name) row FROM lmsapp.practice_assignments a JOIN lmsapp.users u ON u.id=a.user_id JOIN lmsapp.users m ON m.id=a.mentor_id WHERE a.organization_id=$1 AND ($6::boolean AND a.mentor_id=$3 OR NOT $6::boolean AND ($2::uuid[] IS NULL OR u.subdivision_id=ANY($2))) ORDER BY (a.submitted_at IS NULL) DESC,a.assigned_at DESC,a.id`, employee)
}
func (h *Handler) assignPractice(w http.ResponseWriter, r *http.Request) {
	p, ok := identity(w, r)
	if !ok {
		return
	}
	var v struct {
		TemplateID   uuid.UUID  `json:"template_id"`
		UserID       uuid.UUID  `json:"user_id"`
		MentorID     uuid.UUID  `json:"mentor_id"`
		CompetencyID *uuid.UUID `json:"competency_id"`
		DueAt        *time.Time `json:"due_at"`
	}
	if !decode(w, r, &v) {
		return
	}
	if v.TemplateID == uuid.Nil || v.UserID == uuid.Nil || v.MentorID == uuid.Nil || v.UserID == v.MentorID || !validID(v.CompetencyID) {
		fail(w, errInvalid)
		return
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	h.json(w, ctx, `INSERT INTO lmsapp.practice_assignments(organization_id,template_id,user_id,mentor_id,competency_id,template_version,rubric_title,rubric,due_at) SELECT $1,t.id,u.id,m.id,$6,t.version,t.title,t.steps,$7 FROM lmsapp.practice_templates t JOIN lmsapp.users u ON u.organization_id=t.organization_id AND u.id=$3 JOIN lmsapp.users m ON m.organization_id=t.organization_id AND m.id=$4 WHERE t.organization_id=$1 AND t.id=$2 AND t.is_active AND u.role='employee' AND u.status IN('active','training') AND u.archived_at IS NULL AND m.status IN('active','training') AND m.archived_at IS NULL AND (t.subdivision_id IS NULL OR t.subdivision_id=u.subdivision_id) AND ($5::uuid[] IS NULL OR u.subdivision_id=ANY($5) AND t.subdivision_id=ANY($5)) AND (m.role='owner' OR m.role='employee' AND m.subdivision_id=u.subdivision_id OR m.role='admin' AND EXISTS(SELECT 1 FROM lmsapp.admin_subdivisions s WHERE s.user_id=m.id AND s.subdivision_id=u.subdivision_id)) AND ($6::uuid IS NULL OR EXISTS(SELECT 1 FROM lmsapp.competencies c JOIN lmsapp.position_memberships pm ON pm.position_id=c.position_id AND pm.user_id=u.id WHERE c.organization_id=$1 AND c.id=$6 AND c.practice_template_id=t.id AND (c.subdivision_id IS NULL OR c.subdivision_id=u.subdivision_id) AND c.is_active)) RETURNING to_jsonb(practice_assignments)`, p.OrganizationID, v.TemplateID, v.UserID, v.MentorID, p.ScopeIDs(), v.CompetencyID, v.DueAt)
}

type AssessmentInput struct {
	Outcome   string          `json:"outcome"`
	Checklist map[string]bool `json:"checklist"`
	Notes     string          `json:"notes"`
}

func validateAssessment(rubric []RubricStep, v AssessmentInput) error {
	if v.Outcome != "passed" && v.Outcome != "failed" || len(v.Notes) > 10000 || len(v.Checklist) != len(rubric) {
		return errInvalid
	}
	for _, s := range rubric {
		done, ok := v.Checklist[s.ID]
		if !ok || v.Outcome == "passed" && s.Required && !done {
			return invalidf("all required rubric steps must pass")
		}
	}
	return nil
}
func (h *Handler) submitPractice(w http.ResponseWriter, r *http.Request) {
	p, ok := identity(w, r)
	if !ok {
		return
	}
	id, e := pathID(r)
	if e != nil {
		fail(w, e)
		return
	}
	var v AssessmentInput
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
	var raw []byte
	var submitted *time.Time
	e = tx.QueryRow(ctx, `SELECT a.rubric,a.submitted_at FROM lmsapp.practice_assignments a JOIN lmsapp.users u ON u.id=a.user_id JOIN lmsapp.users m ON m.id=a.mentor_id WHERE a.organization_id=$1 AND a.id=$2 AND a.mentor_id=$3 AND a.user_id<>$3 AND u.status IN('active','training') AND u.archived_at IS NULL AND m.status IN('active','training') AND m.archived_at IS NULL AND ($4::boolean OR $5::uuid[] IS NULL OR u.subdivision_id=ANY($5)) FOR UPDATE OF a`, p.OrganizationID, id, p.UserID, p.Role == "employee", p.ScopeIDs()).Scan(&raw, &submitted)
	if e != nil {
		fail(w, e)
		return
	}
	if submitted != nil {
		adminapi.Error(w, 409, "assessment already submitted")
		return
	}
	var rubric []RubricStep
	if e = json.Unmarshal(raw, &rubric); e == nil {
		e = validateAssessment(rubric, v)
	}
	if e != nil {
		fail(w, e)
		return
	}
	checklist, _ := json.Marshal(v.Checklist)
	_, e = tx.Exec(ctx, `UPDATE lmsapp.practice_assignments SET submitted_at=now(),reviewer_id=$2,outcome=$3,checklist=$4,notes=$5 WHERE id=$1`, id, p.UserID, v.Outcome, checklist, strings.TrimSpace(v.Notes))
	if e == nil {
		e = tx.Commit(ctx)
	}
	if e != nil {
		fail(w, e)
		return
	}
	adminapi.JSON(w, 200, map[string]any{"id": id, "outcome": v.Outcome})
}
