package exam

import (
	"net/http"
	"net/http/httptest"
	"testing"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/resourcescope"
	core_postgres_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

func TestMissingExamMapsToNotFound(t *testing.T) {
	w := httptest.NewRecorder()
	respondDB(w, core_postgres_pool.ErrNoRows)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
}

func TestRoutesRejectUnauthenticatedAndEmployee(t *testing.T) {
	h := New(nil)
	for _, role := range []string{"", "employee"} {
		req := httptest.NewRequest(http.MethodGet, "/admin/exams", nil)
		want := http.StatusUnauthorized
		if role != "" {
			req = req.WithContext(coreauth.WithPrincipal(req.Context(), coreauth.Principal{UserID: uuid.New(), OrganizationID: uuid.New(), Role: role}))
			want = http.StatusForbidden
		}
		rw := httptest.NewRecorder()
		h.list(rw, req)
		if rw.Code != want {
			t.Fatalf("role=%q status=%d want=%d", role, rw.Code, want)
		}
	}
}

func TestInputValidateAnswerRules(t *testing.T) {
	maxAttempts := 2
	courseID := uuid.New()
	valid := Input{CourseID: &courseID, Title: "Safety exam", PassingScorePercent: 80, MaxAttempts: &maxAttempts, Questions: []Question{{ID: uuid.New(), Type: "single_choice", Text: "Which?", Position: 1, Points: 1, Options: []Option{{ID: uuid.New(), Text: "A", Position: 1, IsCorrect: true}, {ID: uuid.New(), Text: "B", Position: 2}}}}}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid exam: %v", err)
	}
	cases := map[string]func(*Input){
		"two correct single choice": func(v *Input) { v.Questions[0].Options[1].IsCorrect = true },
		"no correct choice":         func(v *Input) { v.Questions[0].Options[0].IsCorrect = false },
		"duplicate option position": func(v *Input) { v.Questions[0].Options[1].Position = 1 },
		"duplicate option ID":       func(v *Input) { v.Questions[0].Options[1].ID = v.Questions[0].Options[0].ID },
		"duplicate question ID": func(v *Input) {
			question := v.Questions[0]
			question.Position = 2
			v.Questions = append(v.Questions, question)
		},
		"zero question points": func(v *Input) { v.Questions[0].Points = 0 },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			v := valid
			v.Questions = append([]Question(nil), valid.Questions...)
			v.Questions[0].Options = append([]Option(nil), valid.Questions[0].Options...)
			mutate(&v)
			if err := v.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestForbiddenScopeMapsTo403(t *testing.T) {
	w := httptest.NewRecorder()
	respondDB(w, resourcescope.ErrForbidden)
	if w.Code != 403 {
		t.Fatalf("status=%d", w.Code)
	}
}
