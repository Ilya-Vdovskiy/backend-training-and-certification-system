package assignment

import (
	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestCreateRequestValidateTarget(t *testing.T) {
	course := uuid.NewString()
	user := uuid.NewString()
	subdivision := uuid.NewString()
	tests := []struct {
		name string
		req  createRequest
		want bool
	}{
		{"organization", createRequest{CourseID: course, TargetType: "organization"}, true},
		{"subdivision", createRequest{CourseID: course, TargetType: "subdivision", SubdivisionID: &subdivision}, true},
		{"user", createRequest{CourseID: course, TargetType: "user", UserID: &user}, true},
		{"ambiguous", createRequest{CourseID: course, TargetType: "organization", UserID: &user}, false},
		{"cross target", createRequest{CourseID: course, TargetType: "user", UserID: &user, SubdivisionID: &subdivision}, false},
		{"missing", createRequest{CourseID: course, TargetType: "user"}, false},
		{"bad uuid", createRequest{CourseID: course, TargetType: "user", UserID: ptr("invalid")}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, _, _, valid := test.req.validate()
			if valid != test.want {
				t.Fatalf("valid = %v, want %v", valid, test.want)
			}
		})
	}
}

func ptr(value string) *string { return &value }

func TestAssignmentContentValidation(t *testing.T) {
	id := uuid.NewString()
	for _, req := range []createRequest{{ContentType: "exam", ExamID: id, TargetType: "organization"}, {ContentType: "course", CourseID: id, TargetType: "organization"}} {
		if _, _, _, ok := req.validate(); !ok {
			t.Fatal("valid content rejected")
		}
	}
	for _, req := range []createRequest{{ContentType: "exam", CourseID: id, ExamID: id, TargetType: "organization"}, {ContentType: "course", ExamID: id, TargetType: "organization"}, {ContentType: "unknown", CourseID: id, TargetType: "organization"}} {
		if _, _, _, ok := req.validate(); ok {
			t.Fatal("ambiguous content accepted")
		}
	}
}

func TestAdminCannotAssignOrganizationOrForeignSubdivision(t *testing.T) {
	own, foreign := uuid.New(), uuid.New()
	p := coreauth.Principal{UserID: uuid.New(), OrganizationID: uuid.New(), Role: "admin", SubdivisionIDs: []uuid.UUID{own}}
	for _, target := range []string{`"target_type":"organization"`, `"target_type":"subdivision","subdivision_id":"` + foreign.String() + `"`} {
		body := `{"course_id":"` + uuid.NewString() + `",` + target + `}`
		r := httptest.NewRequest("POST", "/admin/assignments", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r = r.WithContext(coreauth.WithPrincipal(r.Context(), p))
		w := httptest.NewRecorder()
		NewHandler(nil).Create(w, r)
		if w.Code != 403 {
			t.Fatalf("status=%d: %s", w.Code, w.Body.String())
		}
	}
}
