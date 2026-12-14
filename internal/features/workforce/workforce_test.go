package workforce

import (
	"net/http/httptest"
	"strings"
	"testing"

	auth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/google/uuid"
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
func TestProgramRequiresExactOneResourceAndBoundedSchedule(t *testing.T) {
	course, exam := uuid.New(), uuid.New()
	valid := ProgramInput{Title: "Onboarding", Kind: "onboarding", BaseDate: "hire", Steps: []ProgramStep{{Title: "Safety", CourseID: &course, DueDays: 1}}}
	if e := valid.validate(); e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*ProgramInput){func(v *ProgramInput) { v.Steps[0].ExamID = &exam }, func(v *ProgramInput) { v.Steps[0].CourseID = nil }, func(v *ProgramInput) { v.Steps[0].DueDays = 0 }, func(v *ProgramInput) { v.Steps[0].OffsetDays = -1 }, func(v *ProgramInput) { n := 0; v.RecurrenceDays = &n }} {
		v := valid
		v.Steps = append([]ProgramStep(nil), valid.Steps...)
		change(&v)
		if v.validate() == nil {
			t.Fatal("invalid schedule accepted")
		}
	}
}
func TestProgramPositionNames(t *testing.T) {
	course := uuid.New()
	v := ProgramInput{Title: "Onboarding", Kind: "onboarding", BaseDate: "hire", Steps: []ProgramStep{{Title: "Safety", CourseID: &course, DueDays: 1}}}
	for _, test := range []struct {
		names []string
		valid bool
	}{
		{names: nil, valid: true},
		{names: []string{" Бариста ", "Старший смены"}, valid: true},
		{names: []string{"Бариста", " бариста "}},
		{names: []string{" "}},
		{names: []string{strings.Repeat("а", 51)}},
	} {
		v.PositionNames = test.names
		if got := v.validate() == nil; got != test.valid {
			t.Errorf("validate position names %q = %t, want %t", test.names, got, test.valid)
		}
	}
	if !sameProgramPositions([]string{"Бариста", "Кассир"}, []string{"КАССИР", " бариста "}) {
		t.Fatal("casing and ordering should not change legacy audience")
	}
	if sameProgramPositions([]string{"Бариста"}, []string{}) || sameProgramPositions([]string{"Бариста"}, []string{"Кассир"}) {
		t.Fatal("removed or replaced position should change audience")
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
