package workforce

import (
	auth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/google/uuid"
	"net/http/httptest"
	"testing"
)

func TestDepartmentScopeCannotBeWidenedByAdministrator(t *testing.T) {
	own, other := uuid.New(), uuid.New()
	admin := auth.Principal{Role: "admin", SubdivisionIDs: []uuid.UUID{own}}
	for _, tt := range []struct {
		name string
		id   *uuid.UUID
		want bool
	}{{"own department", &own, true}, {"other department", &other, false}, {"organization wide", nil, false}} {
		t.Run(tt.name, func(t *testing.T) {
			if got := scopeAllowed(admin, tt.id); got != tt.want {
				t.Fatalf("scopeAllowed=%v want %v", got, tt.want)
			}
		})
	}
	if !scopeAllowed(auth.Principal{Role: "owner"}, nil) {
		t.Fatal("owner must manage organization scope")
	}
	if scopeAllowed(auth.Principal{Role: "employee"}, &own) {
		t.Fatal("employee acquired manager scope")
	}
}
func TestPracticalPassRequiresExplicitOutcomeAndEveryRequiredCriterion(t *testing.T) {
	rubric := []RubricStep{{ID: "temperature", Text: "Measure temperature", Required: true}, {ID: "presentation", Text: "Check presentation", Required: false}}
	cases := []struct {
		name  string
		input AssessmentInput
		valid bool
	}{{"all required passed", AssessmentInput{Outcome: "passed", Checklist: map[string]bool{"temperature": true, "presentation": false}}, true}, {"required failed", AssessmentInput{Outcome: "passed", Checklist: map[string]bool{"temperature": false, "presentation": true}}, false}, {"failed evidence retained", AssessmentInput{Outcome: "failed", Checklist: map[string]bool{"temperature": false, "presentation": true}}, true}, {"no explicit outcome", AssessmentInput{Checklist: map[string]bool{"temperature": true, "presentation": true}}, false}, {"missing optional observation", AssessmentInput{Outcome: "passed", Checklist: map[string]bool{"temperature": true}}, false}, {"foreign rubric criterion", AssessmentInput{Outcome: "passed", Checklist: map[string]bool{"temperature": true, "forged": true}}, false}}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if got := validateAssessment(rubric, tt.input) == nil; got != tt.valid {
				t.Fatalf("valid=%v want %v", got, tt.valid)
			}
		})
	}
}
func TestProgramRequiresExactOneResourceAndBoundedSchedule(t *testing.T) {
	course, exam := uuid.New(), uuid.New()
	valid := ProgramInput{Title: "Onboarding", Kind: "onboarding", BaseDate: "hire", Steps: []ProgramStep{{Title: "Safety", CourseID: &course, DueDays: 1}}}
	if e := valid.validate(); e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*ProgramInput){func(v *ProgramInput) { v.Steps[0].ExamID = &exam }, func(v *ProgramInput) { v.Steps[0].CourseID = nil }, func(v *ProgramInput) { v.Steps[0].DueDays = 0 }, func(v *ProgramInput) { v.Steps[0].OffsetDays = -1 }, func(v *ProgramInput) { n := 0; v.RecurrenceDays = &n }, func(v *ProgramInput) { v.PositionIDs = []uuid.UUID{course, course} }} {
		v := valid
		v.Steps = append([]ProgramStep(nil), valid.Steps...)
		change(&v)
		if v.validate() == nil {
			t.Fatal("invalid schedule accepted")
		}
	}
}
func TestEmployeeIdentityCannotUseAdministrativeOrImpersonatedAccess(t *testing.T) {
	org, user, sub := uuid.New(), uuid.New(), uuid.New()
	for _, tt := range []struct {
		path, role string
		actor      uuid.UUID
		want       int
	}{{"/admin/programs", "employee", uuid.Nil, 403}, {"/employee/programs", "owner", uuid.Nil, 403}, {"/employee/programs", "employee", uuid.New(), 403}, {"/employee/programs", "employee", uuid.Nil, 200}} {
		r := httptest.NewRequest("GET", tt.path, nil)
		r = r.WithContext(auth.WithPrincipal(r.Context(), auth.Principal{OrganizationID: org, UserID: user, Role: tt.role, SubdivisionIDs: []uuid.UUID{sub}, ActorID: tt.actor}))
		w := httptest.NewRecorder()
		_, ok := identity(w, r)
		if ok {
			w.WriteHeader(200)
		}
		if w.Code != tt.want {
			t.Fatalf("%s %s status=%d want=%d", tt.role, tt.path, w.Code, tt.want)
		}
	}
}
func TestRubricRequiresStableUniqueCriteriaAndRequiredEvidence(t *testing.T) {
	v := TemplateInput{Title: "Prepare station", Steps: []RubricStep{{ID: "clean", Text: "Clean station", Required: true}}}
	if v.validate() != nil {
		t.Fatal("valid rubric rejected")
	}
	v.Steps = append(v.Steps, v.Steps[0])
	if v.validate() == nil {
		t.Fatal("duplicate criteria accepted")
	}
	v.Steps = []RubricStep{{ID: "clean", Text: "Clean station"}}
	if v.validate() == nil {
		t.Fatal("rubric without required evidence accepted")
	}
}
